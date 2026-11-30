package split

import (
	"context"
	"io"
	"unicode/utf8"

	"librikit/libricore"
	"librikit/libricore/textio"
)

type sizedChunk struct {
	ranges []libricore.Range
	bytes  int64
}

// partitionRanges 跨多个升序区间连续累计目标字节上限切分，保证用户排除中间章节后不产生碎片切分点。
func partitionRanges(
	ctx context.Context,
	sizer *byteSizer,
	sources []libricore.Range,
	maxBytes int64,
) ([]sizedChunk, error) {
	if maxBytes <= 0 {
		return nil, libricore.NewError(libricore.CodeRecipeInvalid, "maxBytes must be > 0")
	}
	if sizer.doc == nil {
		return nil, ErrDocumentRequired
	}

	budget := maxBytes - sizer.bomLen
	if budget <= 0 {
		budget = maxBytes
	}

	var (
		chunks    []sizedChunk
		curRanges []libricore.Range
		curBytes  int64
	)
	flush := func() {
		if len(curRanges) == 0 {
			return
		}
		chunks = append(chunks, sizedChunk{
			ranges: curRanges,
			bytes:  curBytes + sizer.bomLen,
		})
		curRanges = nil
		curBytes = 0
	}

	for _, source := range sources {
		if source.Empty() {
			continue
		}
		curLine := source.StartLine
		curStart := source.Start
		for curLine <= source.EndLine && curStart < source.End {
			if err := ctx.Err(); err != nil {
				return nil, libricore.WrapError(libricore.CodeCanceled, "size split canceled", err)
			}
			ln, ok := sizer.doc.Line(curLine)
			if !ok {
				break
			}
			lineStart := max(ln.Start, curStart)
			lineEnd := min(ln.End, source.End)
			if lineEnd <= lineStart {
				curLine++
				curStart = lineEnd
				continue
			}
			oneRange := libricore.Range{
				StartLine: curLine,
				EndLine:   curLine,
				Start:     lineStart,
				End:       lineEnd,
			}
			oneSize, err := sizer.rangeBytes(ctx, oneRange)
			if err != nil {
				return nil, err
			}
			if curBytes > 0 && curBytes+oneSize > budget {
				flush()
				continue
			}
			if curBytes == 0 && oneSize > budget {
				// 单行本身超过上限：按需复用文档句柄，在 UTF-8 字符边界切开（绝不截断多字节字符）。
				reader, _, err := sizer.ensureReader()
				if err != nil {
					return nil, err
				}
				splitEnd, actualSize, err := splitSingleOverlongLine(sizer, reader, ln, lineStart, lineEnd, budget)
				if err != nil {
					return nil, err
				}
				if splitEnd <= lineStart {
					break
				}
				curRanges = appendMergedRanges(curRanges, libricore.Range{
					StartLine: curLine,
					EndLine:   curLine,
					Start:     lineStart,
					End:       splitEnd,
				})
				curBytes = actualSize
				flush()
				if splitEnd >= lineEnd {
					curLine++
				}
				curStart = splitEnd
				continue
			}
			curRanges = appendMergedRanges(curRanges, oneRange)
			curBytes += oneSize
			curLine++
			curStart = lineEnd
		}
	}
	flush()
	return chunks, nil
}

// splitSingleOverlongLine 在单行内部找到不超过 budget（按目标编码）的最大合法 UTF-8 切点，至少推进 1 个 rune。
func splitSingleOverlongLine(
	sizer *byteSizer,
	reader io.ReaderAt,
	ln textio.Line,
	start, end, budget int64,
) (int64, int64, error) {
	contentEnd := min(ln.ContentEnd, end)
	if start >= contentEnd {
		// 仅剩换行符，直接完整消耗。
		return end, sizer.eolLen(), nil
	}

	if sizer.fastUTF8 {
		limit := min(start+budget, contentEnd)
		splitAt, err := safeUTF8Cut(reader, start, limit, contentEnd)
		if err != nil {
			return 0, 0, err
		}
		if splitAt <= start {
			// budget 小于单个多字节 UTF-8 字符时，至少前进一个完整 rune，避免死循环。
			splitAt, err = advanceOneRune(reader, start, contentEnd)
			if err != nil {
				return 0, 0, err
			}
		}
		size := splitAt - start
		if splitAt == contentEnd && end > contentEnd && size+sizer.eolLen() <= budget {
			return end, size + sizer.eolLen(), nil
		}
		return splitAt, size, nil
	}

	// 非 UTF-8 输出编码：复用编码器按 UTF-8 字符逐步编码累计字节直至逼近 budget。
	raw := make([]byte, contentEnd-start)
	if err := textio.ReadIndexedAt(reader, raw, start); err != nil {
		return 0, 0, err
	}
	var (
		consumed int64
		outBytes int64
	)
	for pos := 0; pos < len(raw); {
		_, rSize := utf8.DecodeRune(raw[pos:])
		stepOut, err := sizer.encodeBytes(raw[pos : pos+rSize])
		if err != nil {
			return 0, 0, err
		}
		if consumed > 0 && outBytes+stepOut > budget {
			break
		}
		consumed += int64(rSize)
		outBytes += stepOut
		pos += rSize
	}
	if consumed == 0 {
		consumed = int64(len(raw))
	}
	splitAt := start + consumed
	if splitAt == contentEnd && end > contentEnd && outBytes+sizer.eolLen() <= budget {
		return end, outBytes + sizer.eolLen(), nil
	}
	return splitAt, outBytes, nil
}

func safeUTF8Cut(reader io.ReaderAt, start, limit, maxEnd int64) (int64, error) {
	if limit >= maxEnd {
		return maxEnd, nil
	}
	pos := limit
	var b [1]byte
	for pos > start {
		if _, err := reader.ReadAt(b[:], pos); err != nil {
			return 0, err
		}
		if utf8.RuneStart(b[0]) {
			return pos, nil
		}
		pos--
	}
	return start, nil
}

func advanceOneRune(reader io.ReaderAt, start, maxEnd int64) (int64, error) {
	n := int(min(int64(utf8.UTFMax), maxEnd-start))
	buf := make([]byte, n)
	if err := textio.ReadIndexedAt(reader, buf, start); err != nil {
		return 0, err
	}
	_, size := utf8.DecodeRune(buf)
	if size <= 0 {
		size = 1
	}
	return start + int64(size), nil
}
