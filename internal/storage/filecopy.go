package storage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

const (
	streamCopyBufferBytes    = 256 * 1024
	kernelCopyChunkSizeBytes = 4 * 1024 * 1024
)

// CopyFileContext 以有界内存单遍流式复制常规文件并同时计算 SHA-256 与字节数，支持取消；
// 目标文件必须尚不存在，落盘后执行 Sync 与私有权限收紧，失败时自动清理半成品。
func CopyFileContext(ctx context.Context, sourcePath, targetPath string, perm os.FileMode) (string, int64, error) {
	return copyFileContext(ctx, sourcePath, targetPath, perm, true)
}

// CopyFileStagedContext 专用于已受 RestrictPrivateDir 保护且将整体原子发布的暂存目录内部：
// 流式复制并计算 SHA-256 与字节数，省略逐文件 Sync 与逐文件 ACL 重写，避免 Windows 批量导入/清洗触发盘锁与杀软风暴。
func CopyFileStagedContext(ctx context.Context, sourcePath, targetPath string, perm os.FileMode) (string, int64, error) {
	return copyFileContext(ctx, sourcePath, targetPath, perm, false)
}

// LinkOrCopyStagedContext 在受保护暂存目录内优先以同卷硬链接零拷贝复用未改动常规文件；
// 跨卷或文件系统不支持硬链接时自动回退为 CopyFileStagedContext。
func LinkOrCopyStagedContext(ctx context.Context, sourcePath, targetPath string, perm os.FileMode) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	info, err := os.Lstat(sourcePath)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return fmt.Errorf("%w: source is not a regular file", os.ErrInvalid)
	}
	if err := os.MkdirAll(filepath.Dir(targetPath), 0o700); err != nil {
		return err
	}
	if err := os.Link(sourcePath, targetPath); err == nil {
		return nil
	}
	return copyFileStagedNoHash(ctx, sourcePath, targetPath, perm)
}

// copyFileStagedNoHash 作为跨卷硬链接回退：使用 4 MiB 分块 io.CopyN，
// 在 Linux 上直接触发内核 copy_file_range(2) 与 Btrfs/XFS reflink 零拷贝，同时保留取消响应且跳过无谓哈希计算。
func copyFileStagedNoHash(ctx context.Context, sourcePath, targetPath string, perm os.FileMode) error {
	source, info, err := OpenRegularFileNoFollow(sourcePath)
	if err != nil {
		return err
	}
	defer func() { _ = source.Close() }()
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%w: source is not a regular file", os.ErrInvalid)
	}
	target, err := os.OpenFile(targetPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
	if err != nil {
		return err
	}
	remove := true
	defer func() {
		_ = target.Close()
		if remove {
			_ = os.Remove(targetPath)
		}
	}()

	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		_, copyErr := io.CopyN(target, source, kernelCopyChunkSizeBytes)
		if errors.Is(copyErr, io.EOF) {
			break
		}
		if copyErr != nil {
			return copyErr
		}
	}
	if err := target.Close(); err != nil {
		return err
	}
	remove = false
	return nil
}

func copyFileContext(ctx context.Context, sourcePath, targetPath string, perm os.FileMode, syncAndRestrict bool) (string, int64, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return "", 0, err
	}
	source, info, err := OpenRegularFileNoFollow(sourcePath)
	if err != nil {
		return "", 0, err
	}
	defer func() { _ = source.Close() }()
	if !info.Mode().IsRegular() {
		return "", 0, fmt.Errorf("%w: source is not a regular file", os.ErrInvalid)
	}
	if err := os.MkdirAll(filepath.Dir(targetPath), 0o700); err != nil {
		return "", 0, err
	}

	target, err := os.OpenFile(targetPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
	if err != nil {
		return "", 0, err
	}
	remove := true
	defer func() {
		_ = target.Close()
		if remove {
			_ = os.Remove(targetPath)
		}
	}()
	if syncAndRestrict {
		if err := target.Chmod(perm); err != nil {
			return "", 0, err
		}
	}

	hash := sha256.New()
	buf := make([]byte, streamCopyBufferBytes)
	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return "", 0, err
		}
		n, readErr := source.Read(buf)
		if n > 0 {
			if _, wErr := target.Write(buf[:n]); wErr != nil {
				return "", 0, wErr
			}
			_, _ = hash.Write(buf[:n])
			total += int64(n)
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			return "", 0, readErr
		}
	}
	if syncAndRestrict {
		if err := target.Sync(); err != nil {
			return "", 0, err
		}
	}
	if err := target.Close(); err != nil {
		return "", 0, err
	}
	if syncAndRestrict && perm == 0o600 {
		if err := RestrictPrivateFile(targetPath); err != nil {
			return "", 0, err
		}
	}
	remove = false
	return hex.EncodeToString(hash.Sum(nil)), total, nil
}

// SHA256Hex 返回字节切片的小写十六进制 SHA-256 摘要。
func SHA256Hex(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}

// FileSHA256AndSize 防符号链接流式计算常规文件的 SHA-256 与字节大小。
func FileSHA256AndSize(path string) (string, int64, error) {
	return FileSHA256AndSizeContext(context.Background(), path)
}

// FileSHA256AndSizeContext 防符号链接分块流式计算常规文件的 SHA-256 与字节大小，支持上下文取消。
func FileSHA256AndSizeContext(ctx context.Context, path string) (string, int64, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return "", 0, err
	}
	if path == "" {
		return "", 0, fmt.Errorf("%w: empty file path", os.ErrInvalid)
	}
	f, _, err := OpenRegularFileNoFollow(path)
	if err != nil {
		return "", 0, err
	}
	defer func() { _ = f.Close() }()

	hash := sha256.New()
	buf := make([]byte, streamCopyBufferBytes)
	var size int64
	for {
		if err := ctx.Err(); err != nil {
			return "", 0, err
		}
		n, readErr := f.Read(buf)
		if n > 0 {
			_, _ = hash.Write(buf[:n])
			size += int64(n)
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
		if readErr != nil {
			return "", 0, readErr
		}
	}
	return hex.EncodeToString(hash.Sum(nil)), size, nil
}
