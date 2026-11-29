package update

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"librikit/internal/apperr"
)

const maxExtractedBinaryBytes = 250 << 20 // 250 MiB

// ResolveExecutablePath 获取当前进程可执行文件的真实绝对路径（自动解析符号链接）。
func ResolveExecutablePath() (string, error) {
	selfExe, err := os.Executable()
	if err != nil {
		return "", apperr.Wrap(apperr.CodeUpdateInstallFailed, "locate current executable", err)
	}
	if resolved, err := filepath.EvalSymlinks(selfExe); err == nil {
		selfExe = resolved
	}
	return selfExe, nil
}

// CleanupOldArtifacts 清理上次自更新在当前可执行文件同目录下遗留的备份文件。
func CleanupOldArtifacts() {
	selfExe, err := ResolveExecutablePath()
	if err != nil {
		return
	}
	CleanDirectoryBackups(filepath.Dir(selfExe))
	if bundlePath, ok := ResolveMacAppBundlePath(selfExe); ok {
		CleanMacBundleArtifacts(bundlePath)
	}
}

// CanInstallCurrentProcess 判断当前正在运行的进程安装形态是否支持原地自更新。
func CanInstallCurrentProcess() bool {
	selfExe, err := ResolveExecutablePath()
	if err != nil {
		return false
	}
	if strings.TrimSpace(os.Getenv("FLATPAK_ID")) != "" {
		return false
	}
	return CanInstallInPlace(runtime.GOOS, selfExe, os.Getenv("APPIMAGE"))
}

// CanInstallInPlace 判断给定的平台、可执行文件路径与环境变量是否支持原地自更新替换。
func CanInstallInPlace(goos, exePath, appImageEnv string) bool {
	cleaned := strings.TrimSpace(exePath)
	if cleaned == "" {
		return false
	}
	slashPath := filepath.ToSlash(filepath.Clean(cleaned))
	switch strings.ToLower(strings.TrimSpace(goos)) {
	case "darwin":
		if strings.Contains(slashPath, "/AppTranslocation/") || strings.HasPrefix(slashPath, "/Volumes/") {
			return false
		}
		_, ok := ResolveMacAppBundlePath(cleaned)
		return ok
	case "windows":
		return true
	case "linux":
		// AppImage 运行在只读 FUSE 挂载目录中，系统发行包（/usr/bin、/snap、/nix/store、Flatpak、Linuxbrew 等）归包管理器托管，均不支持按 tar.gz 原地覆盖。
		if strings.TrimSpace(appImageEnv) != "" {
			return false
		}
		for _, managedPrefix := range []string{"/usr/bin/", "/bin/", "/sbin/", "/usr/sbin/", "/snap/", "/nix/store/", "/app/", "/home/linuxbrew/"} {
			if strings.HasPrefix(slashPath, managedPrefix) {
				return false
			}
		}
		return true
	default:
		return false
	}
}

// CleanDirectoryBackups 在对应目标文件仍存在的前提下清理自更新残留备份文件。
func CleanDirectoryBackups(dir string) {
	for _, name := range []string{
		"librikit.exe.old",
		"librikit.old",
	} {
		targetName := strings.TrimSuffix(name, ".old")
		if _, err := os.Stat(filepath.Join(dir, targetName)); err == nil {
			_ = os.Remove(filepath.Join(dir, name))
		}
	}
}

// CleanMacBundleArtifacts 清理指定 macOS .app 同目录下遗留的自更新备份与暂存目录。
func CleanMacBundleArtifacts(bundlePath string) {
	if _, err := os.Lstat(bundlePath); err != nil {
		return
	}
	_ = os.RemoveAll(bundlePath + ".bak")
	_ = os.RemoveAll(bundlePath + ".new")
	_ = os.RemoveAll(bundlePath + ".stage")
	parentDir := filepath.Dir(bundlePath)
	stagePrefix := "." + filepath.Base(bundlePath) + ".stage-"
	entries, err := os.ReadDir(parentDir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), stagePrefix) {
			_ = os.RemoveAll(filepath.Join(parentDir, entry.Name()))
		}
	}
}

// ExtractZipTargets 从 ZIP 归档中按文件名提取必选文件集到 destDir。
func ExtractZipTargets(zipPath, destDir string, requiredFiles map[string]os.FileMode) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return apperr.Wrap(apperr.CodeUpdateInstallFailed, "open update zip archive", err)
	}
	defer r.Close()

	extracted := make(map[string]bool, len(requiredFiles))
	for _, f := range r.File {
		if !f.Mode().IsRegular() {
			continue
		}
		base := filepath.Base(filepath.Clean(filepath.FromSlash(f.Name)))
		targetMode, ok := requiredFiles[base]
		if !ok {
			continue
		}
		if err := extractSingleStream(destDir, base, targetMode, f.Open); err != nil {
			return err
		}
		extracted[base] = true
	}

	for name := range requiredFiles {
		if !extracted[name] {
			return apperr.New(apperr.CodeUpdateInstallFailed, fmt.Sprintf("update archive missing required file: %s", name))
		}
	}
	return nil
}

