// Package app 负责将 Wails v3 运行时、桌面窗口、系统托盘与 LibriKit 服务层装配起来。
package app

import (
	"context"
	"embed"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"runtime"
	"strings"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"librikit/internal/api"
	"librikit/internal/apperr"
	"librikit/internal/i18n"
	"librikit/internal/logging"
	"librikit/internal/service"
	"librikit/internal/settings"
	"librikit/internal/storage"
	"librikit/internal/task"
	"librikit/internal/update"
)

const (
	ApplicationName        = "LibriKit"
	ApplicationID          = "com.librikit.app"
	EventSettingsChanged   = "settings:changed"
	EventUpdateState       = "update:state"
	EventAppNavigate       = "app:navigate"
	EventWindowFilesDrop   = "window:files-dropped"
	EventSessionUpdated    = "session:updated"
	EventTaskChanged       = "task:changed"
	EventTaskProgress      = "task:progress"
	dropTargetAttrName     = "data-librikit-drop-target"
	serviceShutdownTimeout = 5 * time.Second
)

// DroppedFilesPayload 描述原生文件拖放事件载荷。
type DroppedFilesPayload struct {
	Target string   `json:"target"`
	Paths  []string `json:"paths"`
}

// SessionUpdatedPayload 描述工作台会话快照变更通知载荷。
type SessionUpdatedPayload struct {
	SessionID string `json:"sessionId"`
	Revision  uint64 `json:"revision"`
	Part      string `json:"part"`
}

func init() {
	application.RegisterEvent[settings.Settings](EventSettingsChanged)
	application.RegisterEvent[update.State](EventUpdateState)
	application.RegisterEvent[string](EventAppNavigate)
	application.RegisterEvent[DroppedFilesPayload](EventWindowFilesDrop)
	application.RegisterEvent[SessionUpdatedPayload](EventSessionUpdated)
	application.RegisterEvent[task.Summary](EventTaskChanged)
	application.RegisterEvent[task.ProgressEvent](EventTaskProgress)
}

func loadVersion(assets fs.FS) (string, error) {
	raw, err := fs.ReadFile(assets, "build/config.yml")
	if err != nil {
		return "", fmt.Errorf("read application version config: %w", err)
	}
	inInfo := false
	for line := range strings.SplitSeq(string(raw), "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		if !strings.HasPrefix(line, " ") && !strings.HasPrefix(line, "\t") {
			inInfo = strings.HasPrefix(trimmed, "info:")
			continue
		}
		if inInfo && strings.HasPrefix(trimmed, "version:") {
			rest, _, _ := strings.Cut(strings.TrimPrefix(trimmed, "version:"), "#")
			version := strings.Trim(strings.TrimSpace(rest), `"'`)
			if version != "" {
				return version, nil
			}
		}
	}
	return "", errors.New("missing info.version in build/config.yml")
}

