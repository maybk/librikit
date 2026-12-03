//go:build windows

package update

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"librikit/internal/apperr"
)

func TestIsWindowsTransientReplaceErr(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want bool
	}{
		{"permission", os.ErrPermission, true},
		{"sharing_violation", syscall.Errno(32), true},
		{"lock_violation", syscall.Errno(33), true},
		{"user_mapped_file", syscall.Errno(1224), true},
		{"not_exist", os.ErrNotExist, false},
		{"other", errors.New("other"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := isWindowsTransientReplaceErr(tc.err); got != tc.want {
				t.Fatalf("isWindowsTransientReplaceErr(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}

func TestIsWindowsDirWritableDeleteOnClose(t *testing.T) {
	dir := t.TempDir()
	if !isWindowsDirWritable(dir) {
		t.Fatalf("expected temp dir %q to be writable", dir)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("expected FILE_FLAG_DELETE_ON_CLOSE probe to leave zero files, got %d", len(entries))
	}

	if isWindowsDirWritableWithOp(dir, func(string) error { return os.ErrPermission }) {
		t.Fatal("expected permission error to report non-writable")
	}
	if isWindowsDirWritableWithOp("", func(string) error { return nil }) {
		t.Fatal("expected empty dir to report non-writable")
	}
}

func TestIsRegularNonReparseFile(t *testing.T) {
	dir := t.TempDir()
	regular := filepath.Join(dir, "uninstall.exe")
	if err := os.WriteFile(regular, []byte("uninst"), 0o600); err != nil {
		t.Fatal(err)
	}
	if !isRegularNonReparseFile(regular) {
		t.Fatal("expected regular file to return true")
	}
	if isRegularNonReparseFile(dir) {
		t.Fatal("expected directory to return false")
	}
	if isRegularNonReparseFile(filepath.Join(dir, "missing.exe")) {
		t.Fatal("expected missing file to return false")
	}
}

func TestApplyWindowsInstallerUpdateSuccessAndRecovery(t *testing.T) {
	t.Run("success_stages_and_launches_from_target_dir", func(t *testing.T) {
		downloadDir := t.TempDir()
		tempDir := t.TempDir()
		targetDir := filepath.Join(t.TempDir(), "LibriKit App")
		if err := os.MkdirAll(targetDir, 0o755); err != nil {
			t.Fatal(err)
		}
		archivePath := filepath.Join(downloadDir, "librikit-0.2.0-windows-amd64-setup.exe")
		if err := os.WriteFile(archivePath, []byte("setup-binary"), 0o600); err != nil {
			t.Fatal(err)
		}

		var gotFile, gotParams, gotDir string
		restart, err := applyWindowsInstallerUpdate(
			context.Background(),
			archivePath,
			targetDir,
			tempDir,
			4242,
			func(_ context.Context, file, parameters, directory string) error {
				gotFile, gotParams, gotDir = file, parameters, directory
				return nil
			},
		)
		if err != nil {
			t.Fatalf("applyWindowsInstallerUpdate: %v", err)
		}
		if restart == nil || restart() != nil {
			t.Fatal("expected no-op restart function returning nil")
		}
		if gotDir != targetDir {
			t.Fatalf("working dir = %q, want %q", gotDir, targetDir)
		}
		wantParams := "/UPDATE /P /WAITPID=4242 /D=" + targetDir
		if gotParams != wantParams {
			t.Fatalf("params = %q, want %q", gotParams, wantParams)
		}
		if !strings.HasPrefix(filepath.Base(filepath.Dir(gotFile)), installerTempDirPrefix) {
			t.Fatalf("staged installer dir %q missing prefix %q", gotFile, installerTempDirPrefix)
		}
		if _, err := os.Stat(gotFile); err != nil {
			t.Fatalf("expected staged setup.exe to exist: %v", err)
		}
		if _, err := os.Stat(archivePath); !os.IsNotExist(err) {
			t.Fatalf("expected original download path to be moved out, err=%v", err)
		}
	})

	for _, tc := range []struct {
		name      string
		launchErr error
		wantCode  apperr.Code
	}{
		{"uac_cancelled", errElevationCancelled, apperr.CodeElevationCancelled},
		{"elevation_required", errElevationRequired, apperr.CodeElevationRequired},
		{"launch_failed", errors.New("exit status 1"), apperr.CodeUpdateInstallFailed},
	} {
		t.Run(tc.name+"_restores_staged_installer", func(t *testing.T) {
			downloadDir := t.TempDir()
			tempDir := t.TempDir()
			targetDir := t.TempDir()
			archivePath := filepath.Join(downloadDir, "librikit-0.2.0-windows-amd64-setup.exe")
			if err := os.WriteFile(archivePath, []byte("setup-binary"), 0o600); err != nil {
				t.Fatal(err)
			}

			_, err := applyWindowsInstallerUpdate(
				context.Background(),
				archivePath,
				targetDir,
				tempDir,
				4242,
				func(context.Context, string, string, string) error {
					return tc.launchErr
				},
			)
			if err == nil || apperr.From(err).Code != tc.wantCode {
				t.Fatalf("err = %v, want code %s", err, tc.wantCode)
			}
			got, readErr := os.ReadFile(archivePath)
			if readErr != nil || string(got) != "setup-binary" {
				t.Fatalf("expected setup.exe restored to %q, got %q (%v)", archivePath, got, readErr)
			}
			entries, err := os.ReadDir(tempDir)
			if err != nil || len(entries) != 0 {
				t.Fatalf("expected empty tempDir after rollback, got %d entries (err=%v)", len(entries), err)
			}
		})
	}
}

func TestApplyWindowsPortableZipUpdateAndBackupCleanup(t *testing.T) {
	targetDir := t.TempDir()
	origExe := filepath.Join(targetDir, "librikit.exe")
	if err := os.WriteFile(origExe, []byte("old-binary"), 0o755); err != nil {
		t.Fatal(err)
	}

	zipBuf := new(bytes.Buffer)
	zw := zip.NewWriter(zipBuf)
	fw, err := zw.Create("librikit.exe")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fw.Write([]byte("new-binary"))
	_ = zw.Close()

	zipPath := filepath.Join(t.TempDir(), "librikit-0.2.0-windows-amd64.zip")
	if err := os.WriteFile(zipPath, zipBuf.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}

	restart, err := applyWindowsPortableZipUpdate(zipPath, targetDir)
	if err != nil {
		t.Fatalf("applyWindowsPortableZipUpdate: %v", err)
	}
	if restart == nil {
		t.Fatal("expected non-nil restart function")
	}
	got, err := os.ReadFile(origExe)
	if err != nil || string(got) != "new-binary" {
		t.Fatalf("librikit.exe = %q (%v), want new-binary", got, err)
	}
	if _, err := os.Stat(origExe + ".old"); err != nil {
		t.Fatalf("expected librikit.exe.old to remain until restart cleanup: %v", err)
	}

	CleanDirectoryBackups(targetDir)
	if _, err := os.Stat(origExe + ".old"); !os.IsNotExist(err) {
		t.Fatalf("expected CleanDirectoryBackups to remove librikit.exe.old, err=%v", err)
	}
}
