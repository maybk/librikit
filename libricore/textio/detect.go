package textio

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"math"
	"os"
	"unicode"
	"unicode/utf8"

	"github.com/wlynxg/chardet"

	"librikit/libricore"
)

const (
	sampleChunkBytes      = 64 * 1024
	lowConfidenceLimit    = 0.6
	chaosReprobeThreshold = 0.04
)

var fallbackCandidateCharsets = []string{
	CharsetGB18030,
	CharsetBig5,
	CharsetShiftJIS,
	CharsetEUCKR,
}

type bomMatch struct {
	charset string
	length  int
}

// detectBOM 按最长前缀顺序匹配 BOM（UTF-32 必须在 UTF-16 之前检查）。
func detectBOM(head []byte) (bomMatch, bool) {
	switch {
	case len(head) >= 4 && head[0] == 0x00 && head[1] == 0x00 && head[2] == 0xFE && head[3] == 0xFF:
		return bomMatch{charset: CharsetUTF32BE, length: 4}, true
	case len(head) >= 4 && head[0] == 0xFF && head[1] == 0xFE && head[2] == 0x00 && head[3] == 0x00:
		return bomMatch{charset: CharsetUTF32LE, length: 4}, true
	case len(head) >= 3 && head[0] == 0xEF && head[1] == 0xBB && head[2] == 0xBF:
		return bomMatch{charset: CharsetUTF8, length: 3}, true
	case len(head) >= 2 && head[0] == 0xFF && head[1] == 0xFE:
		return bomMatch{charset: CharsetUTF16LE, length: 2}, true
	case len(head) >= 2 && head[0] == 0xFE && head[1] == 0xFF:
		return bomMatch{charset: CharsetUTF16BE, length: 2}, true
	default:
		return bomMatch{}, false
	}
}

// detectNonUTF8Sampling 对非 UTF-8 文件执行首/中/尾抽样检测 + 混乱度复核。
func detectNonUTF8Sampling(ctx context.Context, r io.ReaderAt, fileSize int64) (libricore.Encoding, []libricore.Diagnostic, error) {
	if err := ctx.Err(); err != nil {
		return libricore.Encoding{}, nil, libricore.WrapError(libricore.CodeCanceled, "encoding detection canceled", err)
	}
	slices, err := readThreeRegionSamples(r, fileSize)
	if err != nil {
		return libricore.Encoding{}, nil, libricore.WrapError(libricore.CodeTextIODecodeFailed, "read encoding samples failed", err)
	}

	combined := bytes.Join(slices, []byte{'\n'})
	res := chardet.Detect(combined)
	primary := CanonicalCharset(res.Charset)
	if primary == "" {
		primary = CanonicalCharset(res.Encoding)
	}
	if primary == CharsetUTF8BOM {
		primary = CharsetUTF8
	}
	confidence := clamp01(res.Confidence)

	bestCharset := primary
	bestChaos := math.MaxFloat64
	if bestCharset != "" && bestCharset != CharsetUTF8 {
		if score, ok := scoreCharsetOnSamples(bestCharset, slices); ok {
			bestChaos = score
		}
	} else {
		bestCharset = ""
	}

	// 若首选缺失或混乱度偏高，依次尝试常见东亚编码择优。
	if bestCharset == "" || bestChaos > chaosReprobeThreshold {
		for _, cand := range fallbackCandidateCharsets {
			if cand == bestCharset {
				continue
			}
			score, ok := scoreCharsetOnSamples(cand, slices)
			if !ok {
				continue
			}
			if score < bestChaos {
				bestChaos = score
				bestCharset = cand
				// 根据混乱度重新映射保守置信度。
				recomputed := clamp01(1.0 - score*6.0)
				if bestCharset != primary || confidence == 0 {
					confidence = math.Min(recomputed, 0.85)
				}
			}
		}
	}

	if bestCharset == "" {
		// 最终兜底为 GB18030 并给出低置信度告警，让用户可在界面手动覆盖。
		bestCharset = CharsetGB18030
		confidence = 0.25
	} else if bestChaos > chaosReprobeThreshold && confidence > 0.55 {
		confidence = 0.55
	}

	enc := libricore.Encoding{
		Charset:    bestCharset,
		Confidence: math.Round(confidence*1000) / 1000,
		Method:     libricore.EncodingMethodDetect,
	}
	var diags []libricore.Diagnostic
	if enc.Confidence < lowConfidenceLimit {
		diags = append(diags, libricore.Diagnostic{
			Code:     libricore.DiagTextIOLowConfidence,
			Severity: libricore.SeverityWarning,
			Scope:    libricore.ScopeBook,
			Source:   libricore.SourceTextIO,
			Line:     -1,
			Params: map[string]string{
				"charset":    enc.Charset,
				"confidence": fmt.Sprintf("%.0f%%", enc.Confidence*100),
			},
		})
	}
	return enc, diags, nil
}

