package app

import (
	"log/slog"
	"runtime"
	"sync/atomic"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"librikit/internal/settings"
)

const (
	DefaultWindowWidth      = 1280
	DefaultWindowHeight     = 800
	MinWindowWidth          = 1024
	MinWindowHeight         = 680
	MacTitleBarHeightPoints = 52
)

type mainWindowLifecycle interface {
	UnMinimise()
	Show() application.Window
	Focus()
	Hide() application.Window
	IsFullscreen() bool
	UnFullscreen()
	IsVisible() bool
	IsMinimised() bool
	NativeWindow() unsafe.Pointer
}

// windowController 统一收口主窗口显隐、最小化还原与 macOS 全屏退场防黑屏处理。
type windowController struct {
	window                 mainWindowLifecycle
	appIcon                []byte
	platform               string
	setDock                func(unsafe.Pointer, bool, []byte)
	queryPlatformPresented func(unsafe.Pointer) (bool, bool)
	hideAfterUnFullscreen  atomic.Bool
}

func newWindowController(window mainWindowLifecycle, appIcon []byte) *windowController {
	return &windowController{
		window:                 window,
		appIcon:                appIcon,
		platform:               runtime.GOOS,
		setDock:                setDockVisible,
		queryPlatformPresented: platformWindowPresented,
	}
}

func (c *windowController) IsPresented() bool {
	if c == nil || c.window == nil {
		return false
	}
	if c.queryPlatformPresented != nil {
		if presented, ok := c.queryPlatformPresented(c.window.NativeWindow()); ok {
			return presented
		}
	}
	return c.window.IsVisible() && !c.window.IsMinimised()
}

func (c *windowController) Show() {
	if c == nil || c.window == nil {
		return
	}
	c.hideAfterUnFullscreen.Store(false)
	if c.setDock != nil {
		c.setDock(c.window.NativeWindow(), true, c.appIcon)
	}
	restoreAndShowWindow(c.window)
}

func (c *windowController) Hide() {
	if c == nil || c.window == nil {
		return
	}
	if c.window.IsFullscreen() {
		if c.platform == "darwin" {
			// macOS 原生全屏退出是异步 Space 动画；待退出全屏事件到达后再隐藏，
			// 避免动画未完成时提前 orderOut 导致窗口状态错乱或残留黑屏空间。
			c.hideAfterUnFullscreen.Store(true)
			c.window.UnFullscreen()
			return
		}
		c.window.UnFullscreen()
	}
	c.hideAfterUnFullscreen.Store(false)
	c.hideNow()
}

func (c *windowController) handleUnFullscreen() {
	if c == nil || c.window == nil {
		return
	}
	if c.hideAfterUnFullscreen.Swap(false) {
		c.hideNow()
	}
}

func (c *windowController) hideNow() {
	c.window.Hide()
	if c.setDock != nil {
		c.setDock(c.window.NativeWindow(), false, nil)
	}
}

// ResolveInitialDarkMode 根据主题偏好与系统外观决定首帧窗口背景是否为深色。
func ResolveInitialDarkMode(themePref string, systemDark bool) bool {
	switch themePref {
	case settings.ThemeDark:
		return true
	case settings.ThemeLight:
		return false
	default:
		return systemDark
	}
}

func createMainWindow(
	wailsApp *application.App,
	themePref string,
	appIcon []byte,
	closeAction func() string,
	quitApp func(),
) (application.Window, *windowController) {
	isDark := ResolveInitialDarkMode(themePref, wailsApp.Env.IsDarkMode())
	window := wailsApp.Window.NewWithOptions(MainWindowOptions(isDark))
	ctrl := newWindowController(window, appIcon)

	window.OnWindowEvent(events.Common.WindowUnFullscreen, func(*application.WindowEvent) {
		ctrl.handleUnFullscreen()
	})
	window.OnWindowEvent(events.Common.WindowFilesDropped, func(event *application.WindowEvent) {
		ctx := event.Context()
		if ctx == nil {
			return
		}
		target := ""
		if details := ctx.DropTargetDetails(); details != nil {
			target = details.Attributes[dropTargetAttrName]
		}
		paths := ctx.DroppedFiles()
		slog.Debug("window files dropped", "component", "window", "target", target, "count", len(paths))
		if len(paths) > 0 {
			window.EmitEvent(EventWindowFilesDrop, DroppedFilesPayload{
				Target: target,
				Paths:  paths,
			})
		}
	})

	window.RegisterHook(events.Common.WindowClosing, func(e *application.WindowEvent) {
		if closeAction != nil && closeAction() == settings.CloseActionQuit {
			e.Cancel()
			if quitApp != nil {
				quitApp()
			}
			return
		}
		ctrl.Hide()
		e.Cancel()
	})
	return window, ctrl
}

func restoreAndShowWindow(window mainWindowLifecycle) {
	if window == nil {
		return
	}
	if window.IsMinimised() {
		window.UnMinimise()
	}
	window.Show()
	window.Focus()
}

// MainWindowOptions 返回当前运行平台的主窗口配置。
func MainWindowOptions(darkMode bool) application.WebviewWindowOptions {
	return MainWindowOptionsForPlatform(runtime.GOOS, darkMode)
}

// MainWindowOptionsForPlatform 按平台声明标题栏融合策略：
// macOS 使用 HiddenInset 原生红绿灯交通灯 + 52pt 透明内嵌标题栏；
// Windows 使用 Frameless + NonClientRegionSupport + WebView2CompositionHosting 原生非客户区命中测试；
// Linux 保留原生窗口装饰。
func MainWindowOptionsForPlatform(platform string, darkMode bool) application.WebviewWindowOptions {
	background := application.NewRGB(248, 250, 252)
	if darkMode {
		background = application.NewRGB(10, 14, 22)
	}

	options := application.WebviewWindowOptions{
		Name:             "main",
		Title:            ApplicationName,
		Width:            DefaultWindowWidth,
		Height:           DefaultWindowHeight,
		MinWidth:         MinWindowWidth,
		MinHeight:        MinWindowHeight,
		URL:              "/",
		EnableFileDrop:   true,
		BackgroundColour: background,
		Mac: application.MacWindow{
			InvisibleTitleBarHeight: MacTitleBarHeightPoints,
			Backdrop:                application.MacBackdropTranslucent,
			TitleBar:                application.MacTitleBarHiddenInset,
		},
	}

	if platform == "windows" {
		options.Frameless = true
		options.Windows.NonClientRegionSupport = true
		options.Windows.WebView2CompositionHosting = true
	}

	return options
}
