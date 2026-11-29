package textio

import (
	"context"
	"io"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"golang.org/x/text/encoding"

	"librikit/libricore"
)

const (
	// DefaultWindowMaxLines 是单次窗口分页预览的默认行数。
	DefaultWindowMaxLines = 400
	// MaxWindowLines 是单次窗口分页预览允许的最大行数上限。
	MaxWindowLines = 500
	// MaxWindowBytes 是单次窗口分页预览允许的最大字节上限（256 KB）。
	MaxWindowBytes = 256 * 1024
)

// WindowResult 描述按行游标分页读取的一个有界文本窗口（行号均为 0-based 闭区间）。
type WindowResult struct {
	StartLine  int    `json:"startLine"`  // 本窗口实际起始行（0-based）
	EndLine    int    `json:"endLine"`    // 本窗口实际结束行（0-based）；空窗口为 StartLine-1
	TotalLines int    `json:"totalLines"` // 请求区间内的总行数
	Text       string `json:"text"`       // 规范化 LF 文本（不含尾随多余换行，严格整行边界截断）
	HasPrev    bool   `json:"hasPrev"`    // 本窗口之前区间内是否仍有更早的行
	Truncated  bool   `json:"truncated"`  // 本窗口之后区间内是否仍有未读行
	NextLine   int    `json:"nextLine"`   // 下一窗口起始行（0-based）；无后续时为 -1
}

// HeadPreview 描述不建全文索引、不写临时缓存的文件前段快速解码预览结果。
type HeadPreview struct {
	Path       string
	Name       string
	Encoding   libricore.Encoding
	TotalLines int // 完整读取时为精确总行数；仅采样大文件前段时为 0
	Text       string
	Truncated  bool
}

// ReadWindow 在有界区间 rng 内从 fromLine 开始读取一个整行对齐的规范化文本窗口。
// 始终保证每次返回不超过 maxLines 行与 maxBytes 字节，杜绝半行截断与行号错位。
func (d *Document) ReadWindow(rng libricore.Range, fromLine, maxLines, maxBytes int) (WindowResult, error) {
	if rng.Empty() || d.lines.count == 0 {
		return WindowResult{StartLine: rng.StartLine, EndLine: rng.StartLine - 1, NextLine: -1}, nil
	}
	rangeStart := max(0, rng.StartLine)
	rangeEnd := min(d.lines.count-1, rng.EndLine)
	if rangeStart > rangeEnd {
		return WindowResult{StartLine: rangeStart, EndLine: rangeStart - 1, NextLine: -1}, nil
	}

	totalLines := rangeEnd - rangeStart + 1
	start := min(max(fromLine, rangeStart), rangeEnd)

	if maxLines <= 0 {
		maxLines = DefaultWindowMaxLines
	} else if maxLines > MaxWindowLines {
		maxLines = MaxWindowLines
	}
	if maxBytes <= 0 || maxBytes > MaxWindowBytes {
		maxBytes = MaxWindowBytes
	}

	f, err := d.OpenReader()
	if err != nil {
		return WindowResult{}, err
	}
	defer func() { _ = f.Close() }()

	var (
		sb         strings.Builder
		lineBuf    []byte
		wroteLines int
		lastLine   = start - 1
		truncated  bool
		nextLine   = -1
	)

	for i := start; i <= rangeEnd; i++ {
		if wroteLines >= maxLines {
			truncated = true
			nextLine = i
			break
		}
		ln, ok := d.lines.line(i)
		if !ok {
			break
		}
		segStart := max(ln.Start, rng.Start)
		segEnd := min(ln.ContentEnd, rng.End)
		needContent := 0
		if segEnd > segStart {
			needContent = int(segEnd - segStart)
		}
		sepBytes := 0
		if wroteLines > 0 {
			sepBytes = 1
		}

		// 已写入至少一行时严格在整行边界截断，确保前端行数组与源行号 1:1 对齐。
		if wroteLines > 0 && sb.Len()+sepBytes+needContent > maxBytes {
			truncated = true
			nextLine = i
			break
		}

		if sepBytes > 0 {
			sb.WriteByte('\n')
		}
		if needContent > 0 {
			readLen := min(needContent, maxBytes)
			if cap(lineBuf) < readLen {
				lineBuf = make([]byte, readLen)
			} else {
				lineBuf = lineBuf[:readLen]
			}
			if readErr := ReadIndexedAt(f, lineBuf, segStart); readErr != nil {
				return WindowResult{}, readErr
			}
			if readLen < needContent {
				cut := trailingIncompleteUTF8(lineBuf)
				sb.Write(lineBuf[:readLen-cut])
				lastLine = i
				truncated = i < rangeEnd
				if truncated {
					nextLine = i + 1
				}
				break
			}
			sb.Write(lineBuf)
		}
		wroteLines++
		lastLine = i
	}

	return WindowResult{
		StartLine:  start,
		EndLine:    lastLine,
		TotalLines: totalLines,
		Text:       sb.String(),
		HasPrev:    start > rangeStart,
		Truncated:  truncated,
		NextLine:   nextLine,
	}, nil
}

