// Package service 编排 LibriKit 桌面端的受管书库、计算缓存、任务队列、预设库、设置管理、本地目录维护与应用生命周期。
package service

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
	"uuid"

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
)

const updatePauseTimeout = 5 * time.Second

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
	OnTaskChanged  func(task.Summary)
	OnTaskProgress func(task.ProgressEvent)
}

// Service 是桌面端核心用例编排服务，不感知 Wails 运行时。
type Service struct {
	rootDir           string
	runID             string
	runTmpDir         string
	version           string
	settingsStore     *settings.Store
	outputDirs        *storage.OutputDirsStore
	libraryMgr        *library.Manager
	presetStore       *preset.Store
	sessionMgr        *session.Manager
	taskMgr           *task.Manager
	logger            *slog.Logger
	logLevel          *slog.LevelVar
	openDirFn         func(string) error
	revealFn          func(string) error
	openPathFn        func(string) error
	callbacksMu       sync.RWMutex
	callbacks         EventCallbacks
	inFlightMu        sync.Mutex
	inFlightSnapshots map[string]int
}

// New 创建桌面服务实例并装配受管书库、预设库、按需计算缓存、进程级临时工作区与有界任务队列。
func New(rootDir, version string, settingsStore *settings.Store) *Service {
	if settingsStore == nil {
		settingsStore = settings.NewStore(rootDir)
	}
	curSettings, _ := settingsStore.Get()
	concurrency := curSettings.TaskConcurrency
	if concurrency < 1 || concurrency > 4 {
		concurrency = 2
	}

	runID := uuid.NewV7().String()
	runTmpDir := storage.RunTmpDir(rootDir, runID)
	scratchDir := storage.RunScratchDir(rootDir, runID)

	outputDirs := storage.NewOutputDirsStore(rootDir)
	libraryMgr := library.NewManager(rootDir, runID)
	presetStore := preset.NewStore(rootDir)
	sessionMgr := session.NewManager(libraryMgr, scratchDir)

	svc := &Service{
		rootDir:           rootDir,
		runID:             runID,
		runTmpDir:         runTmpDir,
		version:           version,
		settingsStore:     settingsStore,
		outputDirs:        outputDirs,
		libraryMgr:        libraryMgr,
		presetStore:       presetStore,
		sessionMgr:        sessionMgr,
		logger:            slog.Default(),
		openDirFn:         platform.OpenDirectory,
		revealFn:          platform.RevealPath,
		openPathFn:        platform.OpenPath,
		inFlightSnapshots: make(map[string]int),
	}

	svc.taskMgr = task.NewManager(rootDir, scratchDir, concurrency, task.Hooks{
		ResolveRecipe: presetStore.ResolveRecipe,
		RefreshBookSnapshot: func(ctx context.Context, bookID string, recipe libricore.Recipe) (string, func(), error) {
			dir, _, release, err := svc.freezeBookExportSnapshot(ctx, bookID, recipe)
			return dir, release, err
		},
		OnOutputDir: func(dir string) {
			if !svc.isInsideDataDir(dir) {
				_ = outputDirs.Record(dir)
			}
		},
		OnChanged: func(summary task.Summary) {
			svc.callbacksMu.RLock()
			fn := svc.callbacks.OnTaskChanged
			svc.callbacksMu.RUnlock()
			if fn != nil {
				fn(svc.localizeTaskSummary(summary))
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

// GetSettings 返回当前生效的应用设置。
func (s *Service) GetSettings() (settings.Settings, error) {
	return s.settingsStore.Get()
}

// UpdateSettings 持久化局部设置变更，同步动态日志级别与任务队列并发上限。
func (s *Service) UpdateSettings(patch settings.Patch) (settings.Settings, error) {
	if patch.DefaultOutput != nil && patch.DefaultOutput.Mode == settings.OutputModeCustom {
		if err := s.guardExternalPath(patch.DefaultOutput.Path); err != nil {
			return settings.Settings{}, err
		}
	}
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
	if err := storage.EnsureManagedDir(filepath.Clean(rootDir), target); err != nil {
		return apperr.Wrap(apperr.CodeInternal, "prepare managed directory", err)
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

// BeginUpdate 在执行应用内更新前暂停后台任务队列并等待运行中任务安全退出。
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

func (s *Service) localizeErrorCode(code string) string {
	if strings.TrimSpace(code) == "" {
		return ""
	}
	return i18n.FormatInlineError(apperr.New(apperr.Code(code), ""), s.Language())
}

func (s *Service) localizeTaskSummary(sum task.Summary) task.Summary {
	if text := s.localizeErrorCode(sum.ErrorCode); text != "" {
		sum.ErrorDetail = text
	}
	return sum
}

func (s *Service) localizeTaskSummaries(list []task.Summary) []task.Summary {
	if len(list) == 0 {
		return list
	}
	out := make([]task.Summary, len(list))
	for i, item := range list {
		out[i] = s.localizeTaskSummary(item)
	}
	return out
}

func (s *Service) localizeTaskRecord(rec task.Record) task.Record {
	if text := s.localizeErrorCode(rec.ErrorCode); text != "" {
		rec.ErrorDetail = text
	}
	return rec
}

func (s *Service) localizeImportPathsResult(res *library.ImportPathsResult) {
	if res == nil || len(res.Failed) == 0 {
		return
	}
	lang := s.Language()
	for i := range res.Failed {
		if err := res.Failed[i].Err(); err != nil {
			if text := i18n.FormatInlineError(apperr.From(err), lang); text != "" {
				res.Failed[i].Error = text
			}
		}
	}
}

func (s *Service) localizeImportPreviewEntries(entries []preset.ImportPreviewEntry) {
	if len(entries) == 0 {
		return
	}
	lang := s.Language()
	for i := range entries {
		if err := entries[i].Err(); err != nil {
			if text := i18n.FormatInlineError(apperr.From(err), lang); text != "" {
				entries[i].Warning = text
			}
		} else if reason := entries[i].WarningReason(); reason != "" {
			if text := i18n.ReasonText(reason, lang); text != "" {
				entries[i].Warning = text
			}
		}
	}
}
