package clean

import (
	"math"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"
)

var defaultAdKeywords = []string{
	"http://", "https://", "www.",
	"最新章节", "手机阅读", "请记住本站", "最新网址", "最新域名", "备用网址", "永久地址",
	"请收藏本站", "无弹窗阅读", "关注公众号", "加入qq群", "版权归作者所有", "本书首发于",
}

func stripZeroWidth(s string) (string, int) {
	hits := 0
	var sb strings.Builder
	for _, r := range s {
		if (r >= 0x200B && r <= 0x200F) || r == 0x2060 || r == 0x00AD || r == 0xFEFF || (r >= 0xFFF9 && r <= 0xFFFB) {
			hits++
			continue
		}
		sb.WriteRune(r)
	}
	if hits == 0 {
		return s, 0
	}
	return sb.String(), hits
}

func stripControlChars(s string) (string, int) {
	hits := 0
	var sb strings.Builder
	for _, r := range s {
		isC0 := r < 0x20 && r != '\t' && r != '\n'
		isDelOrC1 := r == 0x7F || (r >= 0x80 && r <= 0x9F)
		if isC0 || isDelOrC1 {
			hits++
			continue
		}
		sb.WriteRune(r)
	}
	if hits == 0 {
		return s, 0
	}
	return sb.String(), hits
}

func stripTrailingSpace(s string) (string, bool) {
	trimmed := strings.TrimRightFunc(s, unicode.IsSpace)
	return trimmed, trimmed != s
}

func applyIndent(s, mode string) (string, bool) {
	if strings.TrimSpace(s) == "" || mode == "" || mode == "keep" {
		return s, false
	}
	stripped := strings.TrimLeftFunc(s, unicode.IsSpace)
	var next string
	switch mode {
	case "strip":
		next = stripped
	case "fullwidth2":
		next = "\u3000\u3000" + stripped
	case "spaces4":
		next = "    " + stripped
	default:
		return s, false
	}
	return next, next != s
}

func convertFullwidthASCII(s string) (string, int) {
	hits := 0
	var sb strings.Builder
	for _, r := range s {
		if r >= 0xFF10 && r <= 0xFF19 { // ０-９
			sb.WriteRune('0' + (r - 0xFF10))
			hits++
		} else if r >= 0xFF21 && r <= 0xFF3A { // Ａ-Ｚ
			sb.WriteRune('A' + (r - 0xFF21))
			hits++
		} else if r >= 0xFF41 && r <= 0xFF5A { // ａ-ｚ
			sb.WriteRune('a' + (r - 0xFF41))
			hits++
		} else {
			sb.WriteRune(r)
		}
	}
	if hits == 0 {
		return s, 0
	}
	return sb.String(), hits
}

// convertPunctWidth 将半角逗号/句末标点等转为全角，跳过 URL；
// scope="cjk-only"（默认）仅在中文语境行且紧邻中文字符时转换，scope="all" 对整行生效。
func convertPunctWidth(s, scope string) (string, int) {
	if strings.Contains(s, "http://") || strings.Contains(s, "https://") {
		return s, 0
	}
	convertAll := scope == "all"
	if !convertAll && !isCJKLine(s) {
		return s, 0
	}
	runes := []rune(s)
	hits := 0
	var sb strings.Builder
	sb.Grow(len(s) + 16)
	for i, r := range runes {
		prevIsCJK := i > 0 && isCJKRune(runes[i-1])
		nextIsCJK := i+1 < len(runes) && isCJKRune(runes[i+1])
		inCJKContext := convertAll || prevIsCJK || nextIsCJK
		var repl rune
		if inCJKContext {
			switch r {
			case ',':
				repl = '，'
			case ';':
				repl = '；'
			case ':':
				repl = '：'
			case '!':
				repl = '！'
			case '?':
				repl = '？'
			case '(':
				repl = '（'
			case ')':
				repl = '）'
			}
		}
		if repl != 0 {
			sb.WriteRune(repl)
			hits++
		} else {
			sb.WriteRune(r)
		}
	}
	if hits == 0 {
		return s, 0
	}
	return sb.String(), hits
}

func isCJKLine(s string) bool {
	cjk, latin := 0, 0
	for _, r := range s {
		if isCJKRune(r) {
			cjk++
		} else if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') {
			latin++
		}
	}
	return cjk >= 2 && cjk >= latin
}

func isCJKRune(r rune) bool {
	return (r >= 0x4E00 && r <= 0x9FFF) || (r >= 0x3400 && r <= 0x4DBF)
}

