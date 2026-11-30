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

const streamCopyBufferBytes = 256 * 1024

// CopyFileContext 以有界内存单遍流式复制常规文件并同时计算 SHA-256 与字节数，支持取消；
// 目标文件必须尚不存在，失败时自动清理半成品。
func CopyFileContext(ctx context.Context, sourcePath, targetPath string, perm os.FileMode) (string, int64, error) {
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
	if err := target.Chmod(perm); err != nil {
		return "", 0, err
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
	if err := target.Sync(); err != nil {
		return "", 0, err
	}
	if err := target.Close(); err != nil {
		return "", 0, err
	}
	if perm == 0o600 {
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
	if path == "" {
		return "", 0, fmt.Errorf("%w: empty file path", os.ErrInvalid)
	}
	f, _, err := OpenRegularFileNoFollow(path)
	if err != nil {
		return "", 0, err
	}
	defer func() { _ = f.Close() }()
	hash := sha256.New()
	size, err := io.Copy(hash, f)
	if err != nil {
		return "", 0, err
	}
	return hex.EncodeToString(hash.Sum(nil)), size, nil
}