// PreviewHead 以有界内存（零临时缓存、零全文扫描）快速解码文件前段内容，供合并列表核对顺序与编码。
func PreviewHead(ctx context.Context, path, charsetOverride string, maxLines, maxBytes int) (HeadPreview, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if maxLines <= 0 {
		maxLines = 80
	} else if maxLines > MaxWindowLines {
		maxLines = MaxWindowLines
	}
	if maxBytes <= 0 || maxBytes > MaxWindowBytes {
		maxBytes = 16 * 1024
	}

	f, info, err := openRegularFile(path, DefaultMaxFileBytes)
	if err != nil {
		return HeadPreview{}, err
	}
	defer func() { _ = f.Close() }()

	var head [4]byte
	headN, _ := f.ReadAt(head[:], 0)
	bom, hasBOM := detectBOM(head[:headN])
	fileSize := info.Size()
	rawBudget := max(int64(sampleChunkBytes), int64(maxBytes)*4)

	var (
		encInfo libricore.Encoding
		dec     encoding.Encoding
		skipLen int64
	)

	if strings.TrimSpace(charsetOverride) != "" {
		var canon string
		dec, canon, err = DecoderFor(charsetOverride)
		if err != nil {
			return HeadPreview{}, err
		}
		hasMatchBOM := hasBOM && bom.charset == canon
		if hasMatchBOM {
			skipLen = int64(bom.length)
		}
		encInfo = libricore.Encoding{
			Charset:    canon,
			Confidence: 1,
			Method:     libricore.EncodingMethodManual,
			HasBOM:     hasMatchBOM,
		}
	} else if hasBOM && bom.charset != CharsetUTF8 {
		dec, _, err = DecoderFor(bom.charset)
		if err != nil {
			return HeadPreview{}, err
		}
		skipLen = int64(bom.length)
		encInfo = libricore.Encoding{
			Charset:    bom.charset,
			Confidence: 1,
			Method:     libricore.EncodingMethodBOM,
			HasBOM:     true,
		}
	} else {
		var utf8Skip int64
		if hasBOM && bom.charset == CharsetUTF8 {
			utf8Skip = int64(bom.length)
		}
		probe, probeAll, readErr := readBoundedPrefix(f, fileSize, utf8Skip, rawBudget)
		if readErr != nil {
			return HeadPreview{}, readErr
		}
		check := probe
		if !probeAll {
			check = probe[:len(probe)-trailingIncompleteUTF8(probe)]
		}
		if utf8.Valid(check) {
			skipLen = utf8Skip
			method := libricore.EncodingMethodUTF8
			if utf8Skip > 0 {
				method = libricore.EncodingMethodBOM
			}
			encInfo = libricore.Encoding{
				Charset:    CharsetUTF8,
				Confidence: 1,
				Method:     method,
				HasBOM:     utf8Skip > 0,
			}
		} else {
			detected, _, detErr := detectNonUTF8Sampling(ctx, f, fileSize)
			if detErr != nil {
				return HeadPreview{}, detErr
			}
			dec, _, err = DecoderFor(detected.Charset)
			if err != nil {
				return HeadPreview{}, err
			}
			encInfo = detected
		}
	}

	raw, readAll, err := readBoundedPrefix(f, fileSize, skipLen, rawBudget)
	if err != nil {
		return HeadPreview{}, err
	}

	var decoded string
	if dec == nil {
		if !readAll {
			raw = raw[:len(raw)-trailingIncompleteUTF8(raw)]
		}
		if !utf8.Valid(raw) {
			return HeadPreview{}, libricore.NewError(libricore.CodeTextIODecodeFailed, "file is not valid UTF-8", "charset", CharsetUTF8)
		}
		decoded = string(raw)
	} else {
		chunk := alignEncodedPrefix(raw, encInfo.Charset, readAll)
		outBytes, decErr := dec.NewDecoder().Bytes(chunk)
		if decErr != nil {
			return HeadPreview{}, libricore.WrapError(libricore.CodeTextIODecodeFailed, "decode preview failed", decErr)
		}
		decoded = string(outBytes)
	}

	text, totalLines, truncated := sliceHeadPreviewLines(decoded, maxLines, maxBytes, readAll)
	return HeadPreview{
		Path:       path,
		Name:       filepath.Base(path),
		Encoding:   encInfo,
		TotalLines: totalLines,
		Text:       text,
		Truncated:  truncated,
	}, nil
}