// ExtractTarGzTargets 从 .tar.gz 归档中按文件名提取指定文件集到 destDir。
func ExtractTarGzTargets(tarGzPath, destDir string, requiredFiles map[string]os.FileMode) error {
	f, err := os.Open(tarGzPath)
	if err != nil {
		return apperr.Wrap(apperr.CodeUpdateInstallFailed, "open update archive", err)
	}
	defer f.Close()

	gz, err := gzip.NewReader(f)
	if err != nil {
		return apperr.Wrap(apperr.CodeUpdateInstallFailed, "parse update gzip stream", err)
	}
	defer gz.Close()

	tr := tar.NewReader(gz)
	extracted := make(map[string]bool, len(requiredFiles))
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return apperr.Wrap(apperr.CodeUpdateInstallFailed, "read update archive entry", err)
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		base := filepath.Base(filepath.Clean(filepath.FromSlash(hdr.Name)))
		mode, ok := requiredFiles[base]
		if !ok {
			continue
		}
		if err := writeLimitedFile(filepath.Join(destDir, base), tr, mode); err != nil {
			return err
		}
		extracted[base] = true
	}

	for name := range requiredFiles {
		if !extracted[name] {
			return apperr.New(apperr.CodeUpdateInstallFailed, fmt.Sprintf("update archive missing required file: %s", name))
		}
	}
	return nil
}

func extractSingleStream(destDir, baseName string, mode os.FileMode, openFn func() (io.ReadCloser, error)) error {
	rc, err := openFn()
	if err != nil {
		return err
	}
	defer rc.Close()
	return writeLimitedFile(filepath.Join(destDir, baseName), rc, mode)
}

func writeLimitedFile(targetPath string, r io.Reader, mode os.FileMode) error {
	out, err := os.OpenFile(targetPath, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	limited := io.LimitReader(r, maxExtractedBinaryBytes+1)
	n, copyErr := io.Copy(out, limited)
	var syncErr error
	if copyErr == nil {
		syncErr = out.Sync()
	}
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(targetPath)
		return copyErr
	}
	if syncErr != nil {
		_ = os.Remove(targetPath)
		return syncErr
	}
	if closeErr != nil {
		_ = os.Remove(targetPath)
		return closeErr
	}
	if n > maxExtractedBinaryBytes {
		_ = os.Remove(targetPath)
		return apperr.New(apperr.CodeUpdateInstallFailed, "extracted update binary exceeds size limit")
	}
	return os.Chmod(targetPath, mode)
}

func fileSHA256Hex(filePath string) (string, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// ErrRollbackFailed 表示组件恢复未完成，禁止直接重试安装覆盖剩余备份。
var ErrRollbackFailed = apperr.NewWithReason(apperr.CodeUpdateInstallFailed, apperr.ReasonUpdateRollbackFailed, "failed to roll back previous application files")

// ReplaceFilesWithBackup 将 stageDir 中的文件原子替换到 targetDir（原文件先重命名为 .old，若中途失败自动逆序回滚）。
func ReplaceFilesWithBackup(stageDir, targetDir string, names []string, mode os.FileMode, removeBackup bool) error {
	var backedUp []string
	var replaced []string

	rollback := func() error {
		var rollbackErr error
		for _, name := range slices.Backward(replaced) {
			if err := os.Remove(filepath.Join(targetDir, name)); err != nil && !errors.Is(err, os.ErrNotExist) {
				rollbackErr = errors.Join(rollbackErr, err)
			}
		}
		for _, name := range slices.Backward(backedUp) {
			oldPath := filepath.Join(targetDir, name+".old")
			dstPath := filepath.Join(targetDir, name)
			rollbackErr = errors.Join(rollbackErr, os.Rename(oldPath, dstPath))
		}
		return rollbackErr
	}

	fail := func(cause error) error {
		if restoreErr := rollback(); restoreErr != nil {
			return errors.Join(ErrRollbackFailed, cause, restoreErr)
		}
		return cause
	}

	for _, name := range names {
		srcPath := filepath.Join(stageDir, name)
		dstPath := filepath.Join(targetDir, name)
		oldPath := dstPath + ".old"

		if _, err := os.Stat(dstPath); err == nil {
			_ = os.Remove(oldPath)
			if err := os.Rename(dstPath, oldPath); err != nil {
				return fail(err)
			}
			backedUp = append(backedUp, name)
		} else if errors.Is(err, os.ErrNotExist) {
			if _, oldErr := os.Stat(oldPath); oldErr == nil {
				backedUp = append(backedUp, name)
			}
		} else {
			return fail(err)
		}

		if err := copyAndRenameFile(srcPath, dstPath, mode); err != nil {
			return fail(err)
		}
		replaced = append(replaced, name)
	}

	if removeBackup {
		for _, name := range backedUp {
			_ = os.Remove(filepath.Join(targetDir, name+".old"))
		}
	}
	return nil
}

func copyAndRenameFile(srcPath, dstPath string, mode os.FileMode) error {
	in, err := os.Open(srcPath)
	if err != nil {
		return err
	}
	defer in.Close()

	tmpPath := dstPath + ".new"
	_ = os.Remove(tmpPath)
	if err := writeLimitedFile(tmpPath, in, mode); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, dstPath); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}

// ResolveMacAppBundlePath 从可执行文件路径向上查找所属的 .app 包根目录。
func ResolveMacAppBundlePath(exePath string) (string, bool) {
	if !path.IsAbs(exePath) || strings.HasSuffix(exePath, "/") {
		return "", false
	}
	cleaned := path.Clean(exePath)
	dir := path.Dir(cleaned)
	if path.Base(dir) != "MacOS" {
		return "", false
	}
	contentsDir := path.Dir(dir)
	if path.Base(contentsDir) != "Contents" {
		return "", false
	}
	bundleDir := path.Dir(contentsDir)
	base := path.Base(bundleDir)
	if len(base) <= len(".app") || !strings.EqualFold(path.Ext(base), ".app") {
		return "", false
	}
	return bundleDir, true
}
