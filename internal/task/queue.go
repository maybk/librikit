package task

import (
	"context"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
	"uuid"

	"librikit/internal/apperr"
	"librikit/internal/storage"
	"librikit/libricore"
	"librikit/libricore/outline/builtin"
	"librikit/libricore/textio"
)

const (
	MaxQueueCapacity       = 1000
	MaxFinishedHistory     = 500
	progressThrottle       = 200 * time.Millisecond
	maxSubmittedTasksBytes = 16 * 1024 * 1024
	maxTasksFileBytes      = 64 * 1024 * 1024
)

// RecipeResolver 由调用方注入，负责把任务配方中的预设引用展开为内核可执行 Recipe 与用户规则列表。
type RecipeResolver func(libricore.Recipe) (libricore.Recipe, []builtin.RuleDef, error)

// Hooks 聚合任务状态、进度、输出目录登记与受管书籍重试快照刷新回调。
type Hooks struct {
	OnChanged           func(Record)
	OnProgress          func(ProgressEvent)
	OnOutputDir         func(string)
	ResolveRecipe       RecipeResolver
	RefreshBookSnapshot func(ctx context.Context, bookID string, recipe libricore.Recipe) (string, error)
}

// Manager 管理有界任务队列、动态 1..4 并发调度、持久化恢复与有序关闭。
type Manager struct {
	mu          sync.Mutex
	rootDir     string
	cacheDir    string
	concurrency int
	hooks       Hooks

	records        map[string]*Record
	order          []string // 创建时间升序 ID
	queue          []string // 待调度 queued 任务 ID
	running        map[string]context.CancelFunc
	pausedTasks    map[string]bool
	userCancelled  map[string]bool
	started        bool
	paused         bool
	shutting       bool
	wg             sync.WaitGroup
	cond           *sync.Cond
	corruptPath    string
	loadErr        error
	pendingPersist bool
	stop           chan struct{}
	drained        chan struct{}
}

// NewManager 初始化任务队列管理器并从 tasks.json 恢复历史与待执行队列（调用 Start 启动调度循环）。
func NewManager(rootDir string, concurrency int, hooks Hooks) *Manager {
	if concurrency < 1 {
		concurrency = 1
	} else if concurrency > 4 {
		concurrency = 4
	}
	m := &Manager{
		rootDir:       rootDir,
		stop:          make(chan struct{}),
		drained:       make(chan struct{}),
		cacheDir:      storage.CacheDir(rootDir),
		concurrency:   concurrency,
		hooks:         hooks,
		records:       make(map[string]*Record),
		running:       make(map[string]context.CancelFunc),
		pausedTasks:   make(map[string]bool),
		userCancelled: make(map[string]bool),
	}
	m.cond = sync.NewCond(&m.mu)
	m.loadErr = m.loadAndRecoverLocked()
	return m
}

// Start 启动后台调度器（单调度协程按并发槽位派发 worker）。
func (m *Manager) Start() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.started || m.shutting {
		return
	}
	m.started = true
	m.wg.Go(m.dispatchLoop)
}

// CorruptBackupPath 返回启动恢复时若 tasks.json 损坏而备份的路径。
func (m *Manager) CorruptBackupPath() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.corruptPath
}

// SetConcurrency 动态调整并发 worker 上限（1..4），立即唤醒调度器生效。
func (m *Manager) SetConcurrency(n int) {
	if n < 1 {
		n = 1
	} else if n > 4 {
		n = 4
	}
	m.mu.Lock()
	m.concurrency = n
	m.cond.Broadcast()
	m.mu.Unlock()
}

// HasRunning 报告当前是否存在运行中或排队中的活动任务。
func (m *Manager) HasRunning() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.running) > 0 || len(m.queue) > 0
}

