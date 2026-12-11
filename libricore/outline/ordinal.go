package outline

import (
	"strings"
	"unicode"
)

const maxCombinedChapterSpan = 10

// HasPartMarker 判断标题是否包含合法同号分段/续章标记（如 （上）/（下）/上篇/part 2/(2) 或紧跟分隔符/章节量词的 上/中/下），
// 严格要求边界以避免把「天下」「月下」「雨中」「山上」等正常副标题误判为分部续章。
func HasPartMarker(title string) bool {
	lower := strings.ToLower(title)
	for _, tok := range []string{
		"（上）", "(上)", "【上】", "[上]",
		"（中）", "(中)", "【中】", "[中]",
		"（下）", "(下)", "【下】", "[下]",
		"（续）", "(续)", "（完）", "(完)", "（补）", "(补)",
		"上篇", "中篇", "下篇", "续篇", "上集", "下集", "part ", "part-",
		"(1)", "(2)", "(3)", "（1）", "（2）", "（3）", "（一）", "（二）", "(一)", "(二)",
	} {
		if strings.Contains(lower, tok) {
			return true
		}
	}
	runes := []rune(strings.TrimSpace(lower))
	if len(runes) < 3 {
		return false
	}
	last := runes[len(runes)-1]
	if last != '上' && last != '中' && last != '下' {
		return false
	}
	prev := runes[len(runes)-2]
	if unicode.IsSpace(prev) || isArabicOrFullwidthDigit(prev) {
		return true
	}
	return strings.ContainsRune("章回节话卷篇集:：、.．·-—_/", prev)
}

// HasDecimalOrdinal 判断标题主序号是否携带小数插章标记（如 "第10.5章"、"Chapter 10.5"）。
func HasDecimalOrdinal(title string) bool {
	clean := strings.TrimSpace(StripInvisible(title))
	runes := []rune(clean)
	for i := 0; i < len(runes); i++ {
		if !isArabicOrFullwidthDigit(runes[i]) {
			continue
		}
		end := scanArabicRun(runes, i)
		if skipOptionalDecimal(runes, end) > end {
			return true
		}
		i = end
	}
	return false
}

// ExtractOrdinal 从标题中按引导上下文提取章节起始序号（数字形态互斥，避免 "925一大波" 混拼）。
func ExtractOrdinal(title string) (int, bool) {
	start, _, ok := ExtractOrdinalRange(title)
	return start, ok
}

// ExtractOrdinalRange 提取标题中的章节序号及可选合章终点（如 "第10-11章" -> (10, &11, true)）。
func ExtractOrdinalRange(title string) (int, *int, bool) {
	clean := stripMarkdownHeadingPrefix(strings.TrimSpace(StripInvisible(title)))
	if clean == "" {
		return 0, nil, false
	}
	if s, e, ok := extractChineseMarkedOrdinalRange(clean); ok {
		return s, e, true
	}
	if s, e, ok := extractEnglishMarkedOrdinalRange(clean); ok {
		return s, e, true
	}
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
	// 先检查行首无“第”字短格式（如 "01章 归途"、"章一 启程"）。
	if len(runes) >= 2 {
		if runes[0] == '章' {
			p := skipInlineSpaces(runes, 1)
			if v, _, ok := scanSingleNumeralToken(runes, p); ok {
				return v, nil, true
			}
		} else if isArabicOrFullwidthDigit(runes[0]) {
			end := scanArabicRun(runes, 0)
			u := skipInlineSpaces(runes, end)
			if u < len(runes) && strings.ContainsRune("章回话", runes[u]) {
				if v, ok := parseArabicOrFullwidth(string(runes[:end])); ok {
					return v, nil, true
				}
			}
		}
	}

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
	for i := range fields {
		head := strings.ToLower(strings.Trim(fields[i], "[]【】()（）*~=☆"))
		if tail, ok := splitAttachedEnglishOrdinal(head); ok {
			if v1, v2, okNum := parseEnglishOrdinalToken(tail); okNum {
				return v1, v2, true
			}
		}
		if i+1 >= len(fields) {
			continue
		}
		switch head {
		case "chapter", "chapters", "chap.", "chap", "part", "book", "volume", "vol.", "vol":
			rawTok := strings.TrimRight(fields[i+1], ".,:;!?")
			if vComp, okComp := parseEnglishWordNumber(rawTok); okComp {
				if vComp >= 20 && vComp%10 == 0 && i+2 < len(fields) {
					nextTok := strings.TrimRight(fields[i+2], ".,:;!?")
					if ones, okO := englishNumberWords[strings.ToLower(nextTok)]; okO && ones >= 1 && ones <= 9 {
						return vComp + ones, nil, true
					}
				}
				return vComp, nil, true
			}
			if v1, v2, okNum := parseEnglishOrdinalToken(rawTok); okNum {
				if v2 == nil && i+3 < len(fields) && (fields[i+2] == "&" || fields[i+2] == "-" || fields[i+2] == "~") {
					tok2 := strings.TrimRight(fields[i+3], ".,:;!?")
					if nextVal, ok2 := ParseOrdinal(tok2); ok2 && nextVal > v1 && nextVal-v1 <= maxCombinedChapterSpan {
						return v1, &nextVal, true
					}
				}
				return v1, v2, true
			}
		}
	}
	return 0, nil, false
}

func splitAttachedEnglishOrdinal(head string) (string, bool) {
	for _, pref := range []string{"chapters", "chapter", "chap.", "chap", "part", "book", "volume", "vol.", "vol"} {
		if strings.HasPrefix(head, pref) && len(head) > len(pref) {
			rest := strings.TrimRight(head[len(pref):], ".,:;!?")
			if rest != "" && rest[0] >= '0' && rest[0] <= '9' {
				return rest, true
			}
		}
	}
	return "", false
}

func parseEnglishOrdinalToken(rawTok string) (int, *int, bool) {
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
		return v1, nil, true
	}
	return 0, nil, false
}
