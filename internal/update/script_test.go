package update

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestElevatedUpdateScriptsPortableGeneration(t *testing.T) {
	posixScript := buildPOSIXFileUpdateVerified(
		"/tmp/stage",
		"/usr/bin",
		[]string{"librikit"},
		"/usr/bin/install",
		nil,
	)
	for _, want := range []string{
		"'/usr/bin/install' -m 0755 '/tmp/stage/librikit' '/usr/bin/librikit.new'",
		"mv -f '/usr/bin/librikit.new' '/usr/bin/librikit'",
	} {
		if !strings.Contains(posixScript, want) {
			t.Fatalf("expected POSIX update script to contain %q, got:\n%s", want, posixScript)
		}
	}
	if strings.Contains(posixScript, `\`) {
		t.Fatalf("expected POSIX update script not to contain Windows backslashes:\n%s", posixScript)
	}

	macCmd := buildMacElevatedUpdateVerified(
		"/Volumes/LibriKit/LibriKit's.app",
		"/Applications/LibriKit.app",
		"/Applications/LibriKit.app.bak",
		nil,
	)
	for _, want := range []string{
		"set -eu",
		`/usr/bin/ditto '/Volumes/LibriKit/LibriKit'\''s.app' '/Applications/LibriKit.app.new'`,
		`/bin/mv '/Applications/LibriKit.app.new' '/Applications/LibriKit.app'`,
	} {
		if !strings.Contains(macCmd, want) {
			t.Fatalf("expected macOS elevated command to contain %q, got:\n%s", want, macCmd)
		}
	}

	sums := map[string]string{"librikit": strings.Repeat("a", 64)}
	posixVerified := buildPOSIXFileUpdateVerified(
		"/tmp/stage",
		"/usr/bin",
		[]string{"librikit"},
		"/usr/bin/install",
		sums,
	)
	copyIdx := strings.Index(posixVerified, "'/usr/bin/install' -m 0755 '/tmp/stage/librikit' '/usr/bin/librikit.new'")
	verifyIdx := strings.Index(posixVerified, "sha256sum '/usr/bin/librikit.new'")
	commitIdx := strings.Index(posixVerified, "mv -f '/usr/bin/librikit.new' '/usr/bin/librikit'")
	if copyIdx < 0 || verifyIdx <= copyIdx || commitIdx <= verifyIdx {
		t.Fatalf("POSIX verified script must copy->verify(.new)->commit:\n%s", posixVerified)
	}

	macVerified := buildMacElevatedUpdateVerified(
		"/Volumes/LibriKit/LibriKit.app",
		"/Applications/LibriKit.app",
		"/Applications/LibriKit.app.bak",
		map[string]string{"Contents/MacOS/librikit": strings.Repeat("c", 64)},
	)
	macCopyIdx := strings.Index(macVerified, "/usr/bin/ditto '/Volumes/LibriKit/LibriKit.app' '/Applications/LibriKit.app.new'")
	macChownIdx := strings.Index(macVerified, "/usr/sbin/chown -R 0:0 '/Applications/LibriKit.app.new'")
	macVerifyIdx := strings.Index(macVerified, "/usr/bin/shasum -a 256 '/Applications/LibriKit.app.new/Contents/MacOS/librikit'")
	macMoveIdx := strings.Index(macVerified, "/bin/mv '/Applications/LibriKit.app.new' '/Applications/LibriKit.app'")
	macTouchIdx := strings.Index(macVerified, "/usr/bin/touch '/Applications/LibriKit.app'")
	if macCopyIdx < 0 || macChownIdx <= macCopyIdx || macVerifyIdx <= macChownIdx || macMoveIdx <= macVerifyIdx || macTouchIdx <= macMoveIdx {
		t.Fatalf("macOS verified script order mismatch:\n%s", macVerified)
	}

	if _, err := os.Stat("/bin/sh"); err == nil {
		for name, script := range map[string]string{
			"posix":         posixScript,
			"posixVerified": posixVerified,
			"macCmd":        macCmd,
			"macVerified":   macVerified,
		} {
			if out, err := exec.Command("/bin/sh", "-n", "-c", script).CombinedOutput(); err != nil {
				t.Fatalf("%s shell syntax error: %s (%v)", name, string(out), err)
			}
		}
	}

	winScript := buildWindowsFileUpdateVerified(
		"C:\\Temp\\stage%1!\r\n\"",
		`C:\Program Files\LibriKit`,
		[]string{"librikit.exe"},
		`C:\Temp\stage%1!\done.ok`,
		`C:\Temp\stage%1!\done.err`,
		map[string]string{"librikit.exe": strings.Repeat("e", 64)},
	)
	for _, want := range []string{
		`copy /y "C:\Temp\stage%%1!\librikit.exe" "C:\Program Files\LibriKit\librikit.exe.new" >nul || goto rollback`,
		`"%SystemRoot%\System32\certutil.exe" -hashfile "C:\Program Files\LibriKit\librikit.exe.new" SHA256 | "%SystemRoot%\System32\findstr.exe" /i /l /x "` + strings.Repeat("e", 64) + `" >nul || goto rollback`,
		`move /y "C:\Program Files\LibriKit\librikit.exe.new" "C:\Program Files\LibriKit\librikit.exe" >nul || goto rollback`,
	} {
		if !strings.Contains(winScript, want) {
			t.Fatalf("expected Windows update script to contain %q, got:\n%s", want, winScript)
		}
	}
}

