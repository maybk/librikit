// Package session 管理工作台与合并页的预览会话：LRU 容量控制、空闲淘汰、修订号递增与同类计算取消合并。
package session

import (
	"context"
	"maps"
	"slices"
	"sync"
	"time"
	"uuid"

	"librikit/libricore"
	"librikit/libricore/clean"
	"librikit/libricore/merge"
	"librikit/libricore/outline/builtin"
	"librikit/libricore/pipeline"
	"librikit/libricore/textio"
)

const (
	maxActiveSessions = 3
	sessionIdleTTL    = 15 * time.Minute
	maxReadRangeBytes = 256 * 1024
)

// Snapshot 是桌面会话返回给前端的唯一事实快照（不含正文全文，带单调递增 Revision）。
type Snapshot struct {
	ID           string                  `json:"id"`
	Revision     uint64                  `json:"revision"`
	IsMerge      bool                    `json:"isMerge,omitempty"`
	Source       libricore.Source        `json:"source"`
	Stats        libricore.DocumentStats `json:"stats"`
	Outline      libricore.Outline       `json:"outline"`
	Diagnostics  []libricore.Diagnostic  `json:"diagnostics,omitempty"`
	Edits        libricore.Dispositions  `json:"edits,omitempty"`
	ManualSplits []libricore.ManualSplit `json:"manualSplits,omitempty"`
	DroppedEdits int                     `json:"droppedEdits,omitempty"`
	Clean        *clean.Report           `json:"clean,omitempty"`
	Plan         *pipeline.PlanPreview   `json:"plan,omitempty"`
	PlanError    string                  `json:"planError,omitempty"`
}

// ExecutePayload 是提交到任务队列前的不可变快照，提交后工作台继续编辑不会影响任务。
type ExecutePayload struct {
	Name         string
	IsMerge      bool
	SourcePath   string
	Encoding     string
	MergeInputs  []merge.InputFile
	MergeOpts    merge.Options
	Recipe       libricore.Recipe
	Edits        libricore.Dispositions
	ManualSplits []libricore.ManualSplit
	Sources      []textio.SourceVersion
	OutlineKey   string
}

type entry struct {
	mu           sync.Mutex
	mutMu        sync.Mutex // 串行化目录改写、校对和消费两者的规划，不阻塞 ReadWindow
	id           string
	isMerge      bool
	mergeInputs  []merge.InputFile
	mergeOpts    merge.Options
	pipe         *pipeline.Session
	revision     uint64
	edits        libricore.Dispositions
	droppedEdits int
	cleanReport  *clean.Report
	planPreview  *pipeline.PlanPreview
	planError    string
	lastUsed     time.Time
	// 按计算域取消旧的预览请求并用代次号拦截乱序结果，保证慢请求不覆写新状态。
	cancelMu   sync.Mutex
	closed     bool
	cancelWork map[string]context.CancelFunc
	workSeq    map[string]uint64
}

func (e *entry) beginWork(domain string, parent context.Context, alsoCancel ...string) (context.Context, uint64, func()) {
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithCancel(parent)
	e.cancelMu.Lock()
	if e.closed {
		e.cancelMu.Unlock()
		cancel()
		return ctx, 0, cancel
	}
	seq := e.workSeq[domain] + 1
	e.workSeq[domain] = seq
	if prev, ok := e.cancelWork[domain]; ok {
		prev()
	}
	for _, other := range alsoCancel {
		e.workSeq[other]++
		if prev, ok := e.cancelWork[other]; ok {
			prev()
			delete(e.cancelWork, other)
		}
	}
	e.cancelWork[domain] = cancel
	e.cancelMu.Unlock()

	cleanup := func() {
		cancel()
		e.cancelMu.Lock()
		if e.workSeq[domain] == seq {
			delete(e.cancelWork, domain)
		}
		e.cancelMu.Unlock()
	}
	return ctx, seq, cleanup
}

func (e *entry) cancelDomains(domains ...string) {
	e.cancelMu.Lock()
	for _, d := range domains {
		e.workSeq[d]++
		if prev, ok := e.cancelWork[d]; ok {
			prev()
			delete(e.cancelWork, d)
		}
	}
	e.cancelMu.Unlock()
}

