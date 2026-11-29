//go:build darwin

package update

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestDarwinBundleDiscoveryAndReplace(t *testing.T) {
	tmpDir := t.TempDir()

	mountDir := filepath.Join(tmpDir, "mount")
	srcApp := filepath.Join(mountDir, "LibriKit.app")
	srcMacOS := filepath.Join(srcApp, "Contents", "MacOS")
	if err := os.MkdirAll(srcMacOS, 0o755); err != nil {
		t.Fatalf("mkdir srcMacOS: %v", err)
	}
	if err := os.WriteFile(filepath.Join(srcMacOS, "librikit"), []byte("new-mac-gui"), 0o755); err != nil {
		t.Fatalf("write src gui: %v", err)
	}

	found, err := findAppBundleInMount(mountDir)
	if err != nil || found != srcApp {
		t.Fatalf("findAppBundleInMount: got %q, want %q (err=%v)", found, srcApp, err)
	}

	appsDir := filepath.Join(tmpDir, "Applications")
	dstApp := filepath.Join(appsDir, "LibriKit.app")
	dstMacOS := filepath.Join(dstApp, "Contents", "MacOS")
	if err := os.MkdirAll(dstMacOS, 0o755); err != nil {
		t.Fatalf("mkdir dstMacOS: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dstMacOS, "librikit"), []byte("old-mac-gui"), 0o755); err != nil {
		t.Fatalf("write old gui: %v", err)
	}
	past := time.Now().Add(-10 * time.Minute)
	if err := os.Chtimes(dstApp, past, past); err != nil {
		t.Fatalf("chtimes old dstApp: %v", err)
	}
	oldInfo, err := os.Stat(dstApp)
	if err != nil {
		t.Fatalf("stat old dstApp: %v", err)
	}
	oldIno := oldInfo.Sys().(*syscall.Stat_t).Ino

	if err := replaceMacAppBundle(t.Context(), filepath.Join(mountDir, "missing.app"), dstApp); err == nil {
		t.Fatal("expected error when source bundle does not exist")
	}
	preservedInfo, err := os.Stat(dstApp)
	if err != nil {
		t.Fatalf("expected original dstApp to remain intact: %v", err)
	}
	if gotIno := preservedInfo.Sys().(*syscall.Stat_t).Ino; gotIno != oldIno {
		t.Fatalf("expected failed staging not to touch dstApp inode: got %d, want %d", gotIno, oldIno)
	}

	if err := replaceMacAppBundle(t.Context(), srcApp, dstApp); err != nil {
		t.Fatalf("replaceMacAppBundle failed: %v", err)
	}

	updatedGUI, err := os.ReadFile(filepath.Join(dstMacOS, "librikit"))
	if err != nil || string(updatedGUI) != "new-mac-gui" {
		t.Fatalf("unexpected updated gui: %q (err=%v)", updatedGUI, err)
	}
	newInfo, err := os.Stat(dstApp)
	if err != nil {
		t.Fatalf("stat updated dstApp: %v", err)
	}
	if !newInfo.ModTime().After(past) {
		t.Fatalf("expected bundle mtime refreshed: got %v, past %v", newInfo.ModTime(), past)
	}
	entries, err := os.ReadDir(appsDir)
	if err != nil {
		t.Fatalf("readdir appsDir: %v", err)
	}
	if len(entries) != 1 || entries[0].Name() != "LibriKit.app" {
		t.Fatalf("expected only LibriKit.app in Applications dir, got %v", entries)
	}

	if got := shellQuote("/Applications/it's.app"); got != "'/Applications/it'\\''s.app'" {
		t.Fatalf("unexpected shellQuote: %q", got)
	}

	dstApp2 := filepath.Join(tmpDir, "Applications2", "LibriKit.app")
	dstMacOS2 := filepath.Join(dstApp2, "Contents", "MacOS")
	if err := os.MkdirAll(dstMacOS2, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dstMacOS2, "librikit"), []byte("old-gui-2"), 0o755); err != nil {
		t.Fatal(err)
	}
	shellCmd := buildMacElevatedUpdateVerified(srcApp, dstApp2, dstApp2+".bak", nil)
	if out, err := exec.Command("/bin/sh", "-n", "-c", shellCmd).CombinedOutput(); err != nil {
		t.Fatalf("elevated shell syntax error: %s (%v)", string(out), err)
	}
	if out, err := exec.Command("/bin/sh", "-c", shellCmd).CombinedOutput(); err != nil {
		t.Fatalf("elevated shell execution error: %s (%v)", string(out), err)
	}
	if updated2, err := os.ReadFile(filepath.Join(dstMacOS2, "librikit")); err != nil || string(updated2) != "new-mac-gui" {
		t.Fatalf("unexpected updated2: %q (err=%v)", updated2, err)
	}

	dstApp4 := filepath.Join(tmpDir, "Applications4", "LibriKit.app")
	dstMacOS4 := filepath.Join(dstApp4, "Contents", "MacOS")
	if err := os.MkdirAll(dstMacOS4, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dstMacOS4, "librikit"), []byte("intact-gui-4"), 0o755); err != nil {
		t.Fatal(err)
	}
	badVerifiedCmd := buildMacElevatedUpdateVerified(
		srcApp,
		dstApp4,
		dstApp4+".bak",
		map[string]string{"Contents/MacOS/librikit": strings.Repeat("0", 64)},
	)
	if out, err := exec.Command("/bin/sh", "-c", badVerifiedCmd).CombinedOutput(); err == nil {
		t.Fatalf("expected tampered checksum to abort macOS update, output=%s", string(out))
	}
	if got, err := os.ReadFile(filepath.Join(dstMacOS4, "librikit")); err != nil || string(got) != "intact-gui-4" {
		t.Fatalf("expected original app untouched on hash mismatch, got %q (err=%v)", got, err)
	}
}

