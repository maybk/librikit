//go:build !windows

package storage

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
)

// RenameWithRetry 在类 Unix 系统上执行 POSIX 原子重命名。
func RenameWithRetry(src, dst string) error {
	return os.Rename(src, dst)
}

// RemoveAllWithRetry 在类 Unix 系统上递归移除目录树。
func RemoveAllWithRetry(path string) error {
	return os.RemoveAll(path)
}

// SyncDir 刷新类 Unix 父目录元数据至持久化存储（仅用于关键原子提交与目录发布），
// 自动忽略特殊文件系统（tmpfs/FAT/FUSE 等）不支持目录 fsync 时的良性错误。
func SyncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	syncErr := d.Sync()
	closeErr := d.Close()
	if syncErr != nil && !isIgnorableDirSyncError(syncErr) {
		return syncErr
	}
	return closeErr
}

// MarkDataDirNoIndex 在 macOS/Linux 数据根目录放置对应索引器排除标记，防止桌面索引器扫描内部书库与缓存。
func MarkDataDirNoIndex(dir string) error {
	var markerName string
	switch runtime.GOOS {
	case "darwin":
		markerName = ".metadata_never_index"
	case "linux":
		markerName = ".trackerignore"
	default:
		return nil
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return &os.PathError{Op: "open", Path: dir, Err: os.ErrInvalid}
	}
	f, err := os.OpenFile(filepath.Join(dir, markerName), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if errors.Is(err, os.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return f.Close()
}

func isIgnorableDirSyncError(err error) bool {
	return errors.Is(err, syscall.EINVAL) ||
		errors.Is(err, syscall.EBADF) ||
		errors.Is(err, syscall.EROFS) ||
		errors.Is(err, syscall.ENOTSUP) ||
		errors.Is(err, syscall.EOPNOTSUPP)
}
