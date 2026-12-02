package storage

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
)

const (
	// CacheDirTagFileName 是 Bryan Ford Cache Directory Tagging Specification 定义的标准标记文件名。
	CacheDirTagFileName  = "CACHEDIR.TAG"
	cacheDirTagSignature = "Signature: 8a477f597d28d172789f06886806bc55"
	cacheDirTagContent   = cacheDirTagSignature + "\n# This file is a cache directory tag created by LibriKit.\n# For information about cache directory tags, see:\n# https://bford.info/cachedir/\n"
)

// ErrFileTooLarge 表示常规文件大小超过调用方允许的最大字节上限。
var ErrFileTooLarge = errors.New("file exceeds size limit")

var utf8BOM = []byte{0xEF, 0xBB, 0xBF}

// StripUTF8BOM 去除跨平台复制或编辑可能引入的 UTF-8 BOM 前缀。
func StripUTF8BOM(data []byte) []byte {
	return bytes.TrimPrefix(data, utf8BOM)
}

// EnsurePrivateDir 确保私有目录存在，并将其收紧为仅当前用户可访问（Unix 0700，Windows 可继承 Protected DACL）。
func EnsurePrivateDir(path string) error {
	if err := os.MkdirAll(path, 0o700); err != nil {
		return err
	}
	return RestrictPrivateDir(path)
}

// RegularDirExists 以不跟随符号链接的方式检查目标是否为常规目录：
// 不存在返回 (false, nil)，为符号链接或非目录返回 os.ErrInvalid。
func RegularDirExists(path string) (bool, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return false, fmt.Errorf("%w: %s is not a regular directory", os.ErrInvalid, filepath.Base(path))
	}
	return true, nil
}

// EnsureCacheDirTag 在可丢弃临时/缓存目录根幂等写入标准 CACHEDIR.TAG（前 43 字节为规范签名），
// 拒绝跟随符号链接或覆写非普通文件，便于 BorgBackup、Restic、GNU tar 等备份工具自动跳过。
func EnsureCacheDirTag(dir string) error {
	exists, err := RegularDirExists(dir)
	if err != nil {
		return err
	}
	if !exists {
		return fmt.Errorf("%w: cache directory does not exist", os.ErrNotExist)
	}
	tagPath := filepath.Join(dir, CacheDirTagFileName)
	info, err := os.Lstat(tagPath)
	if err == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			return fmt.Errorf("%w: %s must be a regular file", os.ErrInvalid, CacheDirTagFileName)
		}
		f, _, openErr := OpenRegularFileNoFollow(tagPath)
		if openErr == nil {
			var head [len(cacheDirTagSignature)]byte
			n, _ := io.ReadFull(f, head[:])
			_ = f.Close()
			if n == len(cacheDirTagSignature) && string(head[:]) == cacheDirTagSignature {
				return nil
			}
		} else if errors.Is(openErr, os.ErrInvalid) {
			return openErr
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return WritePrivateFile(tagPath, []byte(cacheDirTagContent))
}

// WriteFileAtomic 在目标目录内通过临时文件 + Sync + Rename 原子写入文件，并强制应用指定权限。
func WriteFileAtomic(path string, data []byte, perm os.FileMode) error {
	return WriteFileAtomicWithHook(path, data, perm, nil)
}

// WritePrivateFile 以仅当前用户可读写权限原子写入敏感或私有文件：
// 在临时文件关闭落盘后、原子替换目标前收紧系统文件权限（Unix 0600，Windows NTFS 受保护 DACL）。
func WritePrivateFile(path string, data []byte) error {
	return WriteFileAtomicWithHook(path, data, 0o600, RestrictPrivateFile)
}

// WritePrivateFileFrom 通过回调流式写入。回调失败时保留现有目标。
func WritePrivateFileFrom(path string, write func(io.Writer) error) error {
	return writeFileAtomic(path, 0o600, write, RestrictPrivateFile)
}

// WriteFileAtomicWithHook 与 WriteFileAtomic 相同，但在临时文件关闭落盘后、原子重命名之前执行可选钩子
// （例如在 Windows NTFS 上提前收紧 Protected DACL，消除重命名后的权限暴露窗口；钩子报错时清理临时文件且不覆盖原目标）。
func WriteFileAtomicWithHook(path string, data []byte, perm os.FileMode, beforeRename func(tmpPath string) error) error {
	return writeFileAtomic(path, perm, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	}, beforeRename)
}

func writeFileAtomic(path string, perm os.FileMode, write func(io.Writer) error, beforeRename func(tmpPath string) error) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := func() {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
	}

	if err := tmp.Chmod(perm); err != nil {
		cleanup()
		return err
	}
	if err := write(tmp); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Sync(); err != nil {
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if beforeRename != nil {
		if err := beforeRename(tmpPath); err != nil {
			_ = os.Remove(tmpPath)
			return err
		}
	}
	if err := RenameWithRetry(tmpPath, path); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return SyncDir(dir)
}

// OpenRegularFileNoFollow 以不跟随符号链接与重解析点的方式原子只读打开常规文件，
// 拒绝目录、管道、符号链接与重解析点，并返回与句柄一致的文件元信息（无 Lstat/open 竞态窗口）。
func OpenRegularFileNoFollow(path string) (*os.File, os.FileInfo, error) {
	return openRegularNoFollow(path)
}

// ReadRegularFileBounded 防符号链接/重解析点打开并读取不超过 maxBytes 的常规文件，拒绝目录、管道与超大文件。
func ReadRegularFileBounded(path string, maxBytes int64) ([]byte, error) {
	data, _, err := ReadRegularFileBoundedWithInfo(path, maxBytes)
	return data, err
}

// ReadRegularFileBoundedWithInfo 与 ReadRegularFileBounded 相同，并在同一次句柄读取中返回文件元信息以消除二次 Stat 的 TOCTOU 窗口。
func ReadRegularFileBoundedWithInfo(path string, maxBytes int64) ([]byte, os.FileInfo, error) {
	if maxBytes < 0 {
		return nil, nil, os.ErrInvalid
	}
	f, info, err := OpenRegularFileNoFollow(path)
	if err != nil {
		return nil, nil, err
	}
	defer f.Close()
	raw, err := readOpenRegularBoundedWithInfo(f, info, maxBytes)
	if err != nil {
		return nil, nil, err
	}
	return raw, info, nil
}

// ReadOpenRegularFileBounded 从已打开句柄读取不超过 maxBytes 的常规文件。
func ReadOpenRegularFileBounded(f *os.File, maxBytes int64) ([]byte, error) {
	if maxBytes < 0 {
		return nil, os.ErrInvalid
	}
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	return readOpenRegularBoundedWithInfo(f, info, maxBytes)
}

func readOpenRegularBoundedWithInfo(f *os.File, info os.FileInfo, maxBytes int64) ([]byte, error) {
	if maxBytes < 0 || !info.Mode().IsRegular() {
		return nil, os.ErrInvalid
	}
	if info.Size() > maxBytes {
		return nil, fmt.Errorf("%w: %w", os.ErrInvalid, ErrFileTooLarge)
	}
	readLimit := maxBytes
	if readLimit < math.MaxInt64 {
		readLimit++
	}
	raw, err := io.ReadAll(io.LimitReader(f, readLimit))
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) > maxBytes {
		return nil, fmt.Errorf("%w: %w", os.ErrInvalid, ErrFileTooLarge)
	}
	return raw, nil
}
