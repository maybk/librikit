package outline

import (
	"strings"
	"unicode"
)

var cnDigitValue = map[rune]int{
	'零': 0, '〇': 0,
	'一': 1, '壹': 1,
	'二': 2, '两': 2, '贰': 2,
	'三': 3, '叁': 3,
	'四': 4, '肆': 4,
	'五': 5, '伍': 5,
	'六': 6, '陆': 6,
	'七': 7, '柒': 7,
	'八': 8, '捌': 8,
	'九': 9, '玖': 9,
}

var cnUnitValue = map[rune]int{
	'十': 10, '拾': 10,
	'百': 100, '佰': 100,
	'千': 1000, '仟': 1000,
	'万': 10000, '萬': 10000,
}

var englishNumberWords = map[string]int{
	"one": 1, "two": 2, "three": 3, "four": 4, "five": 5,
	"six": 6, "seven": 7, "eight": 8, "nine": 9, "ten": 10,
	"eleven": 11, "twelve": 12, "thirteen": 13, "fourteen": 14, "fifteen": 15,
	"sixteen": 16, "seventeen": 17, "eighteen": 18, "nineteen": 19, "twenty": 20,
}

// ParseOrdinal 将单个数字词（阿拉伯/全角/中文大小写/罗马数字/英文 1..20）解析为非负整数。
func ParseOrdinal(token string) (int, bool) {
	token = strings.TrimSpace(token)
	if token == "" {
		return 0, false
	}
	if v, ok := parseArabicOrFullwidth(token); ok {
		return v, true
	}
	if v, ok := parseChineseNumeral(token); ok {
		return v, true
	}
	if v, ok := parseRomanNumeral(token); ok {
		return v, true
	}
	if v, ok := englishNumberWords[strings.ToLower(token)]; ok {
		return v, true
	}
	return 0, false
}

const maxCombinedChapterSpan = 10

// ExtractOrdinal 从标题中按引导上下文提取章节起始序号（数字形态互斥，避免 "925一大波" 混拼）。
func ExtractOrdinal(title string) (int, bool) {
	start, _, ok := ExtractOrdinalRange(title)
	return start, ok
}

// ExtractOrdinalRange 提取标题中的章节序号及可选合章终点（如 "第10-11章" -> (10, &11, true)）。
func ExtractOrdinalRange(title string) (int, *int, bool) {
	clean := strings.TrimSpace(StripInvisible(title))
	if clean == "" {
		return 0, nil, false
	}

	// 1. 优先识别显式中文章节引导（若有 "卷一 第一章"，取紧邻章/回/节/话前的序号）。
	if s, e, ok := extractChineseMarkedOrdinalRange(clean); ok {
		return s, e, true
	}

	// 2. 英文引导（Chapter / Chapters / Chap. / Part / Book / Volume / Vol.）。
	if s, e, ok := extractEnglishMarkedOrdinalRange(clean); ok {
		return s, e, true
	}

	// 3. 通用首段连续数字词（支持 "10-11 标题"；阿拉伯/全角 与 中文数字互斥提取）。
	runes := []rune(clean)
	for i := range runes {
		r := runes[i]
		if isArabicOrFullwidthDigit(r) {
			j := scanArabicRun(runes, i)
			v1, ok := parseArabicOrFullwidth(string(runes[i:j]))
			if !ok {
				return 0, nil, false
			}
			if endVal, _, hasRange := parseTrailingRangeNumeral(runes, j, v1); hasRange {
				return v1, &endVal, true
			}
			return v1, nil, true
		}
		if isChineseNumeralRune(r) {
			j := scanChineseNumeralRun(runes, i)
			if v, ok := parseChineseNumeral(string(runes[i:j])); ok {
				if endVal, _, hasRange := parseTrailingRangeNumeral(runes, j, v); hasRange {
					return v, &endVal, true
				}
				return v, nil, true
			}
		}
	}
	return 0, nil, false
}

func scanArabicRun(runes []rune, start int) int {
	j := start
	for j < len(runes) && isArabicOrFullwidthDigit(runes[j]) {
		j++
	}
	return j
}

func scanChineseNumeralRun(runes []rune, start int) int {
	j := start
	for j < len(runes) && isChineseNumeralRune(runes[j]) {
		j++
	}
	return j
}

func scanSingleNumeralToken(runes []rune, start int) (int, int, bool) {
	if start >= len(runes) {
		return 0, start, false
	}
	if isArabicOrFullwidthDigit(runes[start]) {
		end := scanArabicRun(runes, start)
		v, ok := parseArabicOrFullwidth(string(runes[start:end]))
		return v, end, ok
	}
	if isChineseNumeralRune(runes[start]) {
		end := scanChineseNumeralRun(runes, start)
		v, ok := parseChineseNumeral(string(runes[start:end]))
		return v, end, ok
	}
	return 0, start, false
}

