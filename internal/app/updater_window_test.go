package app

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"

	"librikit/internal/i18n"
	"librikit/internal/settings"
	"librikit/internal/update"
)

type fakeUpdaterView struct {
	mu           sync.Mutex
	centerCalls  int
	showCalls    int
	focusCalls   int
	closingHook  func(*application.WindowEvent)
	readyHandler func(*application.WindowEvent)
}

func (f *fakeUpdaterView) Center() {
	f.mu.Lock()
	f.centerCalls++
	f.mu.Unlock()
}

func (f *fakeUpdaterView) Show() application.Window {
	f.mu.Lock()
	f.showCalls++
	f.mu.Unlock()
	return nil
}

func (f *fakeUpdaterView) Focus() {
	f.mu.Lock()
	f.focusCalls++
	f.mu.Unlock()
}

func (f *fakeUpdaterView) RegisterHook(eventType events.WindowEventType, callback func(*application.WindowEvent)) func() {
	f.mu.Lock()
	if eventType == events.Common.WindowClosing {
		f.closingHook = callback
	}
	f.mu.Unlock()
	return func() {}
}

func (f *fakeUpdaterView) OnWindowEvent(eventType events.WindowEventType, callback func(*application.WindowEvent)) func() {
	f.mu.Lock()
	if eventType == events.Common.WindowRuntimeReady {
		f.readyHandler = callback
	}
	f.mu.Unlock()
	return func() {}
}

func (f *fakeUpdaterView) fireReady() {
	f.mu.Lock()
	h := f.readyHandler
	f.mu.Unlock()
	if h != nil {
		h(nil)
	}
}

func (f *fakeUpdaterView) fireClosing() bool {
	f.mu.Lock()
	h := f.closingHook
	f.mu.Unlock()
	ev := application.NewWindowEvent()
	if h != nil {
		h(ev)
	}
	return ev.IsCancelled()
}

func TestUpdaterWindowOptionsAcrossPlatformsAndLocales(t *testing.T) {
	lightZh := UpdaterWindowOptionsForPlatform("darwin", false, "zh-CN")
	if lightZh.Name != UpdaterWindowName || lightZh.URL != UpdaterWindowURL || lightZh.Title != "软件更新" {
		t.Fatalf("unexpected darwin light zh options: %+v", lightZh)
	}
	if lightZh.Width != UpdaterWindowWidth || lightZh.Height != UpdaterWindowHeight || !lightZh.Frameless || !lightZh.Hidden || !lightZh.DisableResize {
		t.Fatalf("unexpected updater window geometry/flags: %+v", lightZh)
	}
	if lightZh.BackgroundColour != application.NewRGB(255, 255, 255) {
		t.Fatalf("light background = %+v, want rgb(255,255,255)", lightZh.BackgroundColour)
	}

	darkEnWin := UpdaterWindowOptionsForPlatform("windows", true, "en-US")
	if darkEnWin.Title != "Software Update" {
		t.Fatalf("en-US title = %q, want Software Update", darkEnWin.Title)
	}
	if darkEnWin.BackgroundColour != application.NewRGB(19, 29, 34) {
		t.Fatalf("dark background = %+v, want rgb(19,29,34)", darkEnWin.BackgroundColour)
	}
	if !darkEnWin.Windows.NonClientRegionSupport || !darkEnWin.Windows.WebView2CompositionHosting {
		t.Fatalf("windows updater window must enable NonClientRegionSupport and WebView2CompositionHosting")
	}

	linuxOpts := UpdaterWindowOptionsForPlatform("linux", false, "en-US")
	if !linuxOpts.Frameless || linuxOpts.Windows.NonClientRegionSupport {
		t.Fatalf("unexpected linux options: %+v", linuxOpts)
	}
}

func TestUpdaterWindowSingletonLifecycleAndCloseLock(t *testing.T) {
	checker := update.NewChecker("0.1.0")
	var (
		created  []*fakeUpdaterView
		activate atomic.Int32
	)
	u := newUpdaterWindowWithConfig(updaterWindowConfig{
		checker:           checker,
		resolveAppearance: func() (bool, string) { return true, "zh-CN" },
		createWindow: func(darkMode bool, language string) updaterWindowView {
			if !darkMode || language != "zh-CN" {
				t.Errorf("createWindow received dark=%v lang=%q", darkMode, language)
			}
			v := &fakeUpdaterView{}
			created = append(created, v)
			return v
		},
		activate: func() { activate.Add(1) },
		runOnUI:  func(fn func()) { fn() },
	})

	u.Open()
	if len(created) != 1 || created[0].showCalls != 0 {
		t.Fatalf("expected hidden singleton before WindowRuntimeReady, created=%d shows=%d", len(created), created[0].showCalls)
	}
	u.Open()
	if len(created) != 1 || created[0].showCalls != 0 {
		t.Fatalf("duplicate Open before ready must be ignored, created=%d", len(created))
	}

	created[0].fireReady()
	if created[0].centerCalls != 1 || created[0].showCalls != 1 || created[0].focusCalls != 1 || activate.Load() != 1 {
		t.Fatalf("expected centered presentation on ready, got center=%d show=%d focus=%d activate=%d",
			created[0].centerCalls, created[0].showCalls, created[0].focusCalls, activate.Load())
	}

	u.Open()
	if len(created) != 1 || created[0].centerCalls != 1 || created[0].showCalls != 2 || created[0].focusCalls != 2 {
		t.Fatalf("second Open must focus without re-centering")
	}

	if created[0].fireClosing() {
		t.Fatal("idle updater window closing must not be cancelled")
	}
	u.Open()
	if len(created) != 2 {
		t.Fatalf("expected new updater window after previous closed, got %d", len(created))
	}

	u.AllowClose()
	if created[1].fireClosing() {
		t.Fatal("AllowClose must permit closing")
	}
}