func (e *entry) isLatestWork(domain string, seq uint64) bool {
	e.cancelMu.Lock()
	defer e.cancelMu.Unlock()
	return !e.closed && seq != 0 && e.workSeq[domain] == seq
}

func (e *entry) cancelAllWork() {
	e.cancelMu.Lock()
	e.closed = true
	for k, fn := range e.cancelWork {
		fn()
		delete(e.cancelWork, k)
	}
	for k := range e.workSeq {
		e.workSeq[k]++
	}
	e.cancelMu.Unlock()
}

// Manager 维护活跃预览会话池（最多 3 个 LRU，15 分钟空闲自动回收）。
type Manager struct {
	mu       sync.Mutex
	cacheDir string
	sessions map[string]*entry
	nowFn    func() time.Time
}

// NewManager 创建会话管理器。
func NewManager(cacheDir string) *Manager {
	return &Manager{
		cacheDir: cacheDir,
		sessions: make(map[string]*entry),
		nowFn:    time.Now,
	}
}

// Open 打开单个文件并建立预览会话。
func (m *Manager) Open(
	ctx context.Context,
	path string,
	encoding string,
	spec libricore.RecognitionSpec,
	extraRules []builtin.RuleDef,
) (Snapshot, error) {
	pipeSess, err := pipeline.Inspect(ctx, pipeline.Input{
		Path:     path,
		Encoding: encoding,
		CacheDir: m.cacheDir,
	}, spec, extraRules)
	if err != nil {
		return Snapshot{}, err
	}
	e := &entry{
		id:         uuid.NewV7().String(),
		pipe:       pipeSess,
		revision:   1,
		edits:      make(libricore.Dispositions),
		lastUsed:   m.nowFn(),
		cancelWork: make(map[string]context.CancelFunc),
		workSeq:    make(map[string]uint64),
	}
	snap := e.snapshotLocked()
	m.register(e)
	return snap, nil
}

// OpenMerge 创建合并会话，复用与单文件完全一致的工作台交互模型。
func (m *Manager) OpenMerge(
	ctx context.Context,
	in pipeline.MergeInput,
	spec libricore.RecognitionSpec,
	extraRules []builtin.RuleDef,
) (Snapshot, error) {
	in.CacheDir = m.cacheDir
	pipeSess, err := pipeline.InspectMerge(ctx, in, spec, extraRules)
	if err != nil {
		return Snapshot{}, err
	}
	e := &entry{
		id:          uuid.NewV7().String(),
		isMerge:     true,
		mergeInputs: slices.Clone(in.Files),
		mergeOpts:   in.Options,
		pipe:        pipeSess,
		revision:    1,
		edits:       make(libricore.Dispositions),
		lastUsed:    m.nowFn(),
		cancelWork:  make(map[string]context.CancelFunc),
		workSeq:     make(map[string]uint64),
	}
	snap := e.snapshotLocked()
	m.register(e)
	return snap, nil
}

// SetEncoding 切换编码并重新规范化与识别。
func (m *Manager) SetEncoding(
	ctx context.Context,
	sessionID string,
	charset string,
	spec libricore.RecognitionSpec,
	extraRules []builtin.RuleDef,
) (Snapshot, error) {
	e, err := m.lookup(sessionID)
	if err != nil {
		return Snapshot{}, err
	}
	workCtx, seq, done := e.beginWork("encoding", ctx, "recognize", "clean", "plan", "output_preview")
	defer done()

	e.mutMu.Lock()
	defer e.mutMu.Unlock()
	if workCtx.Err() != nil || !e.isLatestWork("encoding", seq) {
		return Snapshot{}, libricore.WrapError(libricore.CodeCanceled, "encoding override canceled", workCtx.Err())
	}

	oldOutline := e.pipe.Outline()
	newOutline, err := e.pipe.SetEncoding(workCtx, charset, spec, extraRules)
	if err != nil {
		return Snapshot{}, err
	}
	// 内核成功提交后同步更新校对锚点，即使下一次重算已在等待。
	e.mu.Lock()
	defer e.mu.Unlock()
	e.edits, e.droppedEdits = remapEditsByLine(oldOutline, newOutline, e.edits)
	e.cleanReport = nil
	e.planPreview = nil
	e.planError = ""
	e.revision++
	e.lastUsed = m.nowFn()
	return e.snapshotLocked(), nil
}