// readThreeRegionSamples 读取头部、中部、尾部最多各 64 KB 样本，并对中间切点做边界修剪。
func readThreeRegionSamples(r io.ReaderAt, fileSize int64) ([][]byte, error) {
	if fileSize <= sampleChunkBytes*3 {
		buf := make([]byte, fileSize)
		if _, err := r.ReadAt(buf, 0); err != nil && err != io.EOF {
			return nil, err
		}
		return [][]byte{buf}, nil
	}

	offsets := []int64{
		0,
		(fileSize - sampleChunkBytes) / 2,
		fileSize - sampleChunkBytes,
	}
	out := make([][]byte, 0, 3)
	for i, off := range offsets {
		buf := make([]byte, sampleChunkBytes)
		n, err := r.ReadAt(buf, off)
		if err != nil && err != io.EOF {
			return nil, err
		}
		chunk := buf[:n]
		// 中部和尾部样本跳过首尾可能被拦腰截断的多字节字符，优先对齐到换行符。
		if i > 0 {
			chunk = trimToLineBoundary(chunk, true, i == 1)
		} else {
			chunk = trimToLineBoundary(chunk, false, true)
		}
		if len(chunk) > 0 {
			out = append(out, chunk)
		}
	}
	return out, nil
}

func trimToLineBoundary(b []byte, trimHead, trimTail bool) []byte {
	if trimHead {
		if idx := bytes.IndexByte(b, '\n'); idx >= 0 && idx+1 < len(b) && idx < 4096 {
			b = b[idx+1:]
		} else if len(b) > 8 {
			b = b[4:]
		}
	}
	if trimTail {
		if idx := bytes.LastIndexByte(b, '\n'); idx > 0 && len(b)-idx < 4096 {
			b = b[:idx]
		} else if len(b) > 8 {
			b = b[:len(b)-4]
		}
	}
	return b
}

func scoreCharsetOnSamples(charset string, samples [][]byte) (float64, bool) {
	enc, _, err := DecoderFor(charset)
	if err != nil || enc == nil {
		return 0, false
	}
	dec := enc.NewDecoder()
	var totalRunes int
	var penalty float64
	var goodEastAsian int

	for _, chunk := range samples {
		decoded, err := dec.Bytes(chunk)
		if err != nil {
			return 0, false
		}
		s := string(decoded)
		for _, r := range s {
			if r == '\n' || r == '\r' || r == '\t' || r == ' ' || r == '\u3000' {
				continue
			}
			totalRunes++
			switch {
			case r == unicode.ReplacementChar:
				penalty += 4.0
			case r < 0x20 || (r >= 0x7F && r <= 0x9F):
				penalty += 3.5
			case r >= 0xE000 && r <= 0xF8FF:
				penalty += 1.5
			case isCommonReadableRune(r):
				if isCJKOrEastAsian(r) {
					goodEastAsian++
				}
			default:
				penalty += 0.4
			}
		}
	}
	if totalRunes == 0 {
		return 0, true
	}
	chaos := penalty / float64(totalRunes)
	// 若成功解码出高比例合法中日韩文字且无替换符，轻微奖励以帮助 GB18030 vs Big5/Shift_JIS 区分。
	if penalty == 0 && goodEastAsian > 0 {
		bonus := 0.01 * (float64(goodEastAsian) / float64(totalRunes))
		chaos = math.Max(0, chaos-bonus)
	}
	return chaos, true
}

func isCommonReadableRune(r rune) bool {
	if r >= 0x20 && r <= 0x7E {
		return true
	}
	if isCJKOrEastAsian(r) {
		return true
	}
	// 全角标点与常用排版符号。
	return (r >= 0x2000 && r <= 0x206F) ||
		(r >= 0x3000 && r <= 0x303F) ||
		(r >= 0xFF00 && r <= 0xFFEF) ||
		unicode.IsLetter(r) || unicode.IsDigit(r) || unicode.IsPunct(r)
}

