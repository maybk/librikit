package textio

import (
	"bufio"
	"context"
	"io"
	"os"
	"strings"

	"librikit/libricore"
)

// OpenReader 返回底层 UTF-8 磁盘文件的只读句柄，调用方负责关闭。
func (d *Document) OpenReader() (*os.File, error) {
	if !d.isTemp {
		if err := d.CheckSource(); err != nil {
			return nil, err
		}
	}
	f, err := os.Open(d.dataPath)
	if err != nil {
		if d.sourceInfo != nil && !d.isTemp {
			return nil, libricore.WrapError(libricore.CodeInputChanged, "indexed source cannot be opened", err)
		}
		return nil, err
	}
	if d.sourceInfo != nil && !d.isTemp {
		info, statErr := f.Stat()
		if statErr != nil || !sameSourceVersion(d.sourceInfo, info) {
			_ = f.Close()
			return nil, libricore.WrapError(libricore.CodeInputChanged, "indexed source changed", statErr)
		}
	}
	return f, nil
}

// CheckSource 检查打开时记录的源文件身份、大小和修改时间。
func (d *Document) CheckSource() error {
	if d.sourceInfo == nil {
		return nil
	}
	info, err := os.Stat(d.source.Path)
	if err != nil || !sameSourceVersion(d.sourceInfo, info) {
		return libricore.WrapError(libricore.CodeInputChanged, "indexed source changed", err)
	}
	return nil
}

func sameSourceVersion(a, b os.FileInfo) bool {
	return b != nil && b.Mode().IsRegular() && os.SameFile(a, b) &&
		a.Size() == b.Size() && a.ModTime().Equal(b.ModTime())
}

// ReadIndexedAt 严格读取已建索引的字节范围，将短读识别为索引失效。
func ReadIndexedAt(r io.ReaderAt, buf []byte, offset int64) error {
	n, err := r.ReadAt(buf, offset)
	if n != len(buf) && (err == nil || err == io.EOF) {
		return libricore.WrapError(libricore.CodeInputChanged, "indexed source returned a short read", io.ErrUnexpectedEOF)
	}
	if n == len(buf) && err == io.EOF {
		return nil
	}
	return err
}

// ReadLine 读取单行干净内容（不含 \r / \n）。
func (d *Document) ReadLine(index int) (string, error) {
	f, err := d.OpenReader()
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	return d.ReadLineAt(f, index)
}

// ReadLineAt 使用已有 ReaderAt 读取单行干净内容（不含 \r / \n）。
func (d *Document) ReadLineAt(r io.ReaderAt, index int) (string, error) {
	ln, ok := d.lines.line(index)
	if !ok {
		return "", io.ErrUnexpectedEOF
	}
	length := ln.ContentEnd - ln.Start
	if length <= 0 {
		return "", nil
	}
	buf := make([]byte, length)
	if err := ReadIndexedAt(r, buf, ln.Start); err != nil {
		return "", err
	}
	return string(buf), nil
}

// ReadRange 读取指定区间的规范化 LF 文本（最多 maxBytes 字节，在 UTF-8 字符边界安全截断）。
func (d *Document) ReadRange(r libricore.Range, maxBytes int) (text string, truncated bool, err error) {
	if r.Empty() || d.lines.count == 0 {
		return "", false, nil
	}
	f, err := d.OpenReader()
	if err != nil {
		return "", false, err
	}
	defer func() { _ = f.Close() }()

	var sb strings.Builder
	var lineBuf []byte
	for i := r.StartLine; i <= r.EndLine && i < d.lines.count; i++ {
		ln, ok := d.lines.line(i)
		if !ok {
			break
		}
		segStart := max(ln.Start, r.Start)
		segEnd := min(ln.ContentEnd, r.End)
		if segEnd > segStart {
			need := int(segEnd - segStart)
			if maxBytes > 0 && sb.Len()+need > maxBytes {
				remain := maxBytes - sb.Len()
				if remain > 0 {
					chunk := make([]byte, remain)
					if readErr := ReadIndexedAt(f, chunk, segStart); readErr != nil {
						return "", false, readErr
					}
					cut := trailingIncompleteUTF8(chunk)
					sb.Write(chunk[:len(chunk)-cut])
				}
				return sb.String(), true, nil
			}
			if cap(lineBuf) < need {
				lineBuf = make([]byte, need)
			} else {
				lineBuf = lineBuf[:need]
			}
			if readErr := ReadIndexedAt(f, lineBuf, segStart); readErr != nil {
				return "", false, readErr
			}
			sb.Write(lineBuf)
		}
		if (ln.HasLF || ln.HasCR) && r.End >= ln.End {
			if maxBytes > 0 && sb.Len()+1 > maxBytes {
				return sb.String(), true, nil
			}
			sb.WriteByte('\n')
		}
	}
	return sb.String(), false, nil
}

// CopyRange 流式拷贝指定区间到目标写入器，自动转换换行符（LF 或 CRLF），保持有界内存。
func (d *Document) CopyRange(ctx context.Context, w io.Writer, r libricore.Range, lineEnding string) (int64, error) {
	if r.Empty() || d.lines.count == 0 {
		return 0, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	f, err := d.OpenReader()
	if err != nil {
		return 0, err
	}
	defer func() { _ = f.Close() }()

	eol := []byte("\n")
	if strings.EqualFold(lineEnding, libricore.LineEndingCRLF) {
		eol = []byte("\r\n")
	}

	bw := bufio.NewWriterSize(w, 64*1024)
	var written int64
	buf := make([]byte, 64*1024)

	for i := r.StartLine; i <= r.EndLine && i < d.lines.count; i++ {
		if (i-r.StartLine)%4096 == 0 {
			if err := ctx.Err(); err != nil {
				return written, libricore.WrapError(libricore.CodeCanceled, "copy range canceled", err)
			}
		}
		ln, ok := d.lines.line(i)
		if !ok {
			break
		}
		segStart := max(ln.Start, r.Start)
		segEnd := min(ln.ContentEnd, r.End)
		for pos := segStart; pos < segEnd; {
			step := int(min(int64(len(buf)), segEnd-pos))
			if readErr := ReadIndexedAt(f, buf[:step], pos); readErr != nil {
				return written, readErr
			}
			nw, writeErr := bw.Write(buf[:step])
			written += int64(nw)
			if writeErr != nil {
				return written, writeErr
			}
			pos += int64(step)
		}
		if (ln.HasLF || ln.HasCR) && r.End >= ln.End {
			nw, writeErr := bw.Write(eol)
			written += int64(nw)
			if writeErr != nil {
				return written, writeErr
			}
		}
	}
	if err := bw.Flush(); err != nil {
		return written, err
	}
	return written, nil
}
