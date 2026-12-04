package library

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"hash"
	"os"
	"path/filepath"
	"unicode/utf8"

	"librikit/internal/apperr"
	"librikit/internal/storage"
	"librikit/libricore"
	"librikit/libricore/textio"
)

const stagedWriteBufferBytes = 64 * 1024

var stagedLF = []byte{'\n'}

func originalFileNameForFormat(format libricore.Format) string {
	if format == libricore.FormatMarkdown {
		return "original.md"
	}
	return "original.txt"
}

// bookStage 管理受管书籍目录的临时暂存与原子发布/替换事务。
type bookStage struct {
	rootDir   string
	dir       string
	published bool
}

func (m *Manager) newBookStage(prefix string) (*bookStage, error) {
	if err := storage.EnsureTmpDir(m.rootDir, m.stagingDir); err != nil {
		return nil, apperr.Wrap(apperr.CodeInternal, "prepare book staging root", err)
	}
	dir, err := os.MkdirTemp(m.stagingDir, prefix)
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeInternal, "create book staging directory", err)
	}
	// 对暂存根目录设置一次可继承私有权限（Unix 0700 / Windows Protected DACL），
	// 使内部新建的数千个章节文件天然私有，避免批量导入与清洗时逐文件调用 SetSecurityInfo。
	if err := storage.RestrictPrivateDir(dir); err != nil {
		_ = storage.RemoveAllWithRetry(dir)
		return nil, apperr.Wrap(apperr.CodeInternal, "restrict book staging directory", err)
	}
	if err := ensureBookSubdirs(dir); err != nil {
		_ = storage.RemoveAllWithRetry(dir)
		return nil, apperr.Wrap(apperr.CodeInternal, "prepare book staging subdirectories", err)
	}
	return &bookStage{rootDir: m.rootDir, dir: dir}, nil
}

func ensureBookSubdirs(dir string) error {
	for _, sub := range []string{rawDirName, chaptersDirName} {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o700); err != nil {
			return err
		}
	}
	return nil
}

func (s *bookStage) cleanup() {
	if s != nil && !s.published && s.dir != "" {
		_ = storage.RemoveAllWithRetry(s.dir)
	}
}

func (s *bookStage) path(elems ...string) string {
	parts := make([]string, 0, len(elems)+1)
	parts = append(parts, s.dir)
	parts = append(parts, elems...)
	return filepath.Join(parts...)
}

func (s *bookStage) writeMetadata(manifest BookManifest, outline BookOutline) error {
	if err := writeJSONPrivate(filepath.Join(s.dir, outlineFileName), outline); err != nil {
		return apperr.Wrap(apperr.CodeInternal, "write book outline", err)
	}
	if err := writeJSONPrivate(filepath.Join(s.dir, manifestFileName), manifest); err != nil {
		return apperr.Wrap(apperr.CodeInternal, "write book manifest", err)
	}
	return nil
}

func (s *bookStage) publishNew(targetDir string) error {
	if err := storage.EnsureManagedDir(s.rootDir, filepath.Dir(targetDir)); err != nil {
		return apperr.Wrap(apperr.CodeInternal, "prepare books directory", err)
	}
	if err := storage.RenameWithRetry(s.dir, targetDir); err != nil {
		return apperr.Wrap(apperr.CodeInternal, "publish book directory", err)
	}
	_ = storage.SyncDir(filepath.Dir(targetDir))
	_ = storage.SyncDir(filepath.Dir(s.dir))
	s.published = true
	return nil
}

func (s *bookStage) replaceExisting(targetDir, journalsDir string) error {
	if err := storage.EnsureManagedDir(s.rootDir, journalsDir); err != nil {
		return apperr.Wrap(apperr.CodeInternal, "prepare journals directory", err)
	}
	tx, err := storage.NewDirectoryReplacement(s.dir, targetDir, journalsDir)
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "prepare book directory replacement", err)
	}
	if err := tx.Commit(); err != nil {
		return apperr.Wrap(apperr.CodeInternal, "commit book directory replacement", err)
	}
	s.published = true
	return nil
}

