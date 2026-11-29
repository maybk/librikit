//go:build darwin

package update

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/unix"

	"librikit/internal/apperr"
)

func applyPlatformUpdate(ctx context.Context, archivePath string, _ ProgressFunc) (func() error, error) {
	selfExe, err := ResolveExecutablePath()
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeUpdateInstallFailed, "locate current application executable", err)
	}
	bundlePath, ok := ResolveMacAppBundlePath(selfExe)
	if !ok {
		return nil, ErrSelfUpdateNotReady
	}

	mountDir, err := os.MkdirTemp("", "librikit-dmg-mount-*")
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeUpdateInstallFailed, "create temporary DMG mount point", err)
	}
	defer func() {
		_ = os.RemoveAll(mountDir)
	}()

	attachCmd := exec.CommandContext(
		ctx,
		"/usr/bin/hdiutil",
		"attach",
		"-nobrowse",
		"-readonly",
		"-mountpoint",
		mountDir,
		archivePath,
	)
	if out, err := attachCmd.CombinedOutput(); err != nil {
		return nil, apperr.Wrap(apperr.CodeUpdateInstallFailed, fmt.Sprintf("mount update DMG image: %s", strings.TrimSpace(string(out))), err)
	}
	defer func() {
		detachCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		_ = exec.CommandContext(detachCtx, "/usr/bin/hdiutil", "detach", mountDir, "-force").Run()
	}()

	srcAppPath, err := findAppBundleInMount(mountDir)
	if err != nil {
		return nil, err
	}

	if err := replaceMacAppBundle(ctx, srcAppPath, bundlePath); err != nil {
		return nil, err
	}

	oldPID := os.Getpid()
	restart := func() error {
		return startMacRelaunch(oldPID, bundlePath)
	}
	return restart, nil
}

func startMacRelaunch(oldPID int, bundlePath string) error {
	if oldPID <= 1 {
		return apperr.New(apperr.CodeUpdateInstallFailed, fmt.Sprintf("invalid current process PID: %d", oldPID))
	}
	if strings.TrimSpace(bundlePath) == "" {
		return apperr.New(apperr.CodeUpdateInstallFailed, "application bundle path must not be empty")
	}
	cmd := exec.Command(
		"/bin/sh",
		"-c",
		buildMacRelaunchShellCmd(),
		"librikit-relaunch",
		strconv.Itoa(oldPID),
		bundlePath,
	)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		return apperr.Wrap(apperr.CodeUpdateInstallFailed, "launch updated application", err)
	}
	go func() {
		_ = cmd.Wait()
	}()
	return nil
}

func findAppBundleInMount(mountDir string) (string, error) {
	entries, err := os.ReadDir(mountDir)
	if err != nil {
		return "", apperr.Wrap(apperr.CodeUpdateInstallFailed, "read mounted update image", err)
	}
	for _, entry := range entries {
		if !strings.HasSuffix(strings.ToLower(entry.Name()), ".app") {
			continue
		}
		candidate := filepath.Join(mountDir, entry.Name())
		mainBin := filepath.Join(candidate, "Contents", "MacOS", "librikit")
		if isExecutableFile(mainBin) {
			return candidate, nil
		}
	}
	return "", apperr.New(apperr.CodeUpdateInstallFailed, "valid LibriKit.app not found in update image")
}

func isExecutableFile(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir() && info.Mode()&0o111 != 0
}

func replaceMacAppBundle(ctx context.Context, srcAppPath, dstAppPath string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	backupPath := dstAppPath + ".bak"
	if needsMacElevation(dstAppPath, backupPath) {
		return replaceMacAppBundleElevated(ctx, srcAppPath, dstAppPath, backupPath)
	}

	_, dstStatErr := os.Lstat(dstAppPath)
	dstExists := dstStatErr == nil
	if dstStatErr != nil && !errors.Is(dstStatErr, os.ErrNotExist) {
		return apperr.Wrap(apperr.CodeUpdateInstallFailed, "inspect existing application bundle", dstStatErr)
	}
	_, bakStatErr := os.Lstat(backupPath)
	bakExists := bakStatErr == nil
	if !dstExists && !bakExists {
		return apperr.Wrap(apperr.CodeUpdateInstallFailed, "existing application bundle not found", dstStatErr)
	}

	parentDir := filepath.Dir(dstAppPath)
	bundleName := filepath.Base(dstAppPath)
	stageDir, err := os.MkdirTemp(parentDir, "."+bundleName+".stage-*")
	if err != nil {
		if isMacPermissionError(err) {
			return replaceMacAppBundleElevated(ctx, srcAppPath, dstAppPath, backupPath)
		}
		return apperr.Wrap(apperr.CodeUpdateInstallFailed, "create update staging directory", err)
	}
	defer func() {
		_ = os.RemoveAll(stageDir)
	}()

	stageAppPath := filepath.Join(stageDir, bundleName)
	if out, err := exec.CommandContext(ctx, "/usr/bin/ditto", srcAppPath, stageAppPath).CombinedOutput(); err != nil {
		installErr := apperr.Wrap(apperr.CodeUpdateInstallFailed, fmt.Sprintf("stage updated application bundle: %s", strings.TrimSpace(string(out))), err)
		if !dstExists && bakExists {
			if restoreErr := os.Rename(backupPath, dstAppPath); restoreErr != nil {
				return errors.Join(ErrRollbackFailed, installErr.WithReason(apperr.ReasonUpdateRollbackFailed), restoreErr)
			}
		}
		return installErr
	}

	commitCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 2*time.Minute)
	defer cancel()
	_ = exec.CommandContext(commitCtx, "/usr/bin/xattr", "-dr", "com.apple.quarantine", stageAppPath).Run()

	if err := swapMacAppBundles(stageAppPath, dstAppPath, backupPath, dstExists); err != nil {
		if isMacPermissionError(err) && !errors.Is(err, ErrRollbackFailed) {
			return replaceMacAppBundleElevated(ctx, srcAppPath, dstAppPath, backupPath)
		}
		return err
	}

	touchBundle(dstAppPath)
	return nil
}