func isCJKOrEastAsian(r rune) bool {
	return (r >= 0x4E00 && r <= 0x9FFF) || // CJK Unified Ideographs
		(r >= 0x3400 && r <= 0x4DBF) || // CJK Ext A
		(r >= 0x3040 && r <= 0x30FF) || // Hiragana + Katakana
		(r >= 0xAC00 && r <= 0xD7AF) // Hangul Syllables
}

func clamp01(v float64) float64 {
	if math.IsNaN(v) || v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// DetectFile 独立执行四级编码探测（不构建索引），适合合并扫描与轻量文件预检。
func DetectFile(ctx context.Context, path string) (libricore.Encoding, []libricore.Diagnostic, error) {
	f, info, err := openRegularFile(path, DefaultMaxFileBytes)
	if err != nil {
		return libricore.Encoding{}, nil, err
	}
	defer func() { _ = f.Close() }()

	var head [4]byte
	n, _ := f.ReadAt(head[:], 0)
	if m, ok := detectBOM(head[:n]); ok {
		if m.charset != CharsetUTF8 {
			return libricore.Encoding{
				Charset:    m.charset,
				Confidence: 1,
				Method:     libricore.EncodingMethodBOM,
				HasBOM:     true,
			}, nil, nil
		}
		if valid, err := streamValidUTF8(ctx, f, int64(m.length)); err != nil {
			return libricore.Encoding{}, nil, err
		} else if valid {
			return libricore.Encoding{
				Charset:    CharsetUTF8,
				Confidence: 1,
				Method:     libricore.EncodingMethodBOM,
				HasBOM:     true,
			}, nil, nil
		}
	}

	if valid, err := streamValidUTF8(ctx, f, 0); err != nil {
		return libricore.Encoding{}, nil, err
	} else if valid {
		return libricore.Encoding{
			Charset:    CharsetUTF8,
			Confidence: 1,
			Method:     libricore.EncodingMethodUTF8,
		}, nil, nil
	}

	return detectNonUTF8Sampling(ctx, f, info.Size())
}

// streamValidUTF8 流式校验文件从 offset 起的所有字节是否为严格 UTF-8。
func streamValidUTF8(ctx context.Context, f *os.File, offset int64) (bool, error) {
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		return false, err
	}
	buf := make([]byte, 64*1024)
	var carry [utf8.UTFMax]byte
	carryLen := 0
	chunks := 0

	for {
		chunks++
		if chunks%64 == 0 {
			if err := ctx.Err(); err != nil {
				return false, libricore.WrapError(libricore.CodeCanceled, "utf8 validation canceled", err)
			}
		}
		n, err := f.Read(buf)
		if n > 0 {
			work := buf[:n]
			if carryLen > 0 {
				combined := make([]byte, carryLen+n)
				copy(combined, carry[:carryLen])
				copy(combined[carryLen:], work)
				work = combined
				carryLen = 0
			}
			// 剥离末尾最多 3 字节未完整的多字节序列，留待下一块拼接校验。
			cut := trailingIncompleteUTF8(work)
			if cut > 0 {
				copy(carry[:], work[len(work)-cut:])
				carryLen = cut
				work = work[:len(work)-cut]
			}
			if !utf8.Valid(work) {
				return false, nil
			}
		}
		if err == io.EOF {
			return carryLen == 0, nil
		}
		if err != nil {
			return false, err
		}
	}
}

// trailingIncompleteUTF8 返回切片末尾未完成 UTF-8 序列的长度（0..3）。
func trailingIncompleteUTF8(b []byte) int {
	n := len(b)
	if n == 0 {
		return 0
	}
	// 向前最多回看 3 字节寻找最近的多字节起始字节。
	maxBack := min(n, utf8.UTFMax-1)
	for back := 1; back <= maxBack; back++ {
		c := b[n-back]
		if c < 0x80 {
			return 0
		}
		if utf8.RuneStart(c) {
			var expected int
			switch {
			case c&0xE0 == 0xC0:
				expected = 2
			case c&0xF0 == 0xE0:
				expected = 3
			case c&0xF8 == 0xF0:
				expected = 4
			default:
				return 0
			}
			if back < expected {
				return back
			}
			return 0
		}
	}
	return 0
}
