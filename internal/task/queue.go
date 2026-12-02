package task

import (
	"context"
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
)

const (
	MaxQueueCapacity   = 1000
	MaxFinishedHistory = 500
	progressThrottle   = 200 * time.Millisecond
)

// RecipeResolver 由调用方注入，负责把任务配方中的预设引用展开为内核可执行 Recipe 与用户规则列表。
type RecipeResolver func(libricore.Recipe) (libricore.Recipe, []builtin.RuleDef, error)

// SnapshotRefresher 在受管书籍任务重试缺少冻结快照时按需重建快照，返回快照目录与可选的构造期释放回调。
type SnapshotRefresher func(ctx context.Context, bookID string, recipe libricore.Recipe) (snapshotDir string, release func(), err error)

// Hooks 聚合任务状态、进度、输出目录登记与受管书籍重试快照刷新回调。
type Hooks struct {
	OnChanged           func(Summary)
	OnProgress          func(ProgressEvent)
	OnOutputDir         func(string)
	ResolveRecipe       RecipeResolver
	RefreshBookSnapshot SnapshotRefresher
}

// Manager 管理有界任务队列、动态 1..4 并发调度、轻量索引持久化恢复与有序关闭。
type Manager struct {
	mu          sync.Mutex
	rootDir     string
	scratchDir  string
	concurrency int
	hooks       Hooks

	records          map[string]*indexEntry
	pendingDetails   map[string]*storedDetail
	runningSnapshots map[string]string
	order            []string // 创建时间升序 ID
	queue            []string // 待调度 queued 任务 ID
	running          map[string]context.CancelFunc
	pausedTasks      map[string]bool
	userCancelled    map[string]bool
	started          bool
	paused           bool
	shutting         bool
	wg               sync.WaitGroup
	cond             *sync.Cond
	corruptPath      string
	loadErr          error
	pendingPersist   bool
	stop             chan struct{}
	drained          chan struct{}
}

// NewManager 初始化任务队列管理器并从 state/tasks/index.json 恢复历史与待执行队列（调用 Start 启动调度循环）。
func NewManager(rootDir, scratchDir string, concurrency int, hooks Hooks) *Manager {
	if concurrency < 1 {
		concurrency = 1
	} else if concurrency > 4 {
		concurrency = 4
	}
	trimmedScratch := strings.TrimSpace(scratchDir)
	if trimmedScratch == "" && strings.TrimSpace(rootDir) != "" {
		trimmedScratch = storage.RunScratchDir(rootDir, uuid.NewV7().String())
	}
	m := &Manager{
		rootDir:          rootDir,
		scratchDir:       trimmedScratch,
		stop:             make(chan struct{}),
		drained:          make(chan struct{}),
		concurrency:      concurrency,
		hooks:            hooks,
		records:          make(map[string]*indexEntry),
		pendingDetails:   make(map[string]*storedDetail),
		runningSnapshots: make(map[string]string),
		running:          make(map[string]context.CancelFunc),
		pausedTasks:      make(map[string]bool),
		userCancelled:    make(map[string]bool),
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

// CorruptBackupPath 返回启动恢复时若 index.json 损坏而备份的路径。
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
		if entry, ok := m.records[id]; ok && entry.BookID == bookID && !entry.Status.IsTerminal() {
			count++
		}
	}
	for id := range m.running {
		if entry, ok := m.records[id]; ok && entry.BookID == bookID {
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
	add := func(dir string) {
		if isManagedSnapshotDir(m.rootDir, dir) {
			active[filepath.Clean(dir)] = struct{}{}
		}
	}
	for _, id := range m.queue {
		if entry, ok := m.records[id]; ok {
			add(entry.SnapshotDir)
		}
	}
	for id := range m.running {
		if entry, ok := m.records[id]; ok {
			add(entry.SnapshotDir)
		}
	}
	for _, dir := range m.runningSnapshots {
		add(dir)
	}
	return active
}

// List 返回所有任务轻量摘要（按创建时间倒序）。
func (m *Manager) List() []Summary {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]Summary, 0, len(m.order))
	for _, id := range slices.Backward(m.order) {
		if entry, ok := m.records[id]; ok {
			out = append(out, entry.Summary)
		}
	}
	return out
}

// LoadError 返回无法恢复任务索引时的错误，调用方可展示保留原文件的原因。
func (m *Manager) LoadError() error { return m.loadErr }

// Get 按 ID 按需读取单条完整任务详情（锁外读盘，避免阻塞队列与其他协程）。
func (m *Manager) Get(id string) (Record, error) {
	if err := validateTaskID(id); err != nil {
		return Record{}, err
	}
	m.mu.Lock()
	entry, ok := m.records[id]
	if !ok {
		m.mu.Unlock()
		return Record{}, apperr.New(apperr.CodeNotFound, "task not found").WithParam("id", id)
	}
	summary := entry.Summary
	var pendingCopy *storedDetail
	if pending := m.pendingDetails[id]; pending != nil {
		cp := cloneDetail(*pending)
		pendingCopy = &cp
	}
	m.mu.Unlock()

	if pendingCopy != nil {
		return assembleRecord(summary, *pendingCopy), nil
	}
	detail, err := readTaskDetail(m.rootDir, id)
	if err != nil {
		return Record{}, err
	}
	return assembleRecord(summary, detail), nil
}

// Shutdown 取消运行中任务并在 ctx 超时内等待所有 worker 安全退出，随后补写待落盘状态。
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
		if err := m.flushPendingDetails(); err != nil {
			return err
		}
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.pendingPersist {
			if err := m.persistIndexLocked(); err != nil {
				return err
			}
			m.pendingPersist = false
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