// ActiveTaskCountForBook 返回指定受管书籍当前排队中或运行中的任务数量。
func (m *Manager) ActiveTaskCountForBook(bookID string) int {
	if strings.TrimSpace(bookID) == "" {
		return 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	count := 0
	for _, id := range m.queue {
		if rec, ok := m.records[id]; ok && rec.BookID == bookID && !rec.Status.IsTerminal() {
			count++
		}
	}
	for id := range m.running {
		if rec, ok := m.records[id]; ok && rec.BookID == bookID {
			count++
		}
	}
	return count
}

// HasActiveTasksForBook 报告指定受管书籍是否存在未结束的后台导出任务。
func (m *Manager) HasActiveTasksForBook(bookID string) bool {
	return m.ActiveTaskCountForBook(bookID) > 0
}

// ActiveBookSnapshotDirs 返回所有排队中或运行中任务当前引用的受管书籍导出快照目录集合。
func (m *Manager) ActiveBookSnapshotDirs() map[string]struct{} {
	m.mu.Lock()
	defer m.mu.Unlock()
	active := make(map[string]struct{})
	add := func(id string) {
		rec, ok := m.records[id]
		if !ok || rec.execution == nil {
			return
		}
		if dir := strings.TrimSpace(rec.execution.BookSnapshotDir); dir != "" {
			active[filepath.Clean(dir)] = struct{}{}
		}
	}
	for _, id := range m.queue {
		add(id)
	}
	for id := range m.running {
		add(id)
	}
	return active
}

// Submit 提交单个任务到队列（先持久化 tasks.json 再通知事件）。
func (m *Manager) Submit(req SubmitRequest) (Record, error) {
	recs, err := m.SubmitMany([]SubmitRequest{req})
	if err != nil {
		return Record{}, err
	}
	return recs[0], nil
}

// SubmitMany 批量提交任务（如批量页共享同一 BatchID）；容量不足时原子拒绝。
func (m *Manager) SubmitMany(reqs []SubmitRequest) ([]Record, error) {
	if len(reqs) == 0 {
		return nil, apperr.New(apperr.CodeInvalidConfig, "no tasks to submit")
	}
	// 桌面提交已提供完整快照。内核调用方提供手工拆点时也要记录输入版本。
	reqs = slices.Clone(reqs)
	for i := range reqs {
		req := &reqs[i]
		if req.Execution != nil || len(req.ManualSplits) == 0 {
			continue
		}
		paths := []string{req.SourcePath}
		if req.Kind == KindMerge {
			paths = make([]string, 0, len(req.MergeInputs))
			for _, file := range req.MergeInputs {
				paths = append(paths, file.Path)
			}
		}
		sources, err := textio.CaptureSourceVersions(paths)
		if err != nil {
			return nil, err
		}
		snapshot := &ExecutionSnapshot{Sources: sources}
		if m.hooks.ResolveRecipe != nil {
			req.Recipe, snapshot.Rules, err = m.hooks.ResolveRecipe(req.Recipe)
			if err != nil {
				return nil, err
			}
		}
		req.Execution = snapshot
	}
	m.mu.Lock()
	if m.shutting {
		m.mu.Unlock()
		return nil, apperr.New(apperr.CodeBusy, "task manager is shutting down")
	}
	if m.paused {
		m.mu.Unlock()
		return nil, apperr.New(apperr.CodeBusy, "task manager is paused for update")
	}
	if len(m.queue)+len(m.running)+len(reqs) > MaxQueueCapacity {
		m.mu.Unlock()
		return nil, apperr.New(apperr.CodeTaskQueueFull, "task queue capacity limit reached")
	}

	now := time.Now().UTC().Format(time.RFC3339)
	created := make([]Record, 0, len(reqs))
	for _, req := range reqs {
		name := strings.TrimSpace(req.Name)
		if name == "" && req.SourcePath != "" {
			base := filepath.Base(req.SourcePath)
			name = strings.TrimSuffix(base, filepath.Ext(base))
		}
		rec := &Record{
			ID:           uuid.NewV7().String(),
			execution:    cloneExecution(req.Execution),
			BatchID:      req.BatchID,
			BookID:       req.BookID,
			Kind:         req.Kind,
			Name:         name,
			Status:       StatusQueued,
			Revision:     1,
			Attempt:      1,
			SourcePath:   req.SourcePath,
			Encoding:     req.Encoding,
			MergeInputs:  slices.Clone(req.MergeInputs),
			MergeOpts:    req.MergeOpts,
			Recipe:       req.Recipe,
			Edits:        maps.Clone(req.Edits),
			ManualSplits: slices.Clone(req.ManualSplits),
			CreatedAt:    now,
			UpdatedAt:    now,
		}
		m.records[rec.ID] = rec
		m.order = append(m.order, rec.ID)
		m.queue = append(m.queue, rec.ID)
		created = append(created, cloneRecord(*rec))
	}
	if err := m.persistWithinLimitLocked(maxSubmittedTasksBytes); err != nil {
		for _, rec := range created {
			delete(m.records, rec.ID)
		}
		m.order = m.order[:len(m.order)-len(created)]
		m.queue = m.queue[:len(m.queue)-len(created)]
		m.mu.Unlock()
		return nil, err
	}
	m.cond.Broadcast()
	m.mu.Unlock()

	for _, rec := range created {
		m.emitChanged(rec)
	}
	return created, nil
}

// List 返回所有任务快照（按创建时间倒序）。
func (m *Manager) List() []Record {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Record, 0, len(m.order))
	for _, id := range slices.Backward(m.order) {
		if rec, ok := m.records[id]; ok {
			out = append(out, cloneRecord(*rec))
		}
	}
	return out
}

// LoadError 返回无法恢复任务历史时的错误，调用方可展示保留原文件的原因。
func (m *Manager) LoadError() error { return m.loadErr }

// Get 按 ID 获取单条任务快照。
func (m *Manager) Get(id string) (Record, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.records[id]
	if !ok {
		return Record{}, apperr.New(apperr.CodeNotFound, "task not found").WithParam("id", id)
	}
	return cloneRecord(*rec), nil
}

