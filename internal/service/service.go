// Package service 编排 LibriKit 桌面端的受管书库、计算缓存、任务队列、预设库、设置管理、本地目录维护与应用生命周期。
package service

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"librikit/internal/apperr"
	"librikit/internal/i18n"
	"librikit/internal/library"
	"librikit/internal/logging"
	"librikit/internal/platform"
	"librikit/internal/preset"
	"librikit/internal/session"
	"librikit/internal/settings"
	"librikit/internal/storage"
	"librikit/internal/task"
	"librikit/libricore"
	"librikit/libricore/pipeline"
)

const (
	cacheMaxAge        = 24 * time.Hour
	updatePauseTimeout = 5 * time.Second
)

// AppInfo 描述桌面端关于页与前端初始化所需的系统环境信息。
type AppInfo struct {
	Version               string `json:"version"`
	OS                    string `json:"os"`
	Arch                  string `json:"arch"`
	DataDir               string `json:"dataDir"`
	SystemLocale          string `json:"systemLocale"`
	CorruptSettingsBackup string `json:"corruptSettingsBackup,omitempty"`
}

// EventCallbacks 由桌面应用外壳注入，用于将后台任务事件广播到前端。
type EventCallbacks struct {
	OnTaskChanged  func(task.Record)
	OnTaskProgress func(task.ProgressEvent)
}

// Service 是桌面端核心用例编排服务，不感知 Wails 运行时。
type Service struct {
	rootDir       string
	version       string
	settingsStore *settings.Store
	outputDirs    *storage.OutputDirsStore
	libraryMgr    *library.Manager
	presetStore   *preset.Store
	sessionMgr    *session.Manager
	taskMgr       *task.Manager
	logger        *slog.Logger
	logLevel      *slog.LevelVar
	openDirFn     func(string) error
	revealFn      func(string) error
	openPathFn    func(string) error
	callbacksMu   sync.RWMutex
	callbacks     EventCallbacks
}

// New 创建桌面服务实例并装配受管书库、预设库、按需计算缓存与有界任务队列。
func New(rootDir, version string, settingsStore *settings.Store) *Service {
	if settingsStore == nil {
		settingsStore = settings.NewStore(rootDir)
	}
	curSettings, _ := settingsStore.Get()
	concurrency := curSettings.TaskConcurrency
	if concurrency < 1 || concurrency > 4 {
		concurrency = 2
	}

	outputDirs := storage.NewOutputDirsStore(rootDir)
	libraryMgr := library.NewManager(rootDir)
	presetStore := preset.NewStore(rootDir)
	sessionMgr := session.NewManager(libraryMgr, storage.CacheDir(rootDir))

	svc := &Service{
		rootDir:       rootDir,
		version:       version,
		settingsStore: settingsStore,
		outputDirs:    outputDirs,
		libraryMgr:    libraryMgr,
		presetStore:   presetStore,
		sessionMgr:    sessionMgr,
		logger:        slog.Default(),
		openDirFn:     platform.OpenDirectory,
		revealFn:      platform.RevealPath,
		openPathFn:    platform.OpenPath,
	}

	svc.taskMgr = task.NewManager(rootDir, concurrency, task.Hooks{
		ResolveRecipe: presetStore.ResolveRecipe,
		RefreshBookSnapshot: func(ctx context.Context, bookID string, recipe libricore.Recipe) (string, error) {
			dir, _, err := svc.freezeBookExportSnapshot(ctx, bookID, recipe)
			return dir, err
		},
		OnOutputDir: func(dir string) {
			_ = outputDirs.Record(dir)
		},
		OnChanged: func(rec task.Record) {
			svc.callbacksMu.RLock()
			fn := svc.callbacks.OnTaskChanged
			svc.callbacksMu.RUnlock()
			if fn != nil {
				fn(rec)
			}
		},
		OnProgress: func(ev task.ProgressEvent) {
			svc.callbacksMu.RLock()
			fn := svc.callbacks.OnTaskProgress
			svc.callbacksMu.RUnlock()
			if fn != nil {
				fn(ev)
			}
		},
	})
	return svc
}

// SetEventCallbacks 注册任务变更与进度事件回调（供 internal/app 桥接至 Wails 事件总线）。
func (s *Service) SetEventCallbacks(cb EventCallbacks) {
	s.callbacksMu.Lock()
	s.callbacks = cb
	s.callbacksMu.Unlock()
}

