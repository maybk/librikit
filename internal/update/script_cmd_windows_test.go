//go:build windows

package update

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestWindowsInstallerReplacesOrRestoresOriginal(t *testing.T) {
	for _, complete := range []bool{true, false} {
		t.Run(map[bool]string{true: "complete", false: "missing-binary"}[complete], func(t *testing.T) {
			stage, target := t.TempDir(), t.TempDir()
			names := []string{"librikit.exe"}
			if err := os.WriteFile(filepath.Join(target, "librikit.exe"), []byte("old"), 0o755); err != nil {
				t.Fatal(err)
			}
			if complete {
				if err := os.WriteFile(filepath.Join(stage, "librikit.exe"), []byte("new"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			okFile := filepath.Join(stage, "done.ok")
			errFile := filepath.Join(stage, "done.err")
			scriptPath := filepath.Join(stage, "apply.cmd")
			script := buildWindowsFileUpdateVerified(stage, target, names, okFile, errFile, nil)
			if err := os.WriteFile(scriptPath, []byte(script), 0o700); err != nil {
				t.Fatal(err)
			}
			out, runErr := exec.Command(windowsCmdExePath(), "/d", "/c", scriptPath).CombinedOutput()
			if complete != (runErr == nil) {
				t.Fatalf("windows script: %v (%s)", runErr, out)
			}
			got, err := os.ReadFile(filepath.Join(target, "librikit.exe"))
			want := "old"
			if complete {
				want = "new"
			}
			if err != nil || string(got) != want {
				t.Fatalf("librikit.exe = %q (%v), want %s", got, err, want)
			}
		})
	}
}
