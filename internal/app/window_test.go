package app

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"image/png"
	"io/fs"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/icons"

	"librikit/internal/i18n"
)

func dirFSForTest(t *testing.T) fs.FS {
	t.Helper()
	return os.DirFS("../..")
}

func TestLoadIconsAndPlatformSelection(t *testing.T) {
	version, err := loadVersion(dirFSForTest(t))
	if err != nil || version == "" {
		t.Fatalf("loadVersion failed: version=%q, err=%v", version, err)
	}

	loaded, err := loadIcons(os.DirFS("../.."))
	if err != nil {
		t.Fatalf("loadIcons failed: %v", err)
	}
	if len(loaded.trayTemplateIcon) == 0 {
		t.Fatal("trayTemplateIcon must not be empty")
	}
	if bytes.Equal(loaded.trayTemplateIcon, icons.SystrayMacTemplate) {
		t.Fatal("trayTemplateIcon must not use the default Wails 'W' template icon")
	}
	img, err := png.Decode(bytes.NewReader(loaded.trayTemplateIcon))
	if err != nil {
		t.Fatalf("trayTemplateIcon must be a valid PNG: %v", err)
	}
	bounds := img.Bounds()
	// 44px = macOS 菜单栏 22pt 的 @2x 像素，Wails 按状态栏厚度设置模板图像尺寸。
	if bounds.Dx() != 44 || bounds.Dy() != 44 {
		t.Fatalf("trayTemplateIcon size = %dx%d, want 44x44", bounds.Dx(), bounds.Dy())
	}
	visiblePixels := 0
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			r, g, b, a := img.At(x, y).RGBA()
			if a > 0x0800 {
				visiblePixels++
			}
			if a > 0x4000 && (r|g|b)>>8 > 2 {
				t.Fatalf("trayTemplateIcon pixel (%d,%d) must be black for template mode", x, y)
			}
		}
	}
	if visiblePixels < 300 {
		t.Fatalf("trayTemplateIcon visiblePixels = %d, want >= 300", visiblePixels)
	}

	appImg, err := png.Decode(bytes.NewReader(loaded.appIcon))
	if err != nil {
		t.Fatalf("appIcon must be a valid PNG: %v", err)
	}
	if appImg.Bounds().Dx() != 256 || appImg.Bounds().Dy() != 256 {
		t.Fatalf("appIcon size = %dx%d, want 256x256", appImg.Bounds().Dx(), appImg.Bounds().Dy())
	}
	minX, minY, maxX, maxY := 256, 256, 0, 0
	for y := range 256 {
		for x := range 256 {
			if _, _, _, a := appImg.At(x, y).RGBA(); a > 0x8000 {
				if x < minX {
					minX = x
				}
				if y < minY {
					minY = y
				}
				if x > maxX {
					maxX = x
				}
				if y > maxY {
					maxY = y
				}
			}
		}
	}
	bodyWidth := maxX - minX + 1
	bodyHeight := maxY - minY + 1
	if bodyWidth < 200 || bodyWidth > 212 || bodyHeight < 200 || bodyHeight > 212 {
		t.Fatalf("appIcon solid body = %dx%d (bbox %d,%d..%d,%d), want ~206x206 (Apple HIG 824/1024 safe zone)",
			bodyWidth, bodyHeight, minX, minY, maxX, maxY)
	}

	if icon := loaded.trayIconForPlatform("darwin"); !icon.template || !bytes.Equal(icon.icon, loaded.trayTemplateIcon) {
		t.Fatal("darwin must use template tray icon")
	}
	if icon := loaded.trayIconForPlatform("windows"); icon.template || !bytes.Equal(icon.icon, loaded.trayWindowsIcon) {
		t.Fatal("windows must use multi-frame tray ICO in non-template mode")
	}
	sizes := icoFrameSizes(t, loaded.trayWindowsIcon)
	for _, want := range []int{16, 20, 24, 32} {
		if !sizes[want] {
			t.Fatalf("windows tray ICO must contain a %dpx frame, got %v", want, sizes)
		}
	}

	trayColorImg, err := png.Decode(bytes.NewReader(loaded.trayColorIcon))
	if err != nil {
		t.Fatalf("trayColorIcon must be a valid PNG: %v", err)
	}
	if trayColorImg.Bounds().Dx() != 64 || trayColorImg.Bounds().Dy() != 64 {
		t.Fatalf("trayColorIcon size = %dx%d, want 64x64", trayColorImg.Bounds().Dx(), trayColorImg.Bounds().Dy())
	}
	if icon := loaded.trayIconForPlatform("linux"); icon.template || !bytes.Equal(icon.icon, loaded.trayColorIcon) {
		t.Fatal("linux must use 64x64 full-color trayColorIcon in non-template mode")
	}
}

func icoFrameSizes(t *testing.T, data []byte) map[int]bool {
	t.Helper()
	if len(data) < 6 || binary.LittleEndian.Uint16(data[0:2]) != 0 || binary.LittleEndian.Uint16(data[2:4]) != 1 {
		t.Fatal("tray icon must be a valid ICO file")
	}
	count := int(binary.LittleEndian.Uint16(data[4:6]))
	if count == 0 || len(data) < 6+16*count {
		t.Fatal("tray ICO directory is truncated")
	}
	sizes := map[int]bool{}
	for i := range count {
		size := int(data[6+16*i])
		if size == 0 {
			size = 256
		}
		sizes[size] = true
	}
	return sizes
}

