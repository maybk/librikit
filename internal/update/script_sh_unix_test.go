//go:build unix

package update

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestPOSIXInstallerReplacesOrRestoresOriginal(t *testing.T) {
	install, err := exec.LookPath("install")
	if err != nil {
		t.Skip("install unavailable")
	}
	for _, complete := range []bool{true, false} {
		t.Run(map[bool]string{true: "complete", false: "missing-binary"}[complete], func(t *testing.T) {
			stage, target := t.TempDir(), t.TempDir()
			names := []string{"librikit"}
			if err := os.WriteFile(filepath.Join(target, "librikit"), []byte("old"), 0o755); err != nil {
				t.Fatal(err)
			}
			if complete {
				if err := os.WriteFile(filepath.Join(stage, "librikit"), []byte("new"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			out, runErr := exec.Command("/bin/sh", "-c", buildPOSIXFileUpdateVerified(stage, target, names, install, nil)).CombinedOutput()
			if complete != (runErr == nil) {
				t.Fatalf("installation: %v (%s)", runErr, out)
			}
			got, err := os.ReadFile(filepath.Join(target, "librikit"))
			want := "old"
			if complete {
				want = "new"
			}
			if err != nil || string(got) != want {
				t.Fatalf("librikit = %q (%v), want %s", got, err, want)
			}
			if complete {
				if _, err := os.Stat(filepath.Join(target, "librikit.old")); !os.IsNotExist(err) {
					t.Fatalf("expected librikit.old to be removed after elevated Linux update, err=%v", err)
				}
			}
		})
	}
}