func readBoundedPrefix(r io.ReaderAt, fileSize, offset, maxRead int64) ([]byte, bool, error) {
	if offset >= fileSize {
		return nil, true, nil
	}
	remain := fileSize - offset
	readLen := min(remain, maxRead)
	buf := make([]byte, readLen)
	n, err := r.ReadAt(buf, offset)
	if err != nil && err != io.EOF {
		return nil, false, libricore.WrapError(libricore.CodeTextIODecodeFailed, "read file preview failed", err)
	}
	return buf[:n], offset+int64(n) >= fileSize, nil
}

func alignEncodedPrefix(raw []byte, charset string, readAll bool) []byte {
	if readAll || len(raw) == 0 {
		return raw
	}
	switch charset {
	case CharsetUTF16LE, CharsetUTF16BE:
		return raw[:len(raw)&^1]
	case CharsetUTF32LE, CharsetUTF32BE:
		return raw[:len(raw)&^3]
	default:
		return trimToLineBoundary(raw, false, true)
	}
}

func sliceHeadPreviewLines(decoded string, maxLines, maxBytes int, readAll bool) (string, int, bool) {
	norm := strings.ReplaceAll(strings.ReplaceAll(decoded, "\r\n", "\n"), "\r", "\n")
	norm = strings.TrimSuffix(norm, "\n")
	if norm == "" {
		return "", 0, !readAll
	}
	allLines := strings.Split(norm, "\n")
	var sb strings.Builder
	wrote := 0
	truncated := !readAll

	for _, ln := range allLines {
		if wrote >= maxLines {
			truncated = true
			break
		}
		sep := 0
		if wrote > 0 {
			sep = 1
		}
		if wrote > 0 && sb.Len()+sep+len(ln) > maxBytes {
			truncated = true
			break
		}
		if sep > 0 {
			sb.WriteByte('\n')
		}
		if len(ln) > maxBytes {
			b := []byte(ln[:maxBytes])
			b = b[:len(b)-trailingIncompleteUTF8(b)]
			sb.Write(b)
			truncated = true
			break
		}
		sb.WriteString(ln)
		wrote++
	}
	totalLines := 0
	if readAll {
		totalLines = len(allLines)
	}
	return sb.String(), totalLines, truncated
}