func TestMainWindowOptionsAndPlatformTitleBarStrategies(t *testing.T) {
	options := MainWindowOptions(false)
	if options.Title != ApplicationName {
		t.Fatalf("window title = %q, want %q", options.Title, ApplicationName)
	}
	if options.Width != DefaultWindowWidth || options.Height != DefaultWindowHeight {
		t.Fatalf("default window size = %dx%d, want %dx%d", options.Width, options.Height, DefaultWindowWidth, DefaultWindowHeight)
	}
	if options.MinWidth != MinWindowWidth || options.MinHeight != MinWindowHeight {
		t.Fatalf("minimum window size = %dx%d, want %dx%d", options.MinWidth, options.MinHeight, MinWindowWidth, MinWindowHeight)
	}

	macOptions := MainWindowOptionsForPlatform("darwin", true)
	if macOptions.Mac.TitleBar != application.MacTitleBarHiddenInset {
		t.Fatalf("macOS title bar = %v, want MacTitleBarHiddenInset", macOptions.Mac.TitleBar)
	}
	if macOptions.Mac.InvisibleTitleBarHeight != MacTitleBarHeightPoints {
		t.Fatalf("macOS invisible title bar height = %d, want %d", macOptions.Mac.InvisibleTitleBarHeight, MacTitleBarHeightPoints)
	}
	if macOptions.Frameless {
		t.Fatal("macOS must keep the native traffic-light frame")
	}

	windowsOptions := MainWindowOptionsForPlatform("windows", false)
	if !windowsOptions.Frameless {
		t.Fatal("Windows desktop window must be frameless")
	}
	if !windowsOptions.Windows.NonClientRegionSupport {
		t.Fatal("Windows non-client region support must be enabled")
	}
	if !windowsOptions.Windows.WebView2CompositionHosting {
		t.Fatal("Windows WebView2 composition hosting must be enabled")
	}

	linuxOptions := MainWindowOptionsForPlatform("linux", false)
	if linuxOptions.Frameless {
		t.Fatal("Linux desktop window must keep native decorations")
	}
}

func TestTrayControllerDefersAndCoalescesRefresh(t *testing.T) {
	var called atomic.Int32
	done := make(chan struct{}, 4)

	tray := &trayController{
		rebuild: func() {
			called.Add(1)
			done <- struct{}{}
		},
	}

	tray.refresh()
	tray.refresh()
	if got := called.Load(); got != 0 {
		t.Fatalf("rebuild called %d times before markReady, want 0", got)
	}

	tray.markReady()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for deferred rebuild after markReady")
	}
	if got := called.Load(); got != 1 {
		t.Fatalf("rebuild called %d times after markReady, want 1", got)
	}
}

func TestResolveTrayLabelsLocalization(t *testing.T) {
	zh := i18n.For("zh-CN").Tray
	if zh.OpenWindow != "工作台" || zh.Quit != "退出" || zh.Tooltip != "LibriKit" {
		t.Fatalf("unexpected zh-CN tray labels: %+v", zh)
	}
	en := i18n.For("en-US").Tray
	if en.OpenWindow != "Workbench" || en.Quit != "Quit" || en.Tooltip != "LibriKit" {
		t.Fatalf("unexpected en-US tray labels: %+v", en)
	}
	t.Setenv("LC_ALL", "en_US.UTF-8")
	if got := i18n.For("system").Tray.OpenWindow; got != "Workbench" {
		t.Fatalf("system English label: %q", got)
	}
	t.Setenv("LC_ALL", "zh_CN.UTF-8")
	if got := i18n.For("system").Tray.OpenWindow; got != "工作台" {
		t.Fatalf("system Chinese label: %q", got)
	}
}

func TestPlatformBuildMetadataAndLinuxIdentity(t *testing.T) {
	configBytes, err := os.ReadFile("../../build/config.yml")
	if err != nil {
		t.Fatalf("read build/config.yml: %v", err)
	}
	configText := string(configBytes)
	for _, want := range []string{
		fmt.Sprintf("productName: %q", ApplicationName),
		fmt.Sprintf("productIdentifier: %q", ApplicationID),
		fmt.Sprintf("description: %q", ApplicationName),
		fmt.Sprintf("comments: %q", ApplicationName),
	} {
		if !strings.Contains(configText, want) {
			t.Fatalf("build/config.yml must contain %s", want)
		}
	}

	linuxTaskfileBytes, err := os.ReadFile("../../build/linux/Taskfile.yml")
	if err != nil {
		t.Fatalf("read build/linux/Taskfile.yml: %v", err)
	}
	linuxTaskfileText := string(linuxTaskfileBytes)
	for _, want := range []string{
		fmt.Sprintf("DISPLAY_NAME: '%s'", ApplicationName),
		"COMMENT: 'Desktop workbench for books and long-form text'",
		fmt.Sprintf("STARTUP_WM_CLASS: '%s'", ApplicationID),
		`printf 'StartupWMClass=%s\n' "{{.STARTUP_WM_CLASS}}" >> "{{.OUTPUTFILE}}"`,
	} {
		if !strings.Contains(linuxTaskfileText, want) {
			t.Fatalf("build/linux/Taskfile.yml must contain %s", want)
		}
	}

	linuxDesktopBytes, err := os.ReadFile("../../build/linux/desktop")
	if err != nil {
		t.Fatalf("read build/linux/desktop: %v", err)
	}
	linuxDesktopText := string(linuxDesktopBytes)
	for _, want := range []string{
		"Name=" + ApplicationName,
		"Comment=Desktop workbench for books and long-form text",
		"StartupWMClass=" + ApplicationID,
	} {
		if !strings.Contains(linuxDesktopText, want) {
			t.Fatalf("build/linux/desktop must define %s", want)
		}
	}

	linuxOpts := linuxAppOptions()
	if linuxOpts.ApplicationID != ApplicationID || linuxOpts.ProgramName != "" {
		t.Fatalf("unexpected LinuxOptions: %+v (want ApplicationID=%q, empty ProgramName)", linuxOpts, ApplicationID)
	}
}
