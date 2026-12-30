package app

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"runtime"
	"sync"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"librikit/internal/i18n"
	"librikit/internal/settings"
	"librikit/internal/update"
)

// iconSet 汇总内嵌至二进制的应用与托盘运行时图标。
type iconSet struct {
	appIcon          []byte
	trayTemplateIcon []byte // macOS 菜单栏模板图像（单色 + Alpha）
	trayWindowsIcon  []byte // Windows 彩色多帧 ICO，按 SM_CXSMICON 选帧
	trayColorIcon    []byte // Linux StatusNotifierItem 彩色 PNG
}

// trayPlatformConfig 描述某个平台的托盘图标、标题提示与左键点击装配策略。
type trayPlatformConfig struct {
	icon        []byte
	template    bool   // 仅 macOS：交由 AppKit 按菜单栏外观着色
	label       string // 仅 Linux：StatusNotifierItem 标题（Tooltip 标题复用 label，避免重复传入相同 tooltip）
	tooltip     string // macOS 与 Windows 悬停提示
	clickToShow bool   // Windows 与 Linux 左键单击直接显示主窗口；macOS 保持原生菜单行为
}

func loadIcons(assets fs.FS) (iconSet, error) {
	var icons iconSet
	files := []struct {
		path  string
		label string
		dst   *[]byte
	}{
		{"assets/icons/app-icon.png", "app icon", &icons.appIcon},
		{"assets/icons/tray-icon.png", "tray template icon", &icons.trayTemplateIcon},
		{"assets/icons/tray-icon-windows.ico", "windows tray icon", &icons.trayWindowsIcon},
		{"assets/icons/tray-icon-color.png", "tray color icon", &icons.trayColorIcon},
	}
	for _, f := range files {
		data, err := fs.ReadFile(assets, f.path)
		if err != nil {
			return iconSet{}, fmt.Errorf("read %s: %w", f.label, err)
		}
		*f.dst = data
	}
	return icons, nil
}

func trayConfigForPlatform(goos string, icons iconSet) trayPlatformConfig {
	switch goos {
	case "darwin":
		return trayPlatformConfig{
			icon:     icons.trayTemplateIcon,
			template: true,
			tooltip:  ApplicationName,
		}
	case "windows":
		return trayPlatformConfig{
			icon:        icons.trayWindowsIcon,
			tooltip:     ApplicationName,
			clickToShow: true,
		}
	default:
		return trayPlatformConfig{
			icon:        icons.trayColorIcon,
			label:       ApplicationName,
			clickToShow: true,
		}
	}
}

// trayController 维护系统托盘图标与菜单；在 Wails 主线程就绪前延迟刷新，并对并发刷新请求串行合并。
type trayController struct {
	mu      sync.Mutex
	ready   bool
	pending bool
	running bool
	rebuild func()
}

func (t *trayController) refresh() {
	t.mu.Lock()
	if !t.ready || t.rebuild == nil || t.running {
		t.pending = true
		t.mu.Unlock()
		return
	}
	t.pending = false
	t.running = true
	t.mu.Unlock()
	go t.runLoop()
}

func (t *trayController) markReady() {
	t.mu.Lock()
	t.ready = true
	if !t.pending || t.rebuild == nil || t.running {
		t.mu.Unlock()
		return
	}
	t.pending = false
	t.running = true
	t.mu.Unlock()
	go t.runLoop()
}

func (t *trayController) runLoop() {
	for {
		t.mu.Lock()
		fn := t.rebuild
		t.mu.Unlock()
		if fn != nil {
			fn()
		}
		t.mu.Lock()
		if !t.pending || !t.ready || t.rebuild == nil {
			t.running = false
			t.mu.Unlock()
			return
		}
		t.pending = false
		t.mu.Unlock()
	}
}

type trayMenuState struct {
	labels     i18n.TrayLabels
	updateItem trayUpdateMenuItem
}

type trayActions struct {
	openWindow  func()
	checkUpdate func()
	openUpdater func()
	quit        func()
}