func needsMacElevation(dstAppPath, backupPath string) bool {
	if os.Geteuid() == 0 {
		return false
	}
	parentDir := filepath.Dir(dstAppPath)
	if unix.Access(parentDir, unix.W_OK|unix.X_OK) != nil {
		return true
	}
	// Only inspect backupPath when dstAppPath is absent; a stale read-only .bak must not
	// force an unnecessary elevated swap (and root chown) on a user-owned bundle.
	if need, exists := pathNeedsMacElevation(dstAppPath); exists {
		return need
	}
	if need, exists := pathNeedsMacElevation(backupPath); exists {
		return need
	}
	return false
}

func pathNeedsMacElevation(targetPath string) (need bool, exists bool) {
	info, err := os.Lstat(targetPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, false
		}
		return true, true
	}
	if unix.Access(targetPath, unix.W_OK) != nil {
		return true, true
	}
	if stat, ok := info.Sys().(*syscall.Stat_t); ok && int(stat.Uid) != os.Geteuid() {
		return true, true
	}
	return false, true
}

func swapMacAppBundles(stageAppPath, dstAppPath, backupPath string, dstExists bool) error {
	if dstExists {
		swapErr := unix.RenamexNp(stageAppPath, dstAppPath, unix.RENAME_SWAP)
		if swapErr == nil {
			_ = os.RemoveAll(backupPath)
			return nil
		}
		if isMacPermissionError(swapErr) {
			return fmt.Errorf("insufficient permission to swap application bundle: %w", os.ErrPermission)
		}
		if !shouldFallbackFromAtomicSwap(swapErr) {
			return apperr.Wrap(apperr.CodeUpdateInstallFailed, "replace application bundle", swapErr)
		}
	}
	return swapMacAppBundlesFallback(stageAppPath, dstAppPath, backupPath)
}

func swapMacAppBundlesFallback(stageAppPath, dstAppPath, backupPath string) error {
	hasBackup := false
	if _, err := os.Lstat(dstAppPath); err == nil {
		_ = os.RemoveAll(backupPath)
		if err := os.Rename(dstAppPath, backupPath); err != nil {
			if isMacPermissionError(err) {
				return fmt.Errorf("insufficient permission to back up application bundle: %w", os.ErrPermission)
			}
			return apperr.Wrap(apperr.CodeUpdateInstallFailed, "back up existing application bundle", err)
		}
		hasBackup = true
	} else if errors.Is(err, os.ErrNotExist) {
		if _, bakErr := os.Lstat(backupPath); bakErr == nil {
			hasBackup = true
		}
	} else {
		return apperr.Wrap(apperr.CodeUpdateInstallFailed, "inspect existing application bundle", err)
	}

	if err := os.Rename(stageAppPath, dstAppPath); err != nil {
		installErr := apperr.Wrap(apperr.CodeUpdateInstallFailed, "write updated application bundle", err)
		if hasBackup {
			if restoreErr := os.Rename(backupPath, dstAppPath); restoreErr != nil {
				return errors.Join(ErrRollbackFailed, installErr.WithReason(apperr.ReasonUpdateRollbackFailed), restoreErr)
			}
		}
		return installErr
	}

	if hasBackup {
		_ = os.RemoveAll(backupPath)
	}
	return nil
}

func isMacPermissionError(err error) bool {
	return errors.Is(err, os.ErrPermission) ||
		errors.Is(err, unix.EACCES) ||
		errors.Is(err, unix.EPERM)
}

func shouldFallbackFromAtomicSwap(err error) bool {
	return errors.Is(err, unix.ENOTSUP) ||
		errors.Is(err, unix.EOPNOTSUPP) ||
		errors.Is(err, unix.EINVAL) ||
		errors.Is(err, unix.ENOENT) ||
		errors.Is(err, unix.EXDEV)
}

func touchBundle(bundlePath string) {
	now := time.Now()
	_ = os.Chtimes(bundlePath, now, now)
}

func replaceMacAppBundleElevated(ctx context.Context, srcAppPath, dstAppPath, backupPath string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	expectedSums := make(map[string]string, 1)
	for _, rel := range []string{"Contents/MacOS/librikit"} {
		sum, err := fileSHA256Hex(filepath.Join(srcAppPath, filepath.FromSlash(rel)))
		if err != nil {
			return apperr.Wrap(apperr.CodeUpdateVerifyFailed, "hash staged macOS binary", err)
		}
		expectedSums[rel] = sum
	}
	shellCmd := buildMacElevatedUpdateVerified(srcAppPath, dstAppPath, backupPath, expectedSums)
	// 提权后的脚本必须完成替换或回滚，不能在文件事务中途杀掉授权调用方。
	if err := runElevatedDarwinShell(context.WithoutCancel(ctx), shellCmd); err != nil {
		if errors.Is(err, errElevationCancelled) {
			return apperr.New(apperr.CodeElevationCancelled, "administrator authorization cancelled")
		}
		return apperr.Wrap(apperr.CodeUpdateInstallFailed, "install update with administrator privileges", err)
	}
	return nil
}