func skipInlineSpaces(runes []rune, i int) int {
	for i < len(runes) && (runes[i] == ' ' || runes[i] == '\u3000') {
		i++
	}
	return i
}

// parseTrailingRangeNumeral 解析紧随第一序号之后的合章区间（如 "-11"、"、十一"、"至12"）。
func parseTrailingRangeNumeral(runes []rune, pos int, startVal int) (int, int, bool) {
	p := skipInlineSpaces(runes, pos)
	if p >= len(runes) || !isRangeConnector(runes[p]) {
		return 0, pos, false
	}
	p = skipInlineSpaces(runes, p+1)
	v2, end2, ok := scanSingleNumeralToken(runes, p)
	if !ok || v2 <= startVal || v2-startVal > maxCombinedChapterSpan {
		return 0, pos, false
	}
	return v2, end2, true
}

func skipOptionalDecimal(runes []rune, pos int) int {
	if pos+1 < len(runes) && runes[pos] == '.' && runes[pos+1] >= '0' && runes[pos+1] <= '9' {
		j := pos + 1
		for j < len(runes) && j-(pos+1) < 2 && runes[j] >= '0' && runes[j] <= '9' {
			j++
		}
		return j
	}
	return pos
}

func isRangeConnector(r rune) bool {
	return strings.ContainsRune("-—~～、,至/&", r)
}

func extractChineseMarkedOrdinalRange(s string) (int, *int, bool) {
	runes := []rune(s)
	// 从左到右扫描 "第 <num> <unit>"；若同行为复合标题（如 "第一卷 第三章"），优先取章/回/节/话。
	var fallback *int
	for i := range runes {
		if runes[i] != '第' && runes[i] != '卷' {
			continue
		}
		start := skipInlineSpaces(runes, i+1)
		v, end, ok := scanSingleNumeralToken(runes, start)
		if !ok {
			continue
		}
		if runes[i] == '卷' {
			if fallback == nil {
				val := v
				fallback = &val
			}
			continue
		}

		// 支持小数插章（第10.5章）与合章区间（第10-11章、第十、十一章）。
		var ordEnd *int
		afterNum := skipOptionalDecimal(runes, end)
		if afterNum == end {
			if v2, end2, hasRange := parseTrailingRangeNumeral(runes, end, v); hasRange {
				v2Copy := v2
				ordEnd = &v2Copy
				afterNum = end2
			}
		}

		u := skipInlineSpaces(runes, afterNum)
		if u < len(runes) {
			unit := runes[u]
			switch unit {
			case '章', '回', '节', '话':
				// 检查重复单位合章（如 "第10章-第11章"、"第十章、第十一章"）。
				if ordEnd == nil {
					if v2, hasChain := parseChainedChineseChapter(runes, u+1, unit, v); hasChain {
						v2Copy := v2
						ordEnd = &v2Copy
					}
				}
				return v, ordEnd, true
			case '卷', '部', '篇', '集':
				if fallback == nil {
					val := v
					fallback = &val
				}
			}
		}
	}
	if fallback != nil {
		return *fallback, nil, true
	}
	return 0, nil, false
}

func parseChainedChineseChapter(runes []rune, pos int, wantUnit rune, startVal int) (int, bool) {
	p := skipInlineSpaces(runes, pos)
	if p >= len(runes) || !isRangeConnector(runes[p]) {
		return 0, false
	}
	p = skipInlineSpaces(runes, p+1)
	if p >= len(runes) || runes[p] != '第' {
		return 0, false
	}
	p = skipInlineSpaces(runes, p+1)
	v2, end2, ok := scanSingleNumeralToken(runes, p)
	if !ok || v2 <= startVal || v2-startVal > maxCombinedChapterSpan {
		return 0, false
	}
	u := skipInlineSpaces(runes, end2)
	if u < len(runes) && runes[u] == wantUnit {
		return v2, true
	}
	return 0, false
}

