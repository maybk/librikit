package storage

import (
	"bytes"
	"errors"
	"io"
	"io/fs"
	"os"
	"strings"

	"librikit/internal/redact"
)

const (
	defaultTailBytes int64 = 64 * 1024
	omittedMarker          = "... (earlier log lines omitted)"
)

// logTail 是日志文件尾部的脱敏内容。
type logTail struct {
	Content   string
	Exists    bool
	Truncated bool
}

func tailFileInternal(path string, maxBytes int64) (logTail, os.FileInfo, int64, error) {
	if maxBytes <= 0 {
		maxBytes = defaultTailBytes
	}
	f, info, err := OpenRegularFileNoFollow(path)
	if errors.Is(err, fs.ErrNotExist) {
		return logTail{}, nil, 0, nil
	}
	if err != nil {
		return logTail{}, nil, 0, err
	}
	defer f.Close()
	var start int64
	truncated := false
	if info.Size() > maxBytes {
		start = info.Size() - maxBytes
		truncated = true
	}
	if _, err := f.Seek(start, io.SeekStart); err != nil {
		return logTail{}, nil, 0, err
	}
	// Limit read to bound memory even if another writer appends concurrently during ReadAll.
	readLimit := maxBytes + 4096
	data, err := io.ReadAll(io.LimitReader(f, readLimit+1))
	if err != nil {
		return logTail{}, nil, 0, err
	}
	if int64(len(data)) > readLimit {
		// File grew past the budget while being read: drop trailing partial fragment and flag truncation.
		data = data[:readLimit]
		if nl := bytes.LastIndexByte(data, '\n'); nl >= 0 {
			data = data[:nl]
		}
		truncated = true
	}
	if start > 0 {
		if nl := bytes.IndexByte(data, '\n'); nl >= 0 {
			data = data[nl+1:]
		} else {
			// 超长单行从中间截断时已丢失行首键名前缀，丢弃残片以防泄露超长凭据尾部。
			data = nil
		}
	}
	readBytes := int64(len(data))
	content := strings.TrimRight(redact.UserPaths(redact.Text(string(data))), "\n")
	if truncated {
		if content == "" {
			content = omittedMarker
		} else {
			content = omittedMarker + "\n" + content
		}
	}
	return logTail{Content: content, Exists: true, Truncated: truncated}, info, readBytes, nil
}

// ReadRecentLinesMerged 读取日志文件末尾最多 maxLines 行（已脱敏，总字节受 maxBytes 共同约束）；
// 当当前活动文件行数不足且存在 .1 轮转备份时，自动向前拼接历史行（通过 SameFile 避免并发轮转重复），
// 若更早的 .2 轮转备份存在或发生裁剪，首行保留省略标记。
func ReadRecentLinesMerged(path string, maxLines int, maxBytes int64) ([]string, error) {
	if maxLines <= 0 {
		maxLines = 200
	}
	if maxBytes <= 0 {
		maxBytes = defaultTailBytes * 2
	}
	primary, primaryInfo, primaryBytes, err := tailFileInternal(path, maxBytes)
	if err != nil {
		return nil, err
	}
	lines, truncated := extractLogLines(primary)
	remainingBytes := maxBytes - primaryBytes
	if len(lines) < maxLines && !truncated && remainingBytes > 0 {
		backup, backupInfo, _, bErr := tailFileInternal(path+".1", remainingBytes)
		if bErr == nil && backup.Exists && (primaryInfo == nil || backupInfo == nil || !os.SameFile(primaryInfo, backupInfo)) {
			prevLines, prevTruncated := extractLogLines(backup)
			lines = append(prevLines, lines...)
			if prevTruncated {
				truncated = true
			}
			// If older rotated backups (.2) exist and we consumed .1 without truncation, mark omitted.
			if !truncated {
				if info2, err2 := os.Lstat(path + ".2"); err2 == nil && info2.Mode().IsRegular() && info2.Size() > 0 {
					truncated = true
				}
			}
		}
	} else if !truncated && remainingBytes <= 0 {
		if info1, err1 := os.Lstat(path + ".1"); err1 == nil && info1.Mode().IsRegular() && info1.Size() > 0 {
			truncated = true
		}
	}
	if len(lines) == 0 {
		if truncated {
			return []string{omittedMarker}, nil
		}
		return []string{}, nil
	}
	if len(lines) > maxLines {
		lines = lines[len(lines)-maxLines:]
		truncated = true
	}
	if truncated {
		// 保持省略标记始终在首行可见，且总日志内容行仍最多 maxLines。
		out := make([]string, 0, len(lines)+1)
		out = append(out, omittedMarker)
		out = append(out, lines...)
		return out, nil
	}
	return lines, nil
}

func extractLogLines(tail logTail) ([]string, bool) {
	if !tail.Exists || strings.TrimSpace(tail.Content) == "" {
		return nil, tail.Truncated
	}
	rawLines := strings.Split(tail.Content, "\n")
	lines := make([]string, 0, len(rawLines))
	for _, line := range rawLines {
		trimmed := strings.TrimRight(line, "\r")
		if trimmed == "" || trimmed == omittedMarker {
			continue
		}
		lines = append(lines, trimmed)
	}
	return lines, tail.Truncated
}
