package app

import (
	"slices"
	"testing"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"

	"librikit/internal/i18n"
	"librikit/internal/update"
)

type fakeMainWindow struct {
	visible    bool
	minimised  bool
	fullscreen bool
	nativePtr  unsafe.Pointer
	calls      []string
}

func (f *fakeMainWindow) UnMinimise() {
	f.calls = append(f.calls, "UnMinimise")
	f.minimised = false
}

func (f *fakeMainWindow) Show() application.Window {
	f.calls = append(f.calls, "Show")
	f.visible = true
	return nil
}

func (f *fakeMainWindow) Focus() {
	f.calls = append(f.calls, "Focus")
}

func (f *fakeMainWindow) Hide() application.Window {
	f.calls = append(f.calls, "Hide")
	f.visible = false
	return nil
}

func (f *fakeMainWindow) IsFullscreen() bool { return f.fullscreen }
func (f *fakeMainWindow) UnFullscreen() {
	f.calls = append(f.calls, "UnFullscreen")
	f.fullscreen = false
}
func (f *fakeMainWindow) IsVisible() bool              { return f.visible }
func (f *fakeMainWindow) IsMinimised() bool            { return f.minimised }
func (f *fakeMainWindow) NativeWindow() unsafe.Pointer { return f.nativePtr }

func newTestWindowController(win *fakeMainWindow, platform string) *windowController {
	ctrl := newWindowController(win, []byte{1, 2, 3})
	ctrl.platform = platform
	ctrl.setDock = func(_ unsafe.Pointer, visible bool, _ []byte) {
		if visible {
			win.calls = append(win.calls, "DockShow")
			return
		}
		win.calls = append(win.calls, "DockHide")
	}
	ctrl.queryPlatformPresented = func(unsafe.Pointer) (bool, bool) {
		return false, false
	}
	return ctrl
}

func TestWindowControllerShowHideAndFullscreenAcrossPlatforms(t *testing.T) {
	win := &fakeMainWindow{visible: true, minimised: true}
	ctrl := newTestWindowController(win, "windows")

	ctrl.Show()
	if !slices.Equal(win.calls, []string{"DockShow", "UnMinimise", "Show", "Focus"}) {
		t.Fatalf("minimised Show call order = %v", win.calls)
	}

	win.calls = nil
	ctrl.Hide()
	if !slices.Equal(win.calls, []string{"Hide", "DockHide"}) || ctrl.IsPresented() {
		t.Fatalf("Hide calls = %v, presented=%v", win.calls, ctrl.IsPresented())
	}

	t.Run("darwin waits for unfullscreen before hiding", func(t *testing.T) {
		macWin := &fakeMainWindow{visible: true, fullscreen: true}
		macCtrl := newTestWindowController(macWin, "darwin")

		macCtrl.Hide()
		if !slices.Equal(macWin.calls, []string{"UnFullscreen"}) || !macWin.visible {
			t.Fatalf("darwin fullscreen Hide must defer hide, calls=%v visible=%v", macWin.calls, macWin.visible)
		}
		macCtrl.handleUnFullscreen()
		if !slices.Equal(macWin.calls, []string{"UnFullscreen", "Hide", "DockHide"}) || macWin.visible {
			t.Fatalf("darwin handleUnFullscreen failed, calls=%v visible=%v", macWin.calls, macWin.visible)
		}
	})

	t.Run("windows and linux hide synchronously from fullscreen", func(t *testing.T) {
		for _, goos := range []string{"windows", "linux"} {
			w := &fakeMainWindow{visible: true, fullscreen: true}
			c := newTestWindowController(w, goos)
			c.Hide()
			if !slices.Equal(w.calls, []string{"UnFullscreen", "Hide", "DockHide"}) || w.visible {
				t.Fatalf("%s fullscreen Hide calls=%v visible=%v", goos, w.calls, w.visible)
			}
		}
	})
}

func TestTrayMenuStructureAndBilingualUpdateRefresh(t *testing.T) {
	menu := application.NewMenu()
	defer menu.Destroy()

	zhLabels := i18n.For("zh-CN").Tray
	zhIdle := buildTrayUpdateMenuItem(update.State{Phase: update.PhaseIdle}, "", trayNoticeNone, zhLabels)
	populateTrayMenu(menu, zhLabels, zhIdle, trayActions{})
	if menu.ItemAt(0).Label() != "工作台" || !menu.ItemAt(1).IsSeparator() || menu.ItemAt(2).Label() != "检查更新…" || !menu.ItemAt(2).Enabled() || menu.ItemAt(3).Label() != "退出" || menu.ItemAt(4) != nil {
		t.Fatal("zh-CN tray menu must contain Workbench / Separator / Check for Updates / Quit")
	}

	enLabels := i18n.For("en-US").Tray
	availInfo := &update.ReleaseInfo{CurrentVersion: "0.1.0", LatestVersion: "0.2.0", HasUpdate: true}
	enAvail := buildTrayUpdateMenuItem(update.State{Phase: update.PhaseAvailable, Info: availInfo}, "", trayNoticeNone, enLabels)
	populateTrayMenu(menu, enLabels, enAvail, trayActions{})
	if menu.ItemAt(0).Label() != "Workbench" || !menu.ItemAt(1).IsSeparator() || menu.ItemAt(2).Label() != "Update to v0.2.0…" || !menu.ItemAt(2).Enabled() || menu.ItemAt(3).Label() != "Quit" || menu.ItemAt(4) != nil {
		t.Fatal("en-US tray menu must contain Workbench / Separator / Update to v0.2.0… / Quit")
	}
}