// Cancel 取消排队中或运行中的任务。
func (m *Manager) Cancel(id string) (Record, error) {
	m.mu.Lock()
	rec, ok := m.records[id]
	if !ok {
		m.mu.Unlock()
		return Record{}, apperr.New(apperr.CodeNotFound, "task not found").WithParam("id", id)
	}
	if rec.Status == StatusQueued {
		before := m.copyStateLocked()
		rec = m.editRecordLocked(id)
		var snapshotToClean string
		if rec.execution != nil && rec.execution.BookSnapshotDir != "" {
			snapshotToClean = rec.execution.BookSnapshotDir
			execCopy := cloneExecution(rec.execution)
			execCopy.BookSnapshotDir = ""
			rec.execution = execCopy
		}
		m.removeFromQueueLocked(id)
		now := time.Now().UTC().Format(time.RFC3339)
		rec.Status = StatusCancelled
		rec.Revision++
		rec.UpdatedAt = now
		rec.FinishedAt = now
		m.trimFinishedLocked()
		if err := m.commitStateLocked(before); err != nil {
			m.mu.Unlock()
			return Record{}, err
		}
		snap := cloneRecord(*rec)
		m.mu.Unlock()
		cleanupBookSnapshotDir(snapshotToClean)
		m.emitChanged(snap)
		return snap, nil
	}
	if cancel, isRunning := m.running[id]; isRunning {
		m.userCancelled[id] = true
		delete(m.pausedTasks, id)
		cancel()
		snap := cloneRecord(*rec)
		m.mu.Unlock()
		return snap, nil
	}
	snap := cloneRecord(*rec)
	m.mu.Unlock()
	return snap, nil
}

// Retry 将失败或取消的任务重新排队（attempt + 1，revision + 1）。
func (m *Manager) Retry(id string) (Record, error) {
	m.mu.Lock()
	if m.shutting {
		m.mu.Unlock()
		return Record{}, apperr.New(apperr.CodeBusy, "task manager is shutting down")
	}
	if m.paused {
		m.mu.Unlock()
		return Record{}, apperr.New(apperr.CodeBusy, "task manager is paused for update")
	}
	rec, ok := m.records[id]
	if !ok {
		m.mu.Unlock()
		return Record{}, apperr.New(apperr.CodeNotFound, "task not found").WithParam("id", id)
	}
	if rec.Status != StatusFailed && rec.Status != StatusCancelled {
		snap := cloneRecord(*rec)
		m.mu.Unlock()
		return snap, nil
	}
	if len(m.queue)+len(m.running)+1 > MaxQueueCapacity {
		m.mu.Unlock()
		return Record{}, apperr.New(apperr.CodeTaskQueueFull, "task queue capacity limit reached")
	}
	before := m.copyStateLocked()
	rec = m.editRecordLocked(id)
	now := time.Now().UTC().Format(time.RFC3339)
	rec.Status = StatusQueued
	rec.Stage = ""
	rec.Progress = 0
	rec.Attempt++
	rec.Revision++
	rec.ErrorCode = ""
	rec.ErrorDetail = ""
	rec.NeedsReview = false
	rec.OutputDir = ""
	rec.Files = nil
	rec.TotalSize = 0
	rec.FinishedAt = ""
	rec.UpdatedAt = now
	m.queue = append(m.queue, id)
	if err := m.commitStateLocked(before); err != nil {
		m.mu.Unlock()
		return Record{}, err
	}
	m.cond.Broadcast()
	snap := cloneRecord(*rec)
	m.mu.Unlock()
	m.emitChanged(snap)
	return snap, nil
}

// Delete 删除终态任务记录（绝不删除已导出的磁盘文件）。
func (m *Manager) Delete(id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.records[id]
	if !ok {
		return nil
	}
	if !rec.Status.IsTerminal() {
		return apperr.New(apperr.CodeBusy, "cannot delete active task")
	}
	before := m.copyStateLocked()
	delete(m.records, id)
	m.order = slices.DeleteFunc(m.order, func(x string) bool { return x == id })
	return m.commitStateLocked(before)
}

// ClearFinished 清除全部终态任务记录（保留 queued / running 任务，不删输出文件）。
func (m *Manager) ClearFinished() (int, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	before := m.copyStateLocked()
	removed := 0
	nextOrder := make([]string, 0, len(m.order))
	for _, id := range m.order {
		rec, ok := m.records[id]
		if !ok {
			continue
		}
		if rec.Status.IsTerminal() {
			delete(m.records, id)
			removed++
			continue
		}
		nextOrder = append(nextOrder, id)
	}
	m.order = nextOrder
	if removed > 0 || m.loadErr != nil {
		if err := m.commitStateLocked(before); err != nil {
			return 0, err
		}
	}
	return removed, nil
}

// Shutdown 取消运行中任务并在 ctx 超时（默认最多 5 秒）内等待所有 worker 安全退出。
func (m *Manager) Shutdown(ctx context.Context) error {
	m.mu.Lock()
	if !m.shutting {
		m.shutting = true
		close(m.stop)
		for _, cancel := range m.running {
			cancel()
		}
		m.cond.Broadcast()
		go func() {
			m.wg.Wait()
			close(m.drained)
		}()
	}
	m.mu.Unlock()

	select {
	case <-m.drained:
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.pendingPersist {
			if err := m.persistLocked(); err != nil {
				return err
			}
			m.pendingPersist = false
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