func matchesAdLine(line string, keywords []string) bool {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" {
		return false
	}
	lower := strings.ToLower(trimmed)
	for _, kw := range keywords {
		if kw != "" && strings.Contains(lower, strings.ToLower(kw)) {
			return true
		}
	}
	return false
}

// scoreMojibakeLine 计算单行乱码特征分（只评分不修改）。
func scoreMojibakeLine(line string) int {
	if strings.TrimSpace(line) == "" {
		return 0
	}
	score := 0
	runes := []rune(line)
	hasCJK := slices.ContainsFunc(runes, isCJKRune)

	// 典型 UTF-8 文本被误按 Latin-1 解码产生的双字节/三字节特征序列（如 "Ã¤", "Â ", "â€œ", "æˆ‘"）。
	for i := range runes {
		r := runes[i]
		switch {
		case r == unicode.ReplacementChar:
			score += 3
		case r >= 0x0080 && r <= 0x009F:
			score += 3
		case r >= 0xE000 && r <= 0xF8FF:
			score++
		case r == 'Ã' || r == 'Â' || r == 'æ' || r == 'ç' || r == 'è' || r == 'é':
			if i+1 < len(runes) && runes[i+1] >= 0x0080 && runes[i+1] <= 0x00FF {
				score += 2
			}
		case r == 'â' && i+1 < len(runes) && runes[i+1] == '€':
			score += 2
		case hasCJK && ((r >= 0x00C0 && r <= 0x024F) || (r >= 0x00A1 && r <= 0x00BF)):
			// 中文文本中孤立的拉丁扩展/补充符号（排除常见中文间隔号 · U+00B7 与 × ÷）。
			if r != '·' && r != '×' && r != '÷' {
				score++
			}
		}
	}
	return score
}

// detectHardWrapStatistics 基于行长中位数与句末标点分布启发式判断文本是否存在固定列宽硬换行。
func detectHardWrapStatistics(lines []string) (needed bool, median int) {
	lengths := make([]int, 0, len(lines))
	noEndPunct := 0
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		lengths = append(lengths, utf8.RuneCountInString(trimmed))
	}
	if len(lengths) < 6 {
		return false, 0
	}
	sorted := slices.Clone(lengths)
	slices.Sort(sorted)
	median = sorted[len(sorted)/2]
	if median < 15 {
		return false, median
	}

	lo := int(math.Floor(float64(median) * 0.9))
	hi := int(math.Ceil(float64(median) * 1.1))
	inBand := 0
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		n := utf8.RuneCountInString(trimmed)
		if n >= lo && n <= hi {
			inBand++
			last, _ := utf8.DecodeLastRuneInString(trimmed)
			if !isUnwrapStopPunct(last) {
				noEndPunct++
			}
		}
	}
	if float64(inBand)/float64(len(lengths)) < 0.60 {
		return false, median
	}
	if inBand == 0 || float64(noEndPunct)/float64(inBand) < 0.50 {
		return false, median
	}
	return true, median
}

func isUnwrapStopPunct(r rune) bool {
	return strings.ContainsRune("。！？…”』」.!?\"", r)
}

func startsWithParagraphIndent(line string) bool {
	return strings.HasPrefix(line, "\u3000") || strings.HasPrefix(line, "  ") || strings.HasPrefix(line, "\t")
}

func joinUnwrappedLines(cur, next string) string {
	curTrim := strings.TrimRightFunc(cur, unicode.IsSpace)
	nextTrim := strings.TrimLeftFunc(next, unicode.IsSpace)
	if curTrim == "" {
		return nextTrim
	}
	if nextTrim == "" {
		return curTrim
	}
	last, _ := utf8.DecodeLastRuneInString(curTrim)
	first, _ := utf8.DecodeRuneInString(nextTrim)
	// 行尾连字符 + 下一行小写字母 -> 去掉连字符直拼。
	if last == '-' && unicode.IsLower(first) {
		return strings.TrimSuffix(curTrim, "-") + nextTrim
	}
	// 两侧都是拉丁字母/数字 -> 补空格。
	if isLatinWordRune(last) && isLatinWordRune(first) {
		return curTrim + " " + nextTrim
	}
	return curTrim + nextTrim
}

func isLatinWordRune(r rune) bool {
	return (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9')
}

func truncateSample(s string) string {
	const maxRunes = 200
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s
	}
	return string(runes[:maxRunes]) + "…"
}
