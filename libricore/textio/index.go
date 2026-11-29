package textio

import (
	"context"
	"io"
	"math"
	"unicode"
	"unicode/utf8"

	"librikit/libricore"
)

const (
	lineChunkSize       = 4096
	maxLogicalLineBytes = 64 * 1024
)

const (
	flagBlank        uint16 = 1 << 0
	flagHasLF        uint16 = 1 << 1
	flagHasCR        uint16 = 1 << 2
	flagContinuation uint16 = 1 << 3
)

// lineEntry 以紧凑 16 字节描述底层文档的一条逻辑行。
type lineEntry struct {
	start      int64
	contentLen uint32
	trimLen    uint16
	flags      uint16
}

// Line 对外暴露单行的源字节位置、首部空白偏移与行尾标志。
type Line struct {
	Index        int
	Start        int64
	TrimStart    int64
	ContentEnd   int64
	End          int64 // 底层文件中的行结束字节偏移（含原始换行符）
	Blank        bool
	HasCR        bool
	HasLF        bool
	Continuation bool // 是否为超长单行拆分产生的续行段
}

// NormalizedLen 返回该行规范化为 LF（不含 \r）后的字节长度。
func (l Line) NormalizedLen() int64 {
	n := l.ContentEnd - l.Start
	if l.HasLF || l.HasCR {
		n++
	}
	return n
}

type lineIndex struct {
	chunks         [][]lineEntry
	count          int
	firstNonBlank  int
	lastNonBlank   int
	totalRunes     int
	normalizedSize int64
}

func newLineIndex() lineIndex {
	return lineIndex{
		firstNonBlank: -1,
		lastNonBlank:  -1,
	}
}

func (idx *lineIndex) append(e lineEntry) {
	last := len(idx.chunks) - 1
	if last < 0 || len(idx.chunks[last]) == lineChunkSize {
		idx.chunks = append(idx.chunks, make([]lineEntry, 0, lineChunkSize))
		last++
	}
	lineNo := idx.count
	idx.chunks[last] = append(idx.chunks[last], e)
	idx.count++
	idx.normalizedSize += int64(e.contentLen)
	if e.flags&(flagHasLF|flagHasCR) != 0 {
		idx.normalizedSize++
	}
	if e.flags&flagBlank == 0 {
		if idx.firstNonBlank < 0 {
			idx.firstNonBlank = lineNo
		}
		idx.lastNonBlank = lineNo
	}
}

func (idx *lineIndex) line(i int) (Line, bool) {
	if i < 0 || i >= idx.count {
		return Line{}, false
	}
	e := idx.chunks[i/lineChunkSize][i%lineChunkSize]
	contentEnd := e.start + int64(e.contentLen)
	end := contentEnd
	hasCR := e.flags&flagHasCR != 0
	hasLF := e.flags&flagHasLF != 0
	if hasCR {
		end++
	}
	if hasLF {
		end++
	}
	trimStart := min(e.start+int64(e.trimLen), contentEnd)
	return Line{
		Index:        i,
		Start:        e.start,
		TrimStart:    trimStart,
		ContentEnd:   contentEnd,
		End:          end,
		Blank:        e.flags&flagBlank != 0,
		HasCR:        hasCR,
		HasLF:        hasLF,
		Continuation: e.flags&flagContinuation != 0,
	}, true
}

func normalizeMaxLines(limit int) int {
	if limit <= 0 {
		return DefaultMaxIndexedLines
	}
	return min(limit, DefaultMaxIndexedLines)
}

func validateIndexSize(indexed, limit int) error {
	if indexed > limit {
		return libricore.NewError(libricore.CodeInputTooLarge, "input exceeds indexed line limit")
	}
	return nil
}

