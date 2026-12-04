// Package session 管理受管书籍的按需计算缓存：按 bookID + revision 缓存装配后的
// pipeline.Session，提供 LRU 容量控制、空闲淘汰与按计算域取消合并，不持有持久化事实。
package session

import (
	"context"
	"sync"
	"time"

	"librikit/internal/apperr"
	"librikit/internal/library"
	"librikit/internal/storage"
	"librikit/libricore"
	"librikit/libricore/outline/builtin"
	"librikit/libricore/pipeline"
)

const (
	maxActiveSessions = 3
	sessionIdleTTL    = 15 * time.Minute
)

// PlanResult 返回单本受管书籍的输出规划预览结果。
type PlanResult struct {
	BookID       string                `json:"bookId"`
	BookRevision uint64                `json:"bookRevision"`
	Plan         *pipeline.PlanPreview `json:"plan,omitempty"`
	PlanError    string                `json:"planError,omitempty"`
}

type bookCacheEntry struct {
	bookID            string
	mu                sync.Mutex // 保护 pipe/revision/lastUsed/inUse 字段
	pipeMu            sync.Mutex // 串行化装配与消费 pipe 的预览计算
	pipe              *pipeline.Session
	bookRevision      uint64
	fallbackOutputDir string
	lastUsed          time.Time
	inUse             int

	cancelMu   sync.Mutex
	closed     bool
	cancelWork map[string]context.CancelFunc
	workSeq    map[string]uint64
}

func newBookCacheEntry(bookID string, now time.Time) *bookCacheEntry {
	return &bookCacheEntry{
		bookID:     bookID,
		lastUsed:   now,
		cancelWork: make(map[string]context.CancelFunc),
		workSeq:    make(map[string]uint64),
	}
}

