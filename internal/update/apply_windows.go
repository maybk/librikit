//go:build windows

package update

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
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

	mode := CurrentInstallMode()
	switch strings.ToLower(filepath.Ext(archivePath)) {
	case ".exe":
		if mode != InstallModeWindowsInstaller {
			return nil, ErrSelfUpdateNotReady
		}
		return applyWindowsInstallerUpdate(ctx, archivePath, targetDir, os.TempDir(), os.Getpid(), startElevatedWindows)
	case ".zip":
		if mode != InstallModeInPlace {
			return nil, ErrSelfUpdateNotReady
		}
		return applyWindowsPortableZipUpdate(archivePath, targetDir)
	default:
		return nil, apperr.New(apperr.CodeUpdateInstallFailed, fmt.Sprintf("unsupported Windows update package format: %s", filepath.Base(archivePath)))
	}
}

func applyWindowsInstallerUpdate(
	ctx context.Context,
	archivePath, targetDir, tempDir string,
	parentPID int,
	launchElevated func(ctx context.Context, file, parameters, directory string) error,
) (func() error, error) {
	args, err := buildWindowsInstallerArgs(parentPID, targetDir)
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeUpdateInstallFailed, "prepare Windows installer arguments", err)
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	installerDir, err := os.MkdirTemp(tempDir, installerTempDirPrefix)
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeUpdateInstallFailed, "create temporary installer directory", err)
	}
	stagedSetup := filepath.Join(installerDir, filepath.Base(archivePath))
	if err := retryReplaceOnTransient(func() error {
		return os.Rename(archivePath, stagedSetup)
	}); err != nil {
		_ = os.RemoveAll(installerDir)
		return nil, apperr.Wrap(apperr.CodeUpdateInstallFailed, "stage Windows installer binary", err)
	}

	restore := func() {
		if err := retryReplaceOnTransient(func() error {
			return os.Rename(stagedSetup, archivePath)
		}); err != nil {
			slog.Warn("update.restore_staged_installer_failed", "component", "update", "error", err)
			return
		}
		_ = os.RemoveAll(installerDir)
	}

	// 使用受保护的 targetDir 作为提权安装程序工作目录，避免从普通用户可写的临时目录解析相对路径或 DLL。
	if err := launchElevated(ctx, stagedSetup, args, targetDir); err != nil {
		restore()
		if errors.Is(err, errElevationCancelled) {
			return nil, apperr.New(apperr.CodeElevationCancelled, "administrator authorization cancelled")
		}
		if errors.Is(err, errElevationRequired) {
			return nil, apperr.Wrap(apperr.CodeElevationRequired, "Windows UAC authorization failed", err)
		}
		return nil, apperr.Wrap(apperr.CodeUpdateInstallFailed, "launch elevated Windows installer", err)
	}

	// 安装程序已提权接管升级并在完成后通过 LaunchAsDesktopUser 降权拉起新版，
	// 主进程只需正常进入 StageRestarting 并优雅退出，由 NSIS 等待 PID 释放后覆盖文件。
	return func() error { return nil }, nil
}

func applyWindowsPortableZipUpdate(archivePath, targetDir string) (func() error, error) {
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

	// librikit.exe.old 仍被当前运行进程映像占用，留待重启后由 CleanDirectoryBackups 清理。
	if err := ReplaceFilesWithBackup(stageDir, targetDir, []string{"librikit.exe"}, 0o755, false); err != nil {
		return nil, apperr.Wrap(apperr.CodeUpdateInstallFailed, "replace application files", err)
	}

	targetExe := filepath.Join(targetDir, "librikit.exe")
	restart := func() error {
		return startDetachedProcess(targetExe, targetDir, restartArguments())
	}
	return restart, nil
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