func TestBuildTrayUpdateMenuItemBilingualAndSkippedBehavior(t *testing.T) {
	zh := i18n.For("zh-CN").Tray
	en := i18n.For("en-US").Tray
	info := &update.ReleaseInfo{CurrentVersion: "0.1.0", LatestVersion: "0.2.0", HasUpdate: true}

	if item := buildTrayUpdateMenuItem(update.State{Phase: update.PhaseIdle}, "", trayNoticeNone, zh); item != (trayUpdateMenuItem{label: "检查更新…", enabled: true, action: trayActionCheck}) {
		t.Fatalf("idle zh item = %+v", item)
	}
	if item := buildTrayUpdateMenuItem(update.State{Phase: update.PhaseNoRelease}, "", trayNoticeNoRelease, zh); item != (trayUpdateMenuItem{label: "暂无已发布版本", enabled: false, action: trayActionNone}) {
		t.Fatalf("noRelease notice zh item = %+v", item)
	}
	if item := buildTrayUpdateMenuItem(update.State{Phase: update.PhaseUpToDate}, "", trayNoticeUpToDate, en); item != (trayUpdateMenuItem{label: "Up to Date", enabled: false, action: trayActionNone}) {
		t.Fatalf("upToDate notice en item = %+v", item)
	}
	if item := buildTrayUpdateMenuItem(update.State{Phase: update.PhaseFailed}, "", trayNoticeFailed, en); item != (trayUpdateMenuItem{label: "Update Check Failed", enabled: false, action: trayActionNone}) {
		t.Fatalf("failed notice en item = %+v", item)
	}
	if item := buildTrayUpdateMenuItem(update.State{Phase: update.PhaseAvailable, Info: info}, "", trayNoticeNone, zh); item != (trayUpdateMenuItem{label: "更新至 v0.2.0…", enabled: true, action: trayActionOpen}) {
		t.Fatalf("available zh item = %+v", item)
	}
	if item := buildTrayUpdateMenuItem(update.State{Phase: update.PhaseAvailable, Info: info}, "", trayNoticeNone, en); item != (trayUpdateMenuItem{label: "Update to v0.2.0…", enabled: true, action: trayActionOpen}) {
		t.Fatalf("available en item = %+v", item)
	}
	if item := buildTrayUpdateMenuItem(update.State{Phase: update.PhaseAvailable, Info: info}, "v0.2.0", trayNoticeNone, zh); item != (trayUpdateMenuItem{label: "检查更新…", enabled: true, action: trayActionCheck}) {
		t.Fatalf("skipped available zh item = %+v", item)
	}
	if item := buildTrayUpdateMenuItem(update.State{Phase: update.PhaseReady, Info: info}, "0.2.0", trayNoticeNone, zh); item != (trayUpdateMenuItem{label: "安装更新 v0.2.0…", enabled: true, action: trayActionOpen}) {
		t.Fatalf("ready zh item must ignore skipped version: %+v", item)
	}
	if item := buildTrayUpdateMenuItem(update.State{Phase: update.PhaseDownloading, Info: info}, "", trayNoticeNone, en); item != (trayUpdateMenuItem{label: "Downloading Update…", enabled: true, action: trayActionOpen}) {
		t.Fatalf("downloading en item = %+v", item)
	}
	if item := buildTrayUpdateMenuItem(update.State{Phase: update.PhaseInstalling, Info: info}, "", trayNoticeNone, zh); item != (trayUpdateMenuItem{label: "正在安装更新…", enabled: false, action: trayActionNone}) {
		t.Fatalf("installing zh item = %+v", item)
	}
}

