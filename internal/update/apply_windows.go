//go:build windows

package update

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"

	"golang.org/x/sys/windows"

	"librikit/internal/apperr"
)

func applyPlatformUpdate(ctx context.Context, archivePath string, _ ProgressFunc) (func() error, error) {
	selfExe, err := ResolveExecutablePath()
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeUpdateInstallFailed, "locate current executable", err)
	}
	targetDir := filepath.Dir(selfExe)

	stageDir, err := os.MkdirTemp("", "librikit-win-stage-*")
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeUpdateInstallFailed, "create temporary extraction directory", err)
	}
	defer func() {
		_ = os.RemoveAll(stageDir)
	}()

	required := map[string]os.FileMode{
		"librikit.exe": 0o755,
	}
	if err := ExtractZipTargets(archivePath, stageDir, required); err != nil {
		return nil, err
	}

	files := []string{"librikit.exe"}
	if needsWindowsElevation(targetDir) {
		if elevErr := replaceWindowsFilesElevated(ctx, stageDir, targetDir, files); elevErr != nil {
			return nil, elevErr
		}
	} else if err := ReplaceFilesWithBackup(stageDir, targetDir, files, 0o755, false); err != nil {
		if errors.Is(err, os.ErrPermission) && !errors.Is(err, ErrRollbackFailed) {
			if elevErr := replaceWindowsFilesElevated(ctx, stageDir, targetDir, files); elevErr != nil {
				return nil, elevErr
			}
		} else {
			return nil, apperr.Wrap(apperr.CodeUpdateInstallFailed, "replace application files", err)
		}
	}

	targetExe := filepath.Join(targetDir, "librikit.exe")
	restart := func() error {
		return startDetachedProcess(targetExe, targetDir, restartArguments())
	}
	return restart, nil
}

// needsWindowsElevation 在执行文件替换前快速探测目标目录是否可写，
// 避免在 Program Files 等只读安装目录触发 ~2.5s 瞬时锁重试后再弹出 UAC。
// 客户端清单已声明 requestedExecutionLevel="asInvoker"，不会受 UAC VirtualStore 干扰。
func needsWindowsElevation(targetDir string) bool {
	return needsWindowsElevationWithProbe(targetDir, os.CreateTemp)
}

func needsWindowsElevationWithProbe(targetDir string, createTemp func(dir, pattern string) (*os.File, error)) bool {
	f, err := createTemp(targetDir, ".librikit-write-probe-*")
	if err != nil {
		return errors.Is(err, os.ErrPermission)
	}
	probePath := f.Name()
	_ = f.Close()
	_ = retryReplaceOnTransient(func() error {
		return removeIfExists(probePath)
	})
	return false
}

func startDetachedProcess(exePath, workDir string, args []string) error {
	cmd := exec.Command(exePath, args...)
	cmd.Dir = workDir
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags:    syscall.CREATE_NEW_PROCESS_GROUP,
		NoInheritHandles: true,
	}
	if err := cmd.Start(); err != nil {
		return apperr.Wrap(apperr.CodeUpdateInstallFailed, "launch updated application", err)
	}
	_ = cmd.Process.Release()
	return nil
}

func windowsCmdExePath() string {
	if sysDir, err := windows.GetSystemDirectory(); err == nil && sysDir != "" {
		return filepath.Join(sysDir, "cmd.exe")
	}
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	return filepath.Join(root, "System32", "cmd.exe")
}

func replaceWindowsFilesElevated(ctx context.Context, stageDir, targetDir string, files []string) error {
	expectedSums := make(map[string]string, len(files))
	for _, name := range files {
		sum, err := fileSHA256Hex(filepath.Join(stageDir, name))
		if err != nil {
			return apperr.Wrap(apperr.CodeUpdateVerifyFailed, "hash staged Windows binary", err)
		}
		expectedSums[name] = sum
	}
	scriptPath := filepath.Join(stageDir, "apply-update.cmd")
	okSentinel := filepath.Join(stageDir, "done.ok")
	errSentinel := filepath.Join(stageDir, "done.err")

	content := buildWindowsFileUpdateVerified(stageDir, targetDir, files, okSentinel, errSentinel, expectedSums)
	if err := os.WriteFile(scriptPath, []byte(content), 0o700); err != nil {
		return apperr.Wrap(apperr.CodeUpdateInstallFailed, "write elevated update script", err)
	}

	if err := ctx.Err(); err != nil {
		return err
	}
	code, err := runElevatedWindows(context.WithoutCancel(ctx), windowsCmdExePath(), `/d /c ""`+scriptPath+`""`, targetDir)
	if err != nil {
		if errors.Is(err, errElevationCancelled) {
			return apperr.New(apperr.CodeElevationCancelled, "administrator authorization cancelled")
		}
		return apperr.Wrap(apperr.CodeElevationRequired, "Windows UAC authorization failed", err)
	}
	if code != 0 {
		return apperr.New(apperr.CodeUpdateInstallFailed, fmt.Sprintf("elevated installer exited with code %d", code))
	}
	if _, err := os.Stat(okSentinel); err == nil {
		return nil
	}
	return apperr.New(apperr.CodeUpdateInstallFailed, "elevated installation did not complete")
}