func TestSwapMacAppBundlesFallbackAndRollback(t *testing.T) {
	tmpDir := t.TempDir()
	dstApp := filepath.Join(tmpDir, "LibriKit.app")
	bakApp := dstApp + ".bak"
	stageApp := filepath.Join(tmpDir, "staged.app")

	if err := os.MkdirAll(dstApp, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dstApp, "marker"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := swapMacAppBundlesFallback(filepath.Join(tmpDir, "missing.app"), dstApp, bakApp); err == nil {
		t.Fatal("expected fallback swap to fail when staged bundle is missing")
	}
	if gotOld, err := os.ReadFile(filepath.Join(dstApp, "marker")); err != nil || string(gotOld) != "old" {
		t.Fatalf("expected rollback to restore old bundle, got %q (err=%v)", gotOld, err)
	}

	if err := os.MkdirAll(stageApp, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(stageApp, "marker"), []byte("new"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := swapMacAppBundlesFallback(stageApp, dstApp, bakApp); err != nil {
		t.Fatalf("swapMacAppBundlesFallback failed: %v", err)
	}
	if gotNew, err := os.ReadFile(filepath.Join(dstApp, "marker")); err != nil || string(gotNew) != "new" {
		t.Fatalf("expected new bundle content, got %q (err=%v)", gotNew, err)
	}
}

func TestStartMacRelaunchValidation(t *testing.T) {
	if err := startMacRelaunch(0, "/Applications/LibriKit.app"); err == nil {
		t.Fatal("expected error for invalid PID 0")
	}
	if err := startMacRelaunch(1, "/Applications/LibriKit.app"); err == nil {
		t.Fatal("expected error for launchd PID 1")
	}
	if err := startMacRelaunch(os.Getpid(), "   "); err == nil {
		t.Fatal("expected error for empty bundle path")
	}
}

func TestNeedsMacElevationScope(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("needsMacElevation always returns false for root")
	}
	tmpDir := t.TempDir()
	dstApp := filepath.Join(tmpDir, "LibriKit.app")
	bakApp := dstApp + ".bak"
	if err := os.MkdirAll(dstApp, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(bakApp, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = os.Chmod(bakApp, 0o755)
		_ = os.Chmod(dstApp, 0o755)
	})

	if needsMacElevation(dstApp, bakApp) {
		t.Fatal("expected needsMacElevation=false when dstApp exists and is writable")
	}
	if err := os.Chmod(dstApp, 0o555); err != nil {
		t.Fatal(err)
	}
	if !needsMacElevation(dstApp, bakApp) {
		t.Fatal("expected needsMacElevation=true when dstApp is read-only")
	}
}