func TestUpdateStateBridgeDiffingNoticeExpiryAndTrayChecks(t *testing.T) {
	var (
		emitted     []update.State
		trayRefresh atomic.Int32
		bridge      *updateStateBridge
	)
	bridge = newUpdateStateBridge(
		update.State{Phase: update.PhaseIdle},
		"",
		0,
		func(s update.State) { emitted = append(emitted, s) },
		func() { trayRefresh.Add(1) },
	)
	defer bridge.Stop()

	info := &update.ReleaseInfo{CurrentVersion: "0.1.0", LatestVersion: "0.2.0", HasUpdate: true}
	bridge.HandleState(update.State{Revision: 2, Phase: update.PhaseDownloading, Info: info, Progress: &update.Progress{Stage: update.StageDownloading, Percent: 10}})
	bridge.HandleState(update.State{Revision: 3, Phase: update.PhaseDownloading, Info: info, Progress: &update.Progress{Stage: update.StageDownloading, Percent: 50}})
	bridge.HandleState(update.State{Revision: 1, Phase: update.PhaseIdle})
	if len(emitted) != 2 || trayRefresh.Load() != 1 {
		t.Fatalf("expected 2 emitted states and 1 tray refresh during download ticks, got emit=%d refresh=%d", len(emitted), trayRefresh.Load())
	}

	bridge.HandleState(update.State{Revision: 4, Phase: update.PhaseAvailable, Info: info})
	before := trayRefresh.Load()
	bridge.SyncSkipped("0.2.0", 1)
	if trayRefresh.Load() != before+1 {
		t.Fatalf("SyncSkipped should trigger tray refresh")
	}
	bridge.SyncSkipped("", 1)
	if trayRefresh.Load() != before+1 {
		t.Fatalf("stale settings revision must not trigger tray refresh")
	}

	bridge.HandleState(update.State{Revision: 5, Phase: update.PhaseNoRelease})
	bridge.ShowTrayNotice(trayNoticeNoRelease, 25*time.Millisecond)
	if bridge.Notice() != trayNoticeNoRelease {
		t.Fatalf("expected trayNoticeNoRelease, got %v", bridge.Notice())
	}
	deadline := time.Now().Add(time.Second)
	for bridge.Notice() != trayNoticeNone && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	if bridge.Notice() != trayNoticeNone {
		t.Fatal("expected tray notice to expire back to trayNoticeNone")
	}

	var opened atomic.Int32
	var notices []trayCheckNotice
	runTrayUpdateCheck(context.Background(),
		func(context.Context) (update.ReleaseInfo, error) { return *info, nil },
		func() { opened.Add(1) },
		func(n trayCheckNotice) { notices = append(notices, n) },
	)
	runTrayUpdateCheck(context.Background(),
		func(context.Context) (update.ReleaseInfo, error) {
			return update.ReleaseInfo{NoPublishedRelease: true}, nil
		},
		func() { opened.Add(1) },
		func(n trayCheckNotice) { notices = append(notices, n) },
	)
	runTrayUpdateCheck(context.Background(),
		func(context.Context) (update.ReleaseInfo, error) {
			return update.ReleaseInfo{LatestVersion: "0.1.0"}, nil
		},
		func() { opened.Add(1) },
		func(n trayCheckNotice) { notices = append(notices, n) },
	)
	runTrayUpdateCheck(context.Background(),
		func(context.Context) (update.ReleaseInfo, error) { return update.ReleaseInfo{}, errors.New("offline") },
		func() { opened.Add(1) },
		func(n trayCheckNotice) { notices = append(notices, n) },
	)
	runTrayUpdateCheck(context.Background(),
		func(context.Context) (update.ReleaseInfo, error) { return update.ReleaseInfo{}, context.Canceled },
		func() { opened.Add(1) },
		func(n trayCheckNotice) { notices = append(notices, n) },
	)
	if opened.Load() != 1 {
		t.Fatalf("opened = %d, want 1", opened.Load())
	}
	if len(notices) != 3 || notices[0] != trayNoticeNoRelease || notices[1] != trayNoticeUpToDate || notices[2] != trayNoticeFailed {
		t.Fatalf("unexpected tray check notices: %+v", notices)
	}

	var autoChecked atomic.Int32
	runAutoUpdateCheck(context.Background(), 0,
		func() (settings.Settings, error) { return settings.Settings{AutoCheckUpdate: false}, nil },
		func() bool { return false },
		func(context.Context) (update.ReleaseInfo, error) {
			autoChecked.Add(1)
			return update.ReleaseInfo{}, nil
		},
	)
	runAutoUpdateCheck(context.Background(), 0,
		func() (settings.Settings, error) { return settings.Settings{AutoCheckUpdate: true}, nil },
		func() bool { return true },
		func(context.Context) (update.ReleaseInfo, error) {
			autoChecked.Add(1)
			return update.ReleaseInfo{}, nil
		},
	)
	runAutoUpdateCheck(context.Background(), 0,
		func() (settings.Settings, error) { return settings.Settings{AutoCheckUpdate: true}, nil },
		func() bool { return false },
		func(context.Context) (update.ReleaseInfo, error) {
			autoChecked.Add(1)
			return update.ReleaseInfo{}, nil
		},
	)
	if autoChecked.Load() != 1 {
		t.Fatalf("autoChecked = %d, want 1", autoChecked.Load())
	}
}