func (e *bookCacheEntry) beginWork(domain string, parent context.Context, alsoCancel ...string) (context.Context, uint64, func()) {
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

func (e *bookCacheEntry) isLatestWork(domain string, seq uint64) bool {
	e.cancelMu.Lock()
	defer e.cancelMu.Unlock()
	return !e.closed && seq != 0 && e.workSeq[domain] == seq
}

func (e *bookCacheEntry) cancelAllWork(markClosed bool) {
	e.cancelMu.Lock()
	if markClosed {
		e.closed = true
	}
	for k, fn := range e.cancelWork {
		fn()
		delete(e.cancelWork, k)
	}
	for k := range e.workSeq {
		e.workSeq[k]++
	}
	e.cancelMu.Unlock()
}

func (e *bookCacheEntry) closePipe() {
	e.pipeMu.Lock()
	e.mu.Lock()
	pipe := e.pipe
	e.pipe = nil
	e.bookRevision = 0
	e.mu.Unlock()
	e.pipeMu.Unlock()
	if pipe != nil {
		_ = pipe.Close()
	}
}

// Manager 维护受管书籍的按需计算会话池（最多 3 本 LRU，15 分钟空闲自动淘汰）。
type Manager struct {
	mu         sync.Mutex
	lib        *library.Manager
	scratchDir string
	entries    map[string]*bookCacheEntry
	nowFn      func() time.Time
	idleTTL    time.Duration
	sweepTimer *time.Timer
	sweepAt    time.Time
	sweepGen   uint64
	closed     bool
}

// NewManager 创建受管书籍计算缓存管理器（scratchDir 为当前进程瞬态文件目录）。
func NewManager(lib *library.Manager, scratchDir string) *Manager {
	return &Manager{
		lib:        lib,
		scratchDir: scratchDir,
		entries:    make(map[string]*bookCacheEntry),
		nowFn:      time.Now,
		idleTTL:    sessionIdleTTL,
	}
}

// PreviewPlan 按当前受管书籍最新修订版本计算导出文件列表预览；领域级阻断错误由调用方呈现为 PlanError。
func (m *Manager) PreviewPlan(
	ctx context.Context,
	bookID string,
	recipe libricore.Recipe,
	extraRules []builtin.RuleDef,
	fallbackOutputDir string,
) (PlanResult, error) {
	e := m.acquireEntry(bookID)
	defer m.releaseEntry(e)
	workCtx, seq, done := e.beginWork("plan", ctx)
	defer done()

	e.pipeMu.Lock()
	defer e.pipeMu.Unlock()
	if workCtx.Err() != nil || !e.isLatestWork("plan", seq) {
		return PlanResult{}, libricore.WrapError(libricore.CodeCanceled, "plan preview canceled", workCtx.Err())
	}

	input, state, err := m.lib.BuildChaptersInput(bookID, fallbackOutputDir)
	if err != nil {
		return PlanResult{}, err
	}
	if plan, handled, planErr := pipeline.PreviewPlanFromChapters(workCtx, input, recipe); handled {
		if workCtx.Err() != nil || !e.isLatestWork("plan", seq) {
			return PlanResult{}, libricore.WrapError(libricore.CodeCanceled, "plan preview superseded", workCtx.Err())
		}
		e.mu.Lock()
		e.lastUsed = m.nowFn()
		e.mu.Unlock()
		res := PlanResult{
			BookID:       bookID,
			BookRevision: state.Book.Revision,
		}
		if planErr != nil {
			res.PlanError = string(apperr.CodeOf(planErr))
		} else {
			res.Plan = &plan
		}
		return res, planErr
	}

	pipe, rev, err := m.ensurePipeLocked(workCtx, e, fallbackOutputDir)
	if err != nil {
		return PlanResult{}, err
	}
	plan, planErr := pipe.PreviewPlan(workCtx, recipe, nil, extraRules)
	if workCtx.Err() != nil || !e.isLatestWork("plan", seq) {
		return PlanResult{}, libricore.WrapError(libricore.CodeCanceled, "plan preview superseded", workCtx.Err())
	}

	res := PlanResult{
		BookID:       bookID,
		BookRevision: rev,
	}
	if planErr != nil {
		res.PlanError = string(apperr.CodeOf(planErr))
	} else {
		res.Plan = &plan
	}
	return res, planErr
}

// PreviewOutput 复用正式渲染器预览单个待输出文件的前段内容（支持并发取消与截断保护）。
func (m *Manager) PreviewOutput(
	ctx context.Context,
	bookID string,
	recipe libricore.Recipe,
	extraRules []builtin.RuleDef,
	fallbackOutputDir string,
	fileIndex int,
	isTOC bool,
	maxBytes int,
) (pipeline.OutputPreviewResult, error) {
	e := m.acquireEntry(bookID)
	defer m.releaseEntry(e)
	workCtx, seq, done := e.beginWork("output_preview", ctx)
	defer done()

	e.pipeMu.Lock()
	defer e.pipeMu.Unlock()
	if workCtx.Err() != nil || !e.isLatestWork("output_preview", seq) {
		return pipeline.OutputPreviewResult{}, libricore.WrapError(libricore.CodeCanceled, "output preview canceled", workCtx.Err())
	}

	pipe, _, err := m.ensurePipeLocked(workCtx, e, fallbackOutputDir)
	if err != nil {
		return pipeline.OutputPreviewResult{}, err
	}
	res, err := pipe.PreviewOutput(workCtx, recipe, nil, extraRules, fileIndex, isTOC, maxBytes)
	if err != nil {
		return pipeline.OutputPreviewResult{}, err
	}
	if workCtx.Err() != nil || !e.isLatestWork("output_preview", seq) {
		return pipeline.OutputPreviewResult{}, libricore.WrapError(libricore.CodeCanceled, "output preview superseded", workCtx.Err())
	}
	return res, nil
}

// SearchBook 在单书会话域内执行可取消的流式只读搜索；同书同域新搜索自动取消前序在途扫描，不与导出规划互斥。
func (m *Manager) SearchBook(
	ctx context.Context,
	bookID string,
	req library.BookSearchRequest,
) (library.BookSearchResult, error) {
	e := m.acquireEntry(bookID)
	defer m.releaseEntry(e)

	domain := "search:book"
	if req.ChapterID != "" {
		domain = "search:chapter"
	}
	workCtx, seq, done := e.beginWork(domain, ctx)
	defer done()
	if workCtx.Err() != nil || !e.isLatestWork(domain, seq) {
		return library.BookSearchResult{}, apperr.Wrap(apperr.CodeCanceled, "book search canceled", workCtx.Err())
	}

	res, err := m.lib.SearchBook(workCtx, bookID, req)
	if err != nil {
		return library.BookSearchResult{}, err
	}
	if workCtx.Err() != nil || !e.isLatestWork(domain, seq) {
		return library.BookSearchResult{}, apperr.Wrap(apperr.CodeCanceled, "book search superseded", workCtx.Err())
	}
	e.mu.Lock()
	e.lastUsed = m.nowFn()
	e.mu.Unlock()
	return res, nil
}

// PreflightExport 在提交后台导出任务前执行一次无副作用规划预检，拦截空过滤、命名冲突或同源覆盖。
func (m *Manager) PreflightExport(
	ctx context.Context,
	bookID string,
	recipe libricore.Recipe,
	extraRules []builtin.RuleDef,
	fallbackOutputDir string,
) error {
	e := m.acquireEntry(bookID)
	defer m.releaseEntry(e)
	e.pipeMu.Lock()
	defer e.pipeMu.Unlock()

	input, _, err := m.lib.BuildChaptersInput(bookID, fallbackOutputDir)
	if err != nil {
		return err
	}
	if _, handled, planErr := pipeline.PreviewPlanFromChapters(ctx, input, recipe); handled {
		return planErr
	}

	pipe, _, err := m.ensurePipeLocked(ctx, e, fallbackOutputDir)
	if err != nil {
		return err
	}
	_, err = pipe.PreviewPlan(ctx, recipe, nil, extraRules)
	return err
}

// InvalidateBook 在书籍内容变更后取消进行中的预览并清空已缓存装配结果，下一次预览将按新修订重新装配。
func (m *Manager) InvalidateBook(bookID string) {
	m.mu.Lock()
	e, ok := m.entries[bookID]
	m.mu.Unlock()
	if !ok {
		return
	}
	e.cancelAllWork(false)
	e.closePipe()
}

// CloseBook 彻底移除并释放指定书籍的计算缓存与临时装配文件（用于删书、关闭标签或重识别）。
func (m *Manager) CloseBook(bookID string) {
	m.mu.Lock()
	e, ok := m.entries[bookID]
	if ok {
		delete(m.entries, bookID)
		m.scheduleSweepLocked()
	}
	m.mu.Unlock()
	if !ok {
		return
	}
	e.cancelAllWork(true)
	e.closePipe()
}

// CloseAll 释放所有活跃计算缓存与临时文件（应用退出时调用）。
func (m *Manager) CloseAll() {
	m.mu.Lock()
	m.closed = true
	m.stopSweepTimerLocked()
	all := make([]*bookCacheEntry, 0, len(m.entries))
	for id, e := range m.entries {
		all = append(all, e)
		delete(m.entries, id)
	}
	m.mu.Unlock()
	closeEntries(all)
}

func (m *Manager) ensurePipeLocked(
	ctx context.Context,
	e *bookCacheEntry,
	fallbackOutputDir string,
) (*pipeline.Session, uint64, error) {
	state, err := m.lib.GetBookState(e.bookID)
	if err != nil {
		return nil, 0, err
	}

	e.mu.Lock()
	if e.pipe != nil && e.bookRevision == state.Book.Revision && e.fallbackOutputDir == fallbackOutputDir {
		e.lastUsed = m.nowFn()
		pipe := e.pipe
		rev := e.bookRevision
		e.mu.Unlock()
		return pipe, rev, nil
	}
	oldPipe := e.pipe
	e.pipe = nil
	e.mu.Unlock()
	if oldPipe != nil {
		_ = oldPipe.Close()
	}

	input, latestState, err := m.lib.BuildChaptersInput(e.bookID, fallbackOutputDir)
	if err != nil {
		return nil, 0, err
	}
	if m.scratchDir != "" {
		if err := storage.EnsureTmpDir(m.lib.RootDir(), m.scratchDir); err != nil {
			return nil, 0, apperr.Wrap(apperr.CodeInternal, "prepare session scratch directory", err)
		}
		input.CacheDir = m.scratchDir
	}
	newPipe, err := pipeline.InspectChapters(ctx, input)
	if err != nil {
		return nil, 0, err
	}

	e.mu.Lock()
	e.pipe = newPipe
	e.bookRevision = latestState.Book.Revision
	e.fallbackOutputDir = fallbackOutputDir
	e.lastUsed = m.nowFn()
	e.mu.Unlock()
	return newPipe, latestState.Book.Revision, nil
}