// SetLogger 注入共享日志器与动态日志级别控制变量。
func (s *Service) SetLogger(logger *slog.Logger, level *slog.LevelVar) {
	if logger != nil {
		s.logger = logger
	}
	s.logLevel = level
}

// GetAppInfo 返回客户端版本、系统平台、数据目录与系统语言信息。
func (s *Service) GetAppInfo() AppInfo {
	return AppInfo{
		Version:               s.version,
		OS:                    runtime.GOOS,
		Arch:                  runtime.GOARCH,
		DataDir:               s.rootDir,
		SystemLocale:          string(i18n.SystemLocale()),
		CorruptSettingsBackup: s.settingsStore.CorruptBackupPath(),
	}
}

// Bootstrap 初始化本地数据目录布局、恢复未完成的书库目录替换事务、清理过期缓存与崩溃输出残留，并启动任务调度循环。
func (s *Service) Bootstrap(ctx context.Context) {
	if ctx == nil {
		ctx = context.Background()
	}
	if ctx.Err() != nil {
		return
	}
	for _, dir := range []string{
		s.rootDir,
		storage.BooksDir(s.rootDir),
		storage.StateDir(s.rootDir),
		storage.LogsDir(s.rootDir),
		storage.CacheDir(s.rootDir),
		storage.PresetsDir(s.rootDir),
	} {
		if ctx.Err() != nil {
			return
		}
		if strings.TrimSpace(dir) == "" {
			continue
		}
		if err := storage.EnsurePrivateDir(dir); err != nil {
			s.logger.Warn("prepare data directory failed", "component", "service", "error", err)
		}
	}
	if strings.TrimSpace(s.rootDir) != "" {
		if err := storage.MarkDataDirNoIndex(s.rootDir); err != nil {
			s.logger.Warn("mark data directory no-index failed", "component", "service", "error", err)
		}
	}
	if err := s.libraryMgr.BootstrapRecover(ctx); err != nil {
		s.logger.Warn("recover managed library failed", "component", "service", "error", err)
	}
	s.cleanupStaleCache(ctx, time.Now())
	s.cleanupStaleOutputTemps(ctx)
	if ctx.Err() != nil {
		return
	}
	s.taskMgr.Start()
}

func (s *Service) cleanupStaleCache(ctx context.Context, now time.Time) {
	if ctx.Err() != nil {
		return
	}
	cacheDir := storage.CacheDir(s.rootDir)
	entries, err := os.ReadDir(cacheDir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if ctx.Err() != nil {
			return
		}
		name := entry.Name()
		if name == taskSnapshotsDirName {
			// 任务快照容器目录本身长期保留，仅逐项回收已过期且未被活跃任务引用的孤儿快照子目录。
			s.cleanupStaleTaskSnapshots(ctx, filepath.Join(cacheDir, name), now)
			continue
		}
		info, statErr := entry.Info()
		if statErr != nil {
			continue
		}
		if now.Sub(info.ModTime()) > cacheMaxAge {
			_ = storage.RemoveAllWithRetry(filepath.Join(cacheDir, name))
		}
	}
}

func (s *Service) cleanupStaleTaskSnapshots(ctx context.Context, snapshotsDir string, now time.Time) {
	entries, err := os.ReadDir(snapshotsDir)
	if err != nil {
		return
	}
	active := s.taskMgr.ActiveBookSnapshotDirs()
	for _, entry := range entries {
		if ctx.Err() != nil {
			return
		}
		name := entry.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		target := filepath.Clean(filepath.Join(snapshotsDir, name))
		if _, inUse := active[target]; inUse {
			continue
		}
		info, statErr := entry.Info()
		if statErr != nil {
			continue
		}
		if now.Sub(info.ModTime()) > cacheMaxAge {
			_ = storage.RemoveAllWithRetry(target)
		}
	}
}

func (s *Service) cleanupStaleOutputTemps(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	for _, dir := range s.outputDirs.List() {
		if ctx.Err() != nil {
			return
		}
		if removed := pipeline.CleanupStaleOutputs(dir); removed > 0 {
			s.logger.Info("cleaned stale publish temp directories", "component", "service", "count", removed)
		}
	}
}

// GetSettings 返回当前生效的应用设置。
func (s *Service) GetSettings() (settings.Settings, error) {
	return s.settingsStore.Get()
}

