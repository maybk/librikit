package app

import (
	"runtime"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"librikit/internal/i18n"
	"librikit/internal/settings"
	"librikit/internal/update"
)

const (
	UpdaterWindowName   = "updater"
	UpdaterWindowURL    = "/#/updater"
	UpdaterWindowWidth  = 448
	UpdaterWindowHeight = 176
)

// UpdaterWindowOptions 返回当前运行平台的独立更新窗口配置。
func UpdaterWindowOptions(darkMode bool, language string) application.WebviewWindowOptions {
	return UpdaterWindowOptionsForPlatform(runtime.GOOS, darkMode, language)
}

// UpdaterWindowOptionsForPlatform 按平台构建无边框、固定尺寸的独立更新窗口配置：
// macOS 使用原生圆角无边框框架并隐藏全部交通灯；
// Windows 沿用 Frameless + NonClientRegionSupport + WebView2CompositionHosting；
// Linux 使用无边框窗口并由前端补充外沿 1px 描边。
func UpdaterWindowOptionsForPlatform(platform string, darkMode bool, language string) application.WebviewWindowOptions {
	// 首屏底色对齐前端 --popover 语义色（亮色白底 / 暗色 --kit-graphite-3 = oklch(0.222 0.018 234)）。
	background := application.NewRGB(255, 255, 255)
	if darkMode {
		background = application.NewRGB(19, 29, 34)
	}
	title := strings.TrimSpace(i18n.For(language).Tray.UpdaterWindowTitle)
	if title == "" {
		title = ApplicationName
	}

	options := application.WebviewWindowOptions{
		Name:                  UpdaterWindowName,
		Title:                 title,
		Width:                 UpdaterWindowWidth,
		Height:                UpdaterWindowHeight,
		MinWidth:              UpdaterWindowWidth,
		MinHeight:             UpdaterWindowHeight,
		MaxWidth:              UpdaterWindowWidth,
		MaxHeight:             UpdaterWindowHeight,
		DisableResize:         true,
		Frameless:             true,
		Hidden:                true,
		InitialPosition:       application.WindowCentered,
		MinimiseButtonState:   application.ButtonHidden,
		MaximiseButtonState:   application.ButtonHidden,
		CloseButtonState:      application.ButtonHidden,
		FullscreenButtonState: application.ButtonHidden,
		URL:                   UpdaterWindowURL,
		BackgroundColour:      background,
	}

	if platform == "windows" {
		options.Windows.NonClientRegionSupport = true
		options.Windows.WebView2CompositionHosting = true
	}

	return options
}

type updaterWindowView interface {
	Center()
	Show() application.Window
	Focus()
	RegisterHook(eventType events.WindowEventType, callback func(event *application.WindowEvent)) func()
	OnWindowEvent(eventType events.WindowEventType, callback func(event *application.WindowEvent)) func()
}

type updaterWindowConfig struct {
	checker           *update.Checker
	resolveAppearance func() (darkMode bool, language string)
	createWindow      func(darkMode bool, language string) updaterWindowView
	activate          func()
	runOnUI           func(func())
}

// updaterWindow 管理按需创建、关闭即销毁的独立更新窗口单例。
type updaterWindow struct {
	checker           *update.Checker
	resolveAppearance func() (darkMode bool, language string)
	createWindow      func(darkMode bool, language string) updaterWindowView
	activate          func()
	runOnUI           func(func())

	allowClose atomic.Bool

	mu       sync.Mutex
	win      updaterWindowView
	creating bool
	ready    bool
}

func newUpdaterWindow(
	getApp func() *application.App,
	settingsStore *settings.Store,
	checker *update.Checker,
) *updaterWindow {
	return newUpdaterWindowWithConfig(updaterWindowConfig{
		checker: checker,
		resolveAppearance: func() (bool, string) {
			defaults := settings.Default()
			themePref := defaults.Theme
			language := defaults.Language
			if settingsStore != nil {
				if cur, err := settingsStore.Get(); err == nil {
					themePref = cur.Theme
					if cur.Language != "" {
						language = cur.Language
					}
				}
			}
			systemDark := false
			if wailsApp := getApp(); wailsApp != nil {
				systemDark = wailsApp.Env.IsDarkMode()
			}
			return ResolveInitialDarkMode(themePref, systemDark), language
		},
		createWindow: func(darkMode bool, language string) updaterWindowView {
			wailsApp := getApp()
			if wailsApp == nil {
				return nil
			}
			return wailsApp.Window.NewWithOptions(UpdaterWindowOptions(darkMode, language))
		},
		activate: activateApp,
		runOnUI:  application.InvokeAsync,
	})
}

func newUpdaterWindowWithConfig(cfg updaterWindowConfig) *updaterWindow {
	if cfg.resolveAppearance == nil {
		cfg.resolveAppearance = func() (bool, string) { return false, settings.Default().Language }
	}
	if cfg.activate == nil {
		cfg.activate = func() {}
	}
	if cfg.runOnUI == nil {
		cfg.runOnUI = func(fn func()) { fn() }
	}
	return &updaterWindow{
		checker:           cfg.checker,
		resolveAppearance: cfg.resolveAppearance,
		createWindow:      cfg.createWindow,
		activate:          cfg.activate,
		runOnUI:           cfg.runOnUI,
	}
}

// AllowClose 标记应用正在退出或重启，放行后续更新窗口关闭事件。
func (u *updaterWindow) AllowClose() {
	if u == nil {
		return
	}
	u.allowClose.Store(true)
}

// Open 按需创建或前置聚焦独立更新窗口。
func (u *updaterWindow) Open() {
	if u == nil {
		return
	}
	u.runOnUI(u.openOrFocus)
}

func (u *updaterWindow) shouldBlockClose() bool {
	if u.allowClose.Load() || u.checker == nil {
		return false
	}
	return u.checker.State().Phase.IsLocked()
}

func (u *updaterWindow) present(win updaterWindowView, center bool) {
	if win == nil {
		return
	}
	if center {
		win.Center()
	}
	u.activate()
	win.Show()
	win.Focus()
}

func (u *updaterWindow) openOrFocus() {
	u.mu.Lock()
	existing := u.win
	ready := u.ready
	creating := u.creating
	if existing == nil && !creating {
		u.creating = true
	}
	u.mu.Unlock()

	if existing != nil {
		if ready {
			u.present(existing, false)
		}
		return
	}
	if creating || u.createWindow == nil {
		return
	}

	darkMode, language := u.resolveAppearance()
	win := u.createWindow(darkMode, language)
	if win == nil {
		u.mu.Lock()
		u.creating = false
		u.mu.Unlock()
		return
	}

	u.mu.Lock()
	u.win = win
	u.creating = false
	u.ready = false
	u.mu.Unlock()

	var showOnce sync.Once
	win.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if u.shouldBlockClose() {
			e.Cancel()
			return
		}
		u.mu.Lock()
		if u.win == win {
			u.win = nil
			u.ready = false
		}
		u.mu.Unlock()
	})
	win.OnWindowEvent(events.Common.WindowRuntimeReady, func(*application.WindowEvent) {
		showOnce.Do(func() {
			u.mu.Lock()
			stillCurrent := u.win == win
			if stillCurrent {
				u.ready = true
			}
			u.mu.Unlock()
			if stillCurrent {
				u.present(win, true)
			}
		})
	})
}