// writeStagedLines 将规范化后的章节行直接流式写入受保护暂存目录中的目标文件，
// 同时计算 SHA-256、字节数与非换行字数，避免中间字符串拼接、逐章临时文件与逐章 fsync。
func writeStagedLines(path string, lines []string, bw *bufio.Writer) (shaHex string, nBytes int64, bodyRunes int, err error) {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", 0, 0, err
	}
	remove := true
	defer func() {
		_ = f.Close()
		if remove {
			_ = os.Remove(path)
		}
	}()

	bw.Reset(f)
	hash := sha256.New()
	for i, line := range lines {
		if i > 0 {
			if err := bw.WriteByte('\n'); err != nil {
				return "", 0, 0, err
			}
			_, _ = hash.Write(stagedLF)
			nBytes++
		}
		if len(line) > 0 {
			if _, err := bw.WriteString(line); err != nil {
				return "", 0, 0, err
			}
			_, _ = hash.Write([]byte(line))
			nBytes += int64(len(line))
			bodyRunes += countNonNewlineRunes(line)
		}
	}
	if err := bw.Flush(); err != nil {
		return "", 0, 0, err
	}
	if err := f.Close(); err != nil {
		return "", 0, 0, err
	}
	remove = false
	return hex.EncodeToString(hash.Sum(nil)), nBytes, bodyRunes, nil
}

func countNonNewlineRunesBytes(b []byte) int {
	n := 0
	for len(b) > 0 {
		r, size := utf8.DecodeRune(b)
		if r != '\n' && r != '\r' {
			n++
		}
		b = b[size:]
	}
	return n
}

// streamExtractChapterFile 直接从顺序缓冲读取器流式写入单章文件，避免逐行 ReadAt、整章堆拼接与逐章 fsync/ACL。
func streamExtractChapterFile(
	ctx context.Context,
	sr *textio.SequentialReader,
	bw *bufio.Writer,
	h hash.Hash,
	scratch []byte,
	chPath string,
	bodyStartLine, endLine int,
	hasTitleLine bool,
	titleLine int,
) (lines int, bytes int64, runes int, shaHex string, nextScratch []byte, err error) {
	f, err := os.OpenFile(chPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return 0, 0, 0, "", scratch, apperr.Wrap(apperr.CodeInternal, "create extracted chapter", err)
	}
	remove := true
	defer func() {
		_ = f.Close()
		if remove {
			_ = os.Remove(chPath)
		}
	}()

	bw.Reset(f)
	h.Reset()
	for ln := bodyStartLine; ln <= endLine; ln++ {
		if (ln-bodyStartLine)%4096 == 0 && ctx.Err() != nil {
			return 0, 0, 0, "", scratch, libricore.WrapError(libricore.CodeCanceled, "chapter extraction canceled", ctx.Err())
		}
		if hasTitleLine && ln == titleLine {
			continue
		}
		var readErr error
		scratch, readErr = sr.ReadLineBytes(ln, scratch)
		if readErr != nil {
			return 0, 0, 0, "", scratch, readErr
		}
		if lines > 0 {
			if wErr := bw.WriteByte('\n'); wErr != nil {
				return 0, 0, 0, "", scratch, apperr.Wrap(apperr.CodeInternal, "write extracted chapter", wErr)
			}
			_, _ = h.Write(stagedLF)
			bytes++
		}
		if len(scratch) > 0 {
			if _, wErr := bw.Write(scratch); wErr != nil {
				return 0, 0, 0, "", scratch, apperr.Wrap(apperr.CodeInternal, "write extracted chapter", wErr)
			}
			_, _ = h.Write(scratch)
			bytes += int64(len(scratch))
			runes += countNonNewlineRunesBytes(scratch)
		}
		lines++
	}
	if err := bw.Flush(); err != nil {
		return 0, 0, 0, "", scratch, apperr.Wrap(apperr.CodeInternal, "flush extracted chapter", err)
	}
	if err := f.Close(); err != nil {
		return 0, 0, 0, "", scratch, apperr.Wrap(apperr.CodeInternal, "close extracted chapter", err)
	}
	remove = false
	return lines, bytes, runes, hex.EncodeToString(h.Sum(nil)), scratch, nil
}
