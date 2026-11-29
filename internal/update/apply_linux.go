//go:build linux

package update

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"

	"librikit/internal/apperr"
)

func applyPlatformUpdate(ctx context.Context, archivePath string, _ ProgressFunc) (func() error, error) {
	selfExe, err := ResolveExecutablePath()
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeUpdateInstallFailed, "locate current executable", err)
	}
	targetDir := filepath.Dir(selfExe)

	stageDir, err := os.MkdirTemp("", "librikit-linux-stage-*")
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeUpdateInstallFailed, "create temporary extraction directory", err)
	}
	defer func() {
		_ = os.RemoveAll(stageDir)
	}()

	required := map[string]os.FileMode{
		"librikit": 0o755,
	}
	if err := ExtractTarGzTargets(archivePath, stageDir, required); err != nil {
		return nil, err
	}

	files := []string{"librikit"}
	if err := ReplaceFilesWithBackup(stageDir, targetDir, files, 0o755, false); err != nil {
		if errors.Is(err, os.ErrPermission) && !errors.Is(err, ErrRollbackFailed) {
			if elevErr := replaceLinuxFilesElevated(ctx, stageDir, targetDir); elevErr != nil {
				return nil, elevErr
			}
		} else {
			return nil, apperr.Wrap(apperr.CodeUpdateInstallFailed, "replace executable files", err)
		}
	}

	restart := func() error {
		return startDetachedProcess(selfExe, targetDir, restartArguments())
	}
	return restart, nil
}

func startDetachedProcess(exePath, workDir string, args []string) error {
	cmd := exec.Command(exePath, args...)
	cmd.Dir = workDir
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return apperr.Wrap(apperr.CodeUpdateInstallFailed, "launch updated application", err)
	}
	go func() {
		_ = cmd.Wait()
	}()
	return nil
}

func replaceLinuxFilesElevated(ctx context.Context, stageDir, targetDir string) error {
	installBin, ok := resolveTrustedSystemBinary("/usr/bin/install", "/bin/install")
	if !ok {
		return apperr.New(apperr.CodeElevationRequired, fmt.Sprintf("trusted install binary unavailable for %s", targetDir))
	}
	shBin, ok := resolveTrustedSystemBinary("/bin/sh", "/usr/bin/sh")
	if !ok {
		return apperr.New(apperr.CodeElevationRequired, fmt.Sprintf("trusted sh binary unavailable for %s", targetDir))
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	names := []string{"librikit"}
	expectedSums := make(map[string]string, len(names))
	for _, name := range names {
		sum, err := fileSHA256Hex(filepath.Join(stageDir, name))
		if err != nil {
			return apperr.Wrap(apperr.CodeUpdateVerifyFailed, "hash staged update binary", err)
		}
		expectedSums[name] = sum
	}
	script := buildPOSIXFileUpdateVerified(stageDir, targetDir, names, installBin, expectedSums)
	if runErr := runElevatedLinux(context.WithoutCancel(ctx), shBin, "-c", script); runErr != nil {
		if errors.Is(runErr, errElevationCancelled) {
			return apperr.New(apperr.CodeElevationCancelled, "administrator authorization cancelled")
		}
		if strings.Contains(runErr.Error(), "requires pkexec") {
			return apperr.Wrap(apperr.CodeElevationRequired, fmt.Sprintf("administrator privileges required to update %s", targetDir), runErr)
		}
		return apperr.Wrap(apperr.CodeUpdateInstallFailed, "elevated installation failed", runErr)
	}
	return nil
}