type trayDeps struct {
	app           *application.App
	windowCtrl    *windowController
	settingsStore *settings.Store
	updater       *update.Checker
	updateBridge  *updateStateBridge
	updaterWin    *updaterWindow
	icons         iconSet
}

func populateTrayMenu(
	menu *application.Menu,
	labels i18n.TrayLabels,
	updateItem trayUpdateMenuItem,
	actions trayActions,
) {
	menu.Clear()
	menu.Add(labels.OpenWindow).OnClick(func(*application.Context) {
		if actions.openWindow != nil {
			actions.openWindow()
		}
	})
	menu.AddSeparator()
	if updateItem.label != "" {
		item := menu.Add(updateItem.label).SetEnabled(updateItem.enabled)
		switch updateItem.action {
		case trayActionCheck:
			item.OnClick(func(*application.Context) {
				if actions.checkUpdate != nil {
					actions.checkUpdate()
				}
			})
		case trayActionOpen:
			item.OnClick(func(*application.Context) {
				if actions.openUpdater != nil {
					actions.openUpdater()
				}
			})
		}
	}
	menu.Add(labels.Quit).SetAccelerator("CmdOrCtrl+q").OnClick(func(*application.Context) {
		if actions.quit != nil {
			actions.quit()
		}
	})
}

func (t *trayController) init(appCtx context.Context, deps trayDeps) {
	wailsApp := deps.app
	windowCtrl := deps.windowCtrl
	settingsStore := deps.settingsStore
	updater := deps.updater
	updateBridge := deps.updateBridge
	updaterWin := deps.updaterWin
	icons := deps.icons

	tray := wailsApp.SystemTray.New()
	cfg := trayConfigForPlatform(runtime.GOOS, icons)
	if cfg.template {
		tray.SetTemplateIcon(cfg.icon)
	} else {
		tray.SetIcon(cfg.icon)
	}
	if cfg.tooltip != "" {
		tray.SetTooltip(cfg.tooltip)
	}
	if cfg.label != "" {
		tray.SetLabel(cfg.label)
	}
	if cfg.clickToShow {
		tray.OnClick(windowCtrl.Show)
	}

	actions := trayActions{
		openWindow: windowCtrl.Show,
		checkUpdate: func() {
			if updater == nil {
				return
			}
			go runTrayUpdateCheck(appCtx, updater.Check, updaterWin.Open, func(notice trayCheckNotice) {
				if updateBridge != nil {
					updateBridge.ShowTrayNotice(notice, trayCheckNoticeDuration)
				}
			})
		},
		openUpdater: updaterWin.Open,
		quit:        wailsApp.Quit,
	}

	trayMenu := application.NewMenu()
	var (
		initialized bool
		lastState   trayMenuState
	)
	loadState := func() trayMenuState {
		language := settings.Default().Language
		skippedVersion := ""
		if settingsStore != nil {
			cur, err := settingsStore.Get()
			if err != nil {
				slog.Warn("tray failed to load settings", "error", err)
			} else {
				if cur.Language != "" {
					language = cur.Language
				}
				skippedVersion = cur.SkippedUpdateVersion
			}
		}
		var updateState update.State
		if updater != nil {
			updateState = updater.State()
		}
		var notice trayCheckNotice
		if updateBridge != nil {
			notice = updateBridge.Notice()
		}
		labels := i18n.For(language).Tray
		return trayMenuState{
			labels:     labels,
			updateItem: buildTrayUpdateMenuItem(updateState, skippedVersion, notice, labels),
		}
	}
	apply := func(state trayMenuState) {
		if initialized && state == lastState {
			return
		}
		lastState = state
		populateTrayMenu(trayMenu, state.labels, state.updateItem, actions)
		tray.SetMenu(trayMenu)
		initialized = true
	}

	t.mu.Lock()
	t.rebuild = func() {
		state := loadState()
		application.InvokeSync(func() {
			apply(state)
		})
	}
	t.mu.Unlock()

	apply(loadState())
	wailsApp.Event.OnApplicationEvent(events.Common.ApplicationStarted, func(*application.ApplicationEvent) {
		t.markReady()
		t.refresh()
	})
}