func TestBuildMacRelaunchShellCmdWaitsForExitAndLaunchServices(t *testing.T) {
	relaunchScript := buildMacRelaunchShellCmd()
	if !strings.HasSuffix(relaunchScript, "\nexec \"$open_bin\" \"$bundle_path\"") {
		t.Fatalf("expected macOS relaunch script to end with exec open:\n%s", relaunchScript)
	}
	if _, err := os.Stat("/bin/sh"); err == nil {
		if out, err := exec.Command("/bin/sh", "-n", "-c", relaunchScript).CombinedOutput(); err != nil {
			t.Fatalf("macOS relaunch script syntax error: %s (%v)", out, err)
		}
	}
	if runtime.GOOS == "windows" {
		t.Skip("POSIX shell test")
	}
	for _, badArgs := range [][]string{
		{"0", "/Applications/LibriKit.app"},
		{"1", "/Applications/LibriKit.app"},
		{"abc", "/Applications/LibriKit.app"},
		{"99999", ""},
	} {
		cmd := exec.Command("/bin/sh", append([]string{"-c", relaunchScript, "librikit-relaunch"}, badArgs...)...)
		if err := cmd.Run(); err == nil {
			t.Fatalf("expected invalid relaunch args %v to fail", badArgs)
		}
	}

	tmp := t.TempDir()
	openArgsFile := filepath.Join(tmp, "open_args.txt")
	lsCountFile := filepath.Join(tmp, "ls_count.txt")
	fakeOpen := filepath.Join(tmp, "fake-open.sh")
	if err := os.WriteFile(fakeOpen, []byte("#!/bin/sh\nset -eu\nfor arg in \"$@\"; do printf '%s\\n' \"$arg\"; done > "+shellQuote(openArgsFile)+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	fakeLSAppInfo := filepath.Join(tmp, "fake-lsappinfo.sh")
	countFileQ := shellQuote(lsCountFile)
	fakeLSContent := strings.Join([]string{
		"#!/bin/sh",
		"set -eu",
		"n=0",
		"if [ -f " + countFileQ + " ]; then n=$(cat " + countFileQ + "); fi",
		"n=$((n + 1))",
		"printf '%s' \"$n\" > " + countFileQ,
		"if [ \"$n\" -le 2 ]; then printf 'ASN:0x0-0x12345-\"LibriKit\":\\n'; fi",
		"",
	}, "\n")
	if err := os.WriteFile(fakeLSAppInfo, []byte(fakeLSContent), 0o755); err != nil {
		t.Fatal(err)
	}

	oldProc := exec.Command("/bin/sh", "-c", "sleep 30")
	if err := oldProc.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = oldProc.Process.Kill()
		_ = oldProc.Wait()
	}()

	targetBundle := "/Applications/LibriKit's App.app"
	relauncher := exec.Command("/bin/sh", "-c", relaunchScript, "librikit-relaunch", strconv.Itoa(oldProc.Process.Pid), targetBundle, fakeOpen, fakeLSAppInfo, "0.01")
	if err := relauncher.Start(); err != nil {
		t.Fatal(err)
	}

	time.Sleep(120 * time.Millisecond)
	if _, err := os.Stat(openArgsFile); !os.IsNotExist(err) {
		t.Fatalf("expected open not to be called while old process alive")
	}
	_ = oldProc.Process.Kill()
	_ = oldProc.Wait()

	done := make(chan error, 1)
	go func() { done <- relauncher.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("relauncher failed: %v", err)
		}
	case <-time.After(5 * time.Second):
		_ = relauncher.Process.Kill()
		t.Fatal("timed out waiting for relauncher")
	}

	lsCallsRaw, err := os.ReadFile(lsCountFile)
	if err != nil {
		t.Fatal(err)
	}
	lsCalls, err := strconv.Atoi(strings.TrimSpace(string(lsCallsRaw)))
	if err != nil || lsCalls < 3 {
		t.Fatalf("expected lsappinfo >=3 calls, got %q", lsCallsRaw)
	}
	openArgsRaw, err := os.ReadFile(openArgsFile)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimRight(string(openArgsRaw), "\n"); got != targetBundle {
		t.Fatalf("got open args %q, want %q", got, targetBundle)
	}
}