func extractEnglishMarkedOrdinalRange(s string) (int, *int, bool) {
	fields := strings.FieldsFunc(s, func(r rune) bool {
		return unicode.IsSpace(r) || r == ':' || r == '：' || r == '_'
	})
	for i := 0; i+1 < len(fields); i++ {
		head := strings.ToLower(strings.Trim(fields[i], "[]【】()（）*~=☆"))
		switch head {
		case "chapter", "chapters", "chap.", "chap", "part", "book", "volume", "vol.", "vol":
			rawTok := strings.TrimRight(fields[i+1], ".,:;!?")
			// 支持 "10-11" / "10~11" / "10—11" / "10.5"
			for _, sep := range []string{"-", "—", "~", "～", "&"} {
				if left, right, found := strings.Cut(rawTok, sep); found {
					v1, ok1 := ParseOrdinal(left)
					v2, ok2 := ParseOrdinal(right)
					if ok1 && ok2 && v2 > v1 && v2-v1 <= maxCombinedChapterSpan {
						return v1, &v2, true
					}
				}
			}
			if left, right, found := strings.Cut(rawTok, "."); found && len(right) <= 2 {
				if v1, ok1 := parseArabicOrFullwidth(left); ok1 {
					if _, ok2 := parseArabicOrFullwidth(right); ok2 {
						return v1, nil, true
					}
				}
			}
			if v1, ok := ParseOrdinal(rawTok); ok {
				// 支持 "Chapter 10 & 11" / "Chapter 10 - 11"
				if i+3 < len(fields) && (fields[i+2] == "&" || fields[i+2] == "-" || fields[i+2] == "~") {
					tok2 := strings.TrimRight(fields[i+3], ".,:;!?")
					if v2, ok2 := ParseOrdinal(tok2); ok2 && v2 > v1 && v2-v1 <= maxCombinedChapterSpan {
						return v1, &v2, true
					}
				}
				return v1, nil, true
			}
		}
	}
	return 0, nil, false
}

func parseArabicOrFullwidth(s string) (int, bool) {
	var val int
	hasDigit := false
	for _, r := range s {
		var d int
		switch {
		case r >= '0' && r <= '9':
			d = int(r - '0')
		case r >= '０' && r <= '９':
			d = int(r - '０')
		default:
			return 0, false
		}
		if val > 100_000_000 {
			return 0, false
		}
		val = val*10 + d
		hasDigit = true
	}
	return val, hasDigit
}

func parseChineseNumeral(s string) (int, bool) {
	runes := []rune(s)
	if len(runes) == 0 {
		return 0, false
	}
	// 纯逐位读法（如 "二〇二四"、"一零五"）：全是数字字符、不含单位词。
	allDigits := true
	for _, r := range runes {
		if _, ok := cnDigitValue[r]; !ok {
			allDigits = false
			break
		}
	}
	if allDigits {
		var val int
		for _, r := range runes {
			if val > 100_000_000 {
				return 0, false
			}
			val = val*10 + cnDigitValue[r]
		}
		return val, true
	}

	var total, section, current int
	lastUnit := 0
	for i, r := range runes {
		if d, ok := cnDigitValue[r]; ok {
			current = d
			// 处理口语简写如 "一百二" / "两千三"（末位直接跟在百/千/万后且无零）。
			if i == len(runes)-1 && lastUnit >= 100 && i > 0 {
				if _, prevWasUnit := cnUnitValue[runes[i-1]]; prevWasUnit {
					section += current * (lastUnit / 10)
					current = 0
				}
			}
			continue
		}
		if u, ok := cnUnitValue[r]; ok {
			if u == 10000 {
				if section == 0 && current == 0 {
					section = 1
				}
				section = (section + current) * u
				total += section
				section = 0
			} else {
				if current == 0 && (u == 10 || section == 0) {
					current = 1
				}
				section += current * u
			}
			current = 0
			lastUnit = u
			continue
		}
		return 0, false
	}
	return total + section + current, true
}

func parseRomanNumeral(s string) (int, bool) {
	if len(s) == 0 || len(s) > 15 {
		return 0, false
	}
	upper := strings.ToUpper(s)
	valOf := func(b byte) int {
		switch b {
		case 'I':
			return 1
		case 'V':
			return 5
		case 'X':
			return 10
		case 'L':
			return 50
		case 'C':
			return 100
		case 'D':
			return 500
		case 'M':
			return 1000
		default:
			return 0
		}
	}
	total := 0
	for i := 0; i < len(upper); i++ {
		cur := valOf(upper[i])
		if cur == 0 {
			return 0, false
		}
		if i+1 < len(upper) {
			next := valOf(upper[i+1])
			if next == 0 {
				return 0, false
			}
			if cur < next {
				total -= cur
				continue
			}
		}
		total += cur
	}
	if total <= 0 || total > 3999 {
		return 0, false
	}
	// 严格反演校验，杜绝把英文单词（如 "MIX"、"DI"、"CIVIL"）误解析为罗马数字。
	return total, toCanonicalRoman(total) == upper
}

func toCanonicalRoman(n int) string {
	vals := []int{1000, 900, 500, 400, 100, 90, 50, 40, 10, 9, 5, 4, 1}
	syms := []string{"M", "CM", "D", "CD", "C", "XC", "L", "XL", "X", "IX", "V", "IV", "I"}
	var sb strings.Builder
	for i, v := range vals {
		for n >= v {
			sb.WriteString(syms[i])
			n -= v
		}
	}
	return sb.String()
}

func isArabicOrFullwidthDigit(r rune) bool {
	return (r >= '0' && r <= '9') || (r >= '０' && r <= '９')
}

func isChineseNumeralRune(r rune) bool {
	_, okD := cnDigitValue[r]
	if okD {
		return true
	}
	_, okU := cnUnitValue[r]
	return okU
}