// UpdateSettings 持久化局部设置变更，同步动态日志级别与任务队列并发上限。
func (s *Service) UpdateSettings(patch settings.Patch) (settings.Settings, error) {
	updated, err := s.settingsStore.Update(patch)
	if err != nil {
		return settings.Settings{}, err
	}
	if s.logLevel != nil {
		s.logLevel.Set(logging.LevelFromDebug(updated.DebugLogging))
	}
	s.taskMgr.SetConcurrency(updated.TaskConcurrency)
	return updated, nil
}

// Language 返回当前用户偏好的界面语言。
func (s *Service) Language() string {
	return s.settingsStore.Language()
}

// OpenLogsDir 确保日志目录存在且安全后在系统文件管理器中打开。
func (s *Service) OpenLogsDir() error {
	return s.openManagedDir(storage.LogsDir(s.rootDir))
}

// OpenDataDir 确保数据根目录存在且安全后在系统文件管理器中打开。
func (s *Service) OpenDataDir() error {
	return s.openManagedDir(s.rootDir)
}

func (s *Service) openManagedDir(dir string) error {
	rootDir := strings.TrimSpace(s.rootDir)
	if rootDir == "" || !filepath.IsAbs(filepath.Clean(rootDir)) {
		return apperr.New(apperr.CodeInternal, "data directory is not configured")
	}
	target := filepath.Clean(dir)
	if target == "" || target == "." || !filepath.IsAbs(target) {
		return apperr.New(apperr.CodeInternal, "target directory is invalid")
	}
	if err := ensureSafeDirNotSymlink(filepath.Clean(rootDir)); err != nil {
		return err
	}
	if err := ensureSafeDir(target); err != nil {
		return err
	}
	opener := s.openDirFn
	if opener == nil {
		opener = platform.OpenDirectory
	}
	if err := opener(target); err != nil {
		s.logger.Warn("open directory failed", "component", "service", "error", err)
		return apperr.Wrap(apperr.CodeInternal, "open directory", err)
	}
	return nil
}

// RevealPath 在系统文件管理器中定位指定路径。
func (s *Service) RevealPath(target string) error {
	fn := s.revealFn
	if fn == nil {
		fn = platform.RevealPath
	}
	if err := fn(target); err != nil {
		return apperr.Wrap(apperr.CodeNotFound, "reveal path", err)
	}
	return nil
}

// OpenPath 使用系统默认程序打开指定路径。
func (s *Service) OpenPath(target string) error {
	fn := s.openPathFn
	if fn == nil {
		fn = platform.OpenPath
	}
	if err := fn(target); err != nil {
		if errors.Is(err, platform.ErrUnsafeOpenTarget) {
			return apperr.Wrap(apperr.CodeInvalidConfig, "open path", err)
		}
		return apperr.Wrap(apperr.CodeNotFound, "open path", err)
	}
	return nil
}

// HasRunningTasks 报告当前是否存在运行中或排队中的后台处理任务。
func (s *Service) HasRunningTasks() bool {
	return s.taskMgr.HasRunning()
}

// BeginUpdate 在执行应用内自更新替换前暂停后台任务队列并等待运行中任务安全退出。
func (s *Service) BeginUpdate(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	pauseCtx, cancel := context.WithTimeout(ctx, updatePauseTimeout)
	defer cancel()
	return s.taskMgr.Pause(pauseCtx)
}

// EndUpdate 在自更新事务结束后释放维护态；非重启场景自动恢复任务调度。
func (s *Service) EndUpdate(restarting bool) {
	if !restarting {
		s.taskMgr.Resume()
	}
}

// Shutdown 在应用退出前关闭全部计算缓存并有序停止后台任务 worker。
func (s *Service) Shutdown(ctx context.Context) error {
	s.sessionMgr.CloseAll()
	return s.taskMgr.Shutdown(ctx)
}

func ensureSafeDirNotSymlink(dir string) error {
	info, err := os.Lstat(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return apperr.Wrap(apperr.CodeInternal, "inspect data directory", err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return apperr.New(apperr.CodeInternal, "data directory must be a regular directory")
	}
	return nil
}

func ensureSafeDir(dir string) error {
	if info, err := os.Lstat(dir); err == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return apperr.New(apperr.CodeInternal, "target directory must be a regular directory")
		}
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return apperr.Wrap(apperr.CodeInternal, "inspect target directory", err)
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return apperr.Wrap(apperr.CodeInternal, "create target directory", err)
	}
	return nil
}