// Recognize 调整识别参数并重算目录，尽量按原始行号保留用户已有处置、手工拆点与标题改写。
func (m *Manager) Recognize(
	ctx context.Context,
	sessionID string,
	spec libricore.RecognitionSpec,
	extraRules []builtin.RuleDef,
) (Snapshot, error) {
	e, err := m.lookup(sessionID)
	if err != nil {
		return Snapshot{}, err
	}
	workCtx, seq, done := e.beginWork("recognize", ctx, "plan", "output_preview")
	defer done()

	e.mutMu.Lock()
	defer e.mutMu.Unlock()
	if workCtx.Err() != nil || !e.isLatestWork("recognize", seq) {
		return Snapshot{}, libricore.WrapError(libricore.CodeCanceled, "recognition canceled", workCtx.Err())
	}

	oldOutline := e.pipe.Outline()
	newOutline, err := e.pipe.Recognize(workCtx, spec, extraRules)
	if err != nil {
		return Snapshot{}, err
	}
	// 内核成功提交后同步更新校对锚点，即使下一次重算已在等待。
	e.mu.Lock()
	defer e.mu.Unlock()
	e.edits, e.droppedEdits = remapEditsByLine(oldOutline, newOutline, e.edits)
	e.planPreview = nil
	e.planError = ""
	e.revision++
	e.lastUsed = m.nowFn()
	return e.snapshotLocked(), nil
}

// BuildExecutePayload 导出提交任务队列所需的不可变快照。
func (m *Manager) BuildExecutePayload(sessionID string, recipe libricore.Recipe) (ExecutePayload, error) {
	e, err := m.lookup(sessionID)
	if err != nil {
		return ExecutePayload{}, err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.executePayloadLocked(recipe)
}

// PreflightExecute 让规划预检与后台任务共用同一份校对快照。
func (m *Manager) PreflightExecute(ctx context.Context, sessionID string, recipe libricore.Recipe, rules []builtin.RuleDef) (ExecutePayload, error) {
	e, err := m.lookup(sessionID)
	if err != nil {
		return ExecutePayload{}, err
	}
	e.mutMu.Lock()
	defer e.mutMu.Unlock()
	e.mu.Lock()
	payload, err := e.executePayloadLocked(recipe)
	e.mu.Unlock()
	if err != nil {
		return ExecutePayload{}, err
	}
	if _, err := e.pipe.PreviewPlan(ctx, recipe, payload.Edits, rules); err != nil {
		return ExecutePayload{}, err
	}
	return payload, nil
}

func (e *entry) executePayloadLocked(recipe libricore.Recipe) (ExecutePayload, error) {
	sources, err := e.pipe.InputVersions()
	if err != nil {
		return ExecutePayload{}, err
	}
	src := e.pipe.Source()
	outlineKey := ""
	if len(e.edits) > 0 {
		outlineKey = pipeline.EditedOutlineKey(e.pipe.Outline(), e.edits)
	}
	return ExecutePayload{
		Name:         src.Name,
		IsMerge:      e.isMerge,
		SourcePath:   src.Path,
		Encoding:     src.Encoding.Charset,
		MergeInputs:  slices.Clone(e.mergeInputs),
		MergeOpts:    e.mergeOpts,
		Recipe:       recipe,
		Edits:        maps.Clone(e.edits),
		ManualSplits: e.pipe.ManualSplits(),
		Sources:      sources,
		OutlineKey:   outlineKey,
	}, nil
}

// Close 关闭并移除指定会话，清理其临时缓存。
func (m *Manager) Close(sessionID string) error {
	m.mu.Lock()
	e, ok := m.sessions[sessionID]
	if ok {
		delete(m.sessions, sessionID)
	}
	m.mu.Unlock()
	if !ok {
		return nil
	}
	e.cancelAllWork()
	return e.pipe.Close()
}

// CloseAll 释放所有活跃会话与临时缓存（应用退出时调用）。
func (m *Manager) CloseAll() {
	m.mu.Lock()
	all := make([]*entry, 0, len(m.sessions))
	for id, e := range m.sessions {
		all = append(all, e)
		delete(m.sessions, id)
	}
	m.mu.Unlock()
	closeEntries(all)
}