// Run 装配领域服务、Wails 应用、主窗口、独立更新窗口与系统托盘，并阻塞运行直到应用退出。
func Run(assets embed.FS) error {
	version, err := loadVersion(assets)
	if err != nil {
		return err
	}
	icons, err := loadIcons(assets)
	if err != nil {
		return err
	}
	frontendFS, err := fs.Sub(assets, "frontend/dist")
	if err != nil {
		frontendFS = assets
	}

	rootDir, err := storage.DefaultRoot()
	if err != nil {
		return fmt.Errorf("initialize data directory: %w", err)
	}

	settingsStore := settings.NewStore(rootDir)
	initialSettings, settingsErr := settingsStore.Get()

	logLevel := &slog.LevelVar{}
	logLevel.Set(logging.LevelFromDebug(initialSettings.DebugLogging))
	logsDirErr := storage.EnsureManagedDir(rootDir, storage.LogsDir(rootDir))
	var (
		logOut     io.Writer = os.Stderr
		logRotator *logging.RotatingFile
		logOpenErr error
	)
	if logsDirErr == nil {
		logRotator, logOpenErr = logging.OpenRotatingFile(storage.LogPath(rootDir), logging.RotateOptions{})
		if logOpenErr == nil && logRotator != nil {
			logOut = logRotator
			defer func() { _ = logRotator.Close() }()
		}
	}
	desktopLogger := logging.NewLogger(logOut, logging.Options{
		Level:     logLevel,
		Component: "desktop",
	})
	slog.SetDefault(desktopLogger)
	if logsDirErr != nil {
		slog.Warn("failed to prepare managed logs directory; falling back to stderr", "error", logsDirErr)
	} else if logOpenErr != nil {
		slog.Warn("failed to open desktop rotating log file; falling back to stderr", "error", logOpenErr)
	}
	if settingsErr != nil {
		slog.Warn("failed to load initial settings; using defaults", "error", settingsErr)
	}
	slog.Info("desktop application initializing", "version", version, "os", runtime.GOOS, "arch", runtime.GOARCH, "log_level", logging.LevelName(logLevel.Level()))

	appService := service.New(rootDir, version, settingsStore)
	appService.SetLogger(desktopLogger, logLevel)
	appCtx, cancelApp := context.WithCancel(context.Background())
	defer cancelApp()

	var (
		mainWindow application.Window
		windowCtrl *windowController
		wailsApp   *application.App
		updaterWin *updaterWindow
		quitter    *quitGuard
	)
	appService.SetEventCallbacks(service.EventCallbacks{
		OnTaskChanged: func(rec task.Summary) {
			if wailsApp != nil {
				wailsApp.Event.Emit(EventTaskChanged, rec)
			}
		},
		OnTaskProgress: func(ev task.ProgressEvent) {
			if wailsApp != nil {
				wailsApp.Event.Emit(EventTaskProgress, ev)
			}
		},
	})

	tray := &trayController{}
	updater := newUpdater(version, appService, func() *application.App {
		return wailsApp
	}, func() {
		updaterWin.AllowClose()
		quitter.markRestarting()
	})
	updaterWin = newUpdaterWindow(func() *application.App {
		return wailsApp
	}, settingsStore, updater)
	updateBridge := newUpdateStateBridge(
		updater.State(),
		initialSettings.SkippedUpdateVersion,
		initialSettings.Revision,
		func(state update.State) {
			if wailsApp != nil {
				wailsApp.Event.Emit(EventUpdateState, state)
			}
		},
		tray.refresh,
	)
	updater.SetStateListener(updateBridge.HandleState)

	quitter = &quitGuard{
		hasRunning: func() bool {
			return shouldConfirmRunningTasksQuit(updater.State().Phase, appService.HasRunningTasks())
		},
		confirmQuit: func() bool {
			if wailsApp == nil {
				return true
			}
			windowCtrl.Show()
			labels := i18n.For(appService.Language()).Dialogs
			dlg := wailsApp.Dialog.Question().
				SetTitle(labels.QuitConfirmTitle).
				SetMessage(labels.QuitConfirmMessage).
				AttachToWindow(mainWindow)
			confirmed := false
			yesBtn := dlg.AddButton(i18n.For(appService.Language()).Tray.Quit).OnClick(func() {
				confirmed = true
			})
			dlg.AddButton(labels.Cancel)
			dlg.SetDefaultButton(yesBtn)
			dlg.Show()
			return confirmed
		},
		stop: func(ctx context.Context) error {
			resumeUpdate, err := updater.PrepareQuit(ctx)
			if err != nil {
				return err
			}
			shutdownCtx, shutdownCancel := context.WithTimeout(ctx, serviceShutdownTimeout)
			defer shutdownCancel()
			if err := appService.Shutdown(shutdownCtx); err != nil {
				resumeUpdate()
				return err
			}
			return nil
		},
		quit: func() {
			updaterWin.AllowClose()
			wailsApp.Quit()
		},
		onError: func(err error) {
			slog.Warn("application quit failed", "error", err)
			tray.refresh()
			windowCtrl.Show()
			wailsApp.Dialog.Error().SetTitle(ApplicationName).
				SetMessage(i18n.FormatError(apperr.From(err), appService.Language())).
				AttachToWindow(mainWindow).Show()
		},
	}

	openBrowser := func(rawURL string) error {
		return wailsApp.Browser.OpenURL(rawURL)
	}
	settingsAPI := api.NewSettingsAPI(appService, func(next settings.Settings) {
		updateBridge.SyncSkipped(next.SkippedUpdateVersion, next.Revision)
		if wailsApp != nil {
			wailsApp.Event.Emit(EventSettingsChanged, next)
		}
		tray.refresh()
	})
	systemAPI := api.NewSystemAPI(appService, api.SystemHandlers{
		OpenURL: openBrowser,
		PickFiles: func() ([]string, error) {
			labels := i18n.For(appService.Language()).Dialogs
			return wailsApp.Dialog.OpenFile().
				SetTitle(labels.PickFilesTitle).
				AddFilter(labels.TextFilesFilter, "*.txt;*.md;*.markdown").
				AttachToWindow(mainWindow).
				PromptForMultipleSelection()
		},
		PickDirectory: func() (string, error) {
			labels := i18n.For(appService.Language()).Dialogs
			return wailsApp.Dialog.OpenFile().
				SetTitle(labels.PickDirectoryTitle).
				CanChooseDirectories(true).
				CanChooseFiles(false).
				AttachToWindow(mainWindow).
				PromptForSingleSelection()
		},
	})
	updateAPI := api.NewUpdateAPI(updater, appService, updaterWin.Open, openBrowser)
	workbenchAPI := api.NewWorkbenchAPI(appService, func(sessionID string, revision uint64, part string) {
		if wailsApp != nil {
			wailsApp.Event.Emit(EventSessionUpdated, SessionUpdatedPayload{
				SessionID: sessionID,
				Revision:  revision,
				Part:      part,
			})
		}
	})
	mergeAPI := api.NewMergeAPI(appService)
	taskAPI := api.NewTaskAPI(appService)
	presetAPI := api.NewPresetAPI(appService)

	wailsLogger := slog.New(logging.WithMinLevel(desktopLogger.Handler(), slog.LevelWarn)).With("component", "wails")
	wailsApp = application.New(application.Options{
		Logger:   wailsLogger,
		LogLevel: slog.LevelWarn,
		MarshalError: func(err error) []byte {
			localized := i18n.LocalizeError(apperr.From(err), appService.Language())
			raw, marshalErr := json.Marshal(localized, jsontext.AllowInvalidUTF8(true))
			if marshalErr != nil {
				slog.Warn("marshal localized error failed", "error", marshalErr)
				return []byte(`{"code":"internal_error","message":"internal error"}`)
			}
			return raw
		},
		Name:        ApplicationName,
		Description: "Desktop workbench for books and long-form text",
		Icon:        icons.appIcon,
		KeyBindings: map[string]func(application.Window){
			"CmdOrCtrl+q": func(application.Window) { wailsApp.Quit() },
		},
		ShouldQuit: quitter.shouldQuit,
		OnShutdown: func() {
			cancelApp()
			updateBridge.Stop()
			updaterWin.AllowClose()
			updater.CleanupStaged()
			ctx, cancel := context.WithTimeout(context.Background(), serviceShutdownTimeout)
			defer cancel()
			if err := appService.Shutdown(ctx); err != nil {
				slog.Warn("service shutdown failed", "error", err)
			}
		},
		Services: []application.Service{
			application.NewService(settingsAPI),
			application.NewService(systemAPI),
			application.NewService(updateAPI),
			application.NewService(workbenchAPI),
			application.NewService(mergeAPI),
			application.NewService(taskAPI),
			application.NewService(presetAPI),
		},
		Assets: application.AssetOptions{
			Handler:    application.AssetFileServerFS(frontendFS),
			Middleware: WithSecurityHeaders(nil),
		},
		SingleInstance: &application.SingleInstanceOptions{
			UniqueID: ApplicationID,
			OnSecondInstanceLaunch: func(data application.SecondInstanceData) {
				windowCtrl.Show()
				if len(data.Args) > 1 {
					wailsApp.Event.Emit(EventWindowFilesDrop, DroppedFilesPayload{
						Target: "workbench",
						Paths:  data.Args[1:],
					})
				}
			},
		},
		Mac:     macAppOptions(),
		Windows: windowsAppOptions(),
		Linux:   linuxAppOptions(),
	})

	if appMenu := applicationMenuForPlatform(runtime.GOOS); appMenu != nil {
		wailsApp.Menu.Set(appMenu)
	}

	mainWindow, windowCtrl = createMainWindow(
		wailsApp,
		initialSettings.Theme,
		icons.appIcon,
		func() string {
			cur, _ := settingsStore.Get()
			return cur.CloseAction
		},
		func() { wailsApp.Quit() },
	)
	tray.init(appCtx, trayDeps{
		app:           wailsApp,
		windowCtrl:    windowCtrl,
		settingsStore: settingsStore,
		updater:       updater,
		updateBridge:  updateBridge,
		updaterWin:    updaterWin,
		icons:         icons,
	})

	wailsApp.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		go update.CleanupOldArtifacts()
		go appService.Bootstrap(appCtx)
		startAutoUpdateCheck(appCtx, settingsStore, updater)
	})
	if runtime.GOOS == "darwin" {
		wailsApp.Event.OnApplicationEvent(events.Mac.ApplicationShouldHandleReopen, func(*application.ApplicationEvent) {
			windowCtrl.Show()
		})
	}

	if err := wailsApp.Run(); err != nil {
		slog.Error("desktop application exited with error", "error", err)
		return err
	}
	return nil
}

func macAppOptions() application.MacOptions {
	return application.MacOptions{
		ApplicationShouldTerminateAfterLastWindowClosed: false,
	}
}

func windowsAppOptions() application.WindowsOptions {
	return application.WindowsOptions{
		DisableQuitOnLastWindowClosed: true,
	}
}

func linuxAppOptions() application.LinuxOptions {
	return application.LinuxOptions{
		ApplicationID:                 ApplicationID,
		DisableQuitOnLastWindowClosed: true,
	}
}
