package textio

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
	"uuid"

	"golang.org/x/text/transform"

	"librikit/libricore"
)

// transcodeToCache 将非 UTF-8 源文件一次性流式解码并规范化换行为 LF 写入缓存，同时单遍建立行索引。
func transcodeToCache(ctx context.Context, src *os.File, skipBytes int64, dec transform.Transformer, cacheDir string, maxLines int) (string, lineIndex, error) {
	if _, err := src.Seek(skipBytes, io.SeekStart); err != nil {
		return "", lineIndex{}, libricore.WrapError(libricore.CodeTextIODecodeFailed, "seek source failed", err)
	}
	if strings.TrimSpace(cacheDir) == "" {
		cacheDir = os.TempDir()
	}
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		return "", lineIndex{}, libricore.WrapError(libricore.CodeTextIODecodeFailed, "prepare cache dir failed", err)
	}

	cachePath := filepath.Join(cacheDir, uuid.NewV7().String()+".transcode.txt")
	dst, err := os.OpenFile(cachePath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", lineIndex{}, libricore.WrapError(libricore.CodeTextIODecodeFailed, "create cache file failed", err)
	}
	cleanup := func() {
		_ = dst.Close()
		_ = os.Remove(cachePath)
	}

	bw := bufio.NewWriterSize(dst, 64*1024)
	tr := transform.NewReader(bufio.NewReaderSize(src, 64*1024), dec)

	idx := newLineIndex()
	readBuf := make([]byte, 64*1024)
	var lineBuf []byte
	var outOffset int64
	lineStart := int64(0)
	pendingCR := false
	continuation := false
	chunks := 0

	writeLine := func(withLF bool) error {
		if len(lineBuf) > 0 {
			if _, wErr := bw.Write(lineBuf); wErr != nil {
				return wErr
			}
		}
		if withLF {
			if err := bw.WriteByte('\n'); err != nil {
				return err
			}
		}
		entry, runes := makeLineEntry(lineStart, lineBuf, false, withLF, continuation)
		idx.append(entry)
		idx.totalRunes += runes
		outOffset += int64(len(lineBuf))
		if withLF {
			outOffset++
		}
		lineStart = outOffset
		lineBuf = lineBuf[:0]
		continuation = false
		return nil
	}

	flushLong := func() error {
		cut := trailingIncompleteUTF8(lineBuf)
		splitAt := len(lineBuf) - cut
		if splitAt <= 0 {
			return nil
		}
		part := lineBuf[:splitAt]
		if _, wErr := bw.Write(part); wErr != nil {
			return wErr
		}
		entry, runes := makeLineEntry(lineStart, part, false, false, continuation)
		idx.append(entry)
		idx.totalRunes += runes
		outOffset += int64(splitAt)
		lineStart = outOffset
		copy(lineBuf, lineBuf[splitAt:])
		lineBuf = lineBuf[:cut]
		continuation = true
		return nil
	}

	for {
		chunks++
		if chunks%64 == 0 {
			if err := ctx.Err(); err != nil {
				cleanup()
				return "", lineIndex{}, libricore.WrapError(libricore.CodeCanceled, "transcode canceled", err)
			}
		}
		n, readErr := tr.Read(readBuf)
		for i := range n {
			b := readBuf[i]
			if pendingCR {
				pendingCR = false
				if b == '\n' {
					if wErr := writeLine(true); wErr != nil {
						cleanup()
						return "", lineIndex{}, libricore.WrapError(libricore.CodeTextIODecodeFailed, "write transcoded line failed", wErr)
					}
					continue
				}
				if wErr := writeLine(true); wErr != nil {
					cleanup()
					return "", lineIndex{}, libricore.WrapError(libricore.CodeTextIODecodeFailed, "write transcoded line failed", wErr)
				}
			}
			if b == '\r' {
				pendingCR = true
				continue
			}
			if b == '\n' {
				if wErr := writeLine(true); wErr != nil {
					cleanup()
					return "", lineIndex{}, libricore.WrapError(libricore.CodeTextIODecodeFailed, "write transcoded line failed", wErr)
				}
				continue
			}
			lineBuf = append(lineBuf, b)
			if len(lineBuf) >= maxLogicalLineBytes {
				if wErr := flushLong(); wErr != nil {
					cleanup()
					return "", lineIndex{}, libricore.WrapError(libricore.CodeTextIODecodeFailed, "write transcoded long line failed", wErr)
				}
			}
		}
		if sizeErr := validateIndexSize(idx.count, maxLines); sizeErr != nil {
			cleanup()
			return "", lineIndex{}, sizeErr
		}
		if errors.Is(readErr, io.EOF) {
			if pendingCR {
				if wErr := writeLine(true); wErr != nil {
					cleanup()
					return "", lineIndex{}, libricore.WrapError(libricore.CodeTextIODecodeFailed, "flush trailing CR failed", wErr)
				}
			} else if len(lineBuf) > 0 {
				if !utf8.Valid(lineBuf) {
					lineBuf = []byte(strings.ToValidUTF8(string(lineBuf), "\uFFFD"))
				}
				if wErr := writeLine(false); wErr != nil {
					cleanup()
					return "", lineIndex{}, libricore.WrapError(libricore.CodeTextIODecodeFailed, "flush last line failed", wErr)
				}
			}
			if sizeErr := validateIndexSize(idx.count, maxLines); sizeErr != nil {
				cleanup()
				return "", lineIndex{}, sizeErr
			}
			break
		}
		if readErr != nil {
			cleanup()
			return "", lineIndex{}, libricore.WrapError(libricore.CodeTextIODecodeFailed, "decode source failed", readErr)
		}
	}

	if err := bw.Flush(); err != nil {
		cleanup()
		return "", lineIndex{}, libricore.WrapError(libricore.CodeTextIODecodeFailed, "flush cache failed", err)
	}
	if err := dst.Close(); err != nil {
		_ = os.Remove(cachePath)
		return "", lineIndex{}, libricore.WrapError(libricore.CodeTextIODecodeFailed, "close cache failed", err)
	}
	return cachePath, idx, nil
}