// buildUTF8IndexInPlace 在单遍流式读取中同时完成严格 UTF-8 校验与原地行索引构建。
// 若遇到非法 UTF-8 字节返回 validUTF8=false，调用方随即切到非 UTF-8 探测与转码路径。
func buildUTF8IndexInPlace(ctx context.Context, r io.Reader, startOffset int64, maxLines int) (lineIndex, bool, error) {
	idx := newLineIndex()
	buf := make([]byte, 64*1024)
	var lineBuf []byte
	lineStart := startOffset
	offset := startOffset
	pendingCR := false
	continuation := false
	chunks := 0

	emitLine := func(hasCR, hasLF bool) bool {
		if !utf8.Valid(lineBuf) {
			return false
		}
		entry, runes := makeLineEntry(lineStart, lineBuf, hasCR, hasLF, continuation)
		idx.append(entry)
		idx.totalRunes += runes
		lineBuf = lineBuf[:0]
		continuation = false
		return true
	}

	flushLongLine := func() bool {
		// 仅保留末尾可能不完整的 UTF-8 序列（最多 3 字节），其余在字符边界切出逻辑行。
		cut := trailingIncompleteUTF8(lineBuf)
		splitAt := len(lineBuf) - cut
		if splitAt <= 0 {
			return true
		}
		part := lineBuf[:splitAt]
		if !utf8.Valid(part) {
			return false
		}
		entry, runes := makeLineEntry(lineStart, part, false, false, continuation)
		idx.append(entry)
		idx.totalRunes += runes
		lineStart += int64(splitAt)
		copy(lineBuf, lineBuf[splitAt:])
		lineBuf = lineBuf[:cut]
		continuation = true
		return true
	}

	for {
		chunks++
		if chunks%64 == 0 {
			if err := ctx.Err(); err != nil {
				return lineIndex{}, false, libricore.WrapError(libricore.CodeCanceled, "indexing canceled", err)
			}
		}
		n, err := r.Read(buf)
		for i := range n {
			b := buf[i]
			if pendingCR {
				pendingCR = false
				if b == '\n' {
					if !emitLine(true, true) {
						return lineIndex{}, false, nil
					}
					offset++
					lineStart = offset
					continue
				}
				// 单独 \r 换行（旧 Mac 风格）。
				if !emitLine(true, false) {
					return lineIndex{}, false, nil
				}
				lineStart = offset
			}
			if b == '\r' {
				pendingCR = true
				offset++
				continue
			}
			if b == '\n' {
				if !emitLine(false, true) {
					return lineIndex{}, false, nil
				}
				offset++
				lineStart = offset
				continue
			}
			lineBuf = append(lineBuf, b)
			offset++
			if len(lineBuf) >= maxLogicalLineBytes {
				if !flushLongLine() {
					return lineIndex{}, false, nil
				}
			}
		}
		if sizeErr := validateIndexSize(idx.count, maxLines); sizeErr != nil {
			return lineIndex{}, false, sizeErr
		}
		if err == io.EOF {
			if pendingCR {
				if !emitLine(true, false) {
					return lineIndex{}, false, nil
				}
			} else if len(lineBuf) > 0 {
				if !emitLine(false, false) {
					return lineIndex{}, false, nil
				}
			}
			if sizeErr := validateIndexSize(idx.count, maxLines); sizeErr != nil {
				return lineIndex{}, false, sizeErr
			}
			return idx, true, nil
		}
		if err != nil {
			return lineIndex{}, false, err
		}
	}
}

func makeLineEntry(start int64, content []byte, hasCR, hasLF, continuation bool) (lineEntry, int) {
	var flags uint16
	if hasCR {
		flags |= flagHasCR
	}
	if hasLF {
		flags |= flagHasLF
	}
	if continuation {
		flags |= flagContinuation
	}

	trimOffset := len(content)
	blank := true
	runes := 0
	for i := 0; i < len(content); {
		r, size := utf8.DecodeRune(content[i:])
		if !unicode.IsSpace(r) {
			if blank {
				blank = false
				trimOffset = i
			}
			runes++
		}
		i += size
	}
	if blank || trimOffset > math.MaxUint16 {
		flags |= flagBlank
		trimOffset = 0
	}
	clen := min(len(content), math.MaxUint32)
	return lineEntry{
		start:      start,
		contentLen: uint32(clen), // #nosec G115 -- clen bounded by maxLogicalLineBytes <= MaxUint32
		trimLen:    uint16(trimOffset),
		flags:      flags,
	}, runes
}
