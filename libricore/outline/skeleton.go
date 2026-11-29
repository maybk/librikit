package outline

import (
	"strings"
	"unicode"
)

// ExtractSkeleton 提取标题序号前后的固定骨架（用于五维标记一致性打分与一致性去噪）。
func ExtractSkeleton(title string) (prefix, suffix string) {
	clean := strings.TrimSpace(StripInvisible(title))
	runes := []rune(clean)
	if len(runes) == 0 {
		return "__none__", ""
	}
	// 英文标题按引导词归类骨架。
	lower := strings.ToLower(clean)
	for _, kw := range []string{"chapters ", "chapter ", "chap. ", "part ", "book ", "volume ", "vol. "} {
		if strings.HasPrefix(lower, kw) {
			if kw == "chapters " {
				return "chapter", ""
			}
			return strings.TrimSpace(kw), ""
		}
	}
	// 查找行首 12 字符内出现的首个数字串（支持跨过小数点与合章区间以保持骨架一致）。
	limit := min(len(runes), 12)
	for i := range limit {
		if !isArabicOrFullwidthDigit(runes[i]) && !isChineseNumeralRune(runes[i]) {
			continue
		}
		v1, j, ok := scanSingleNumeralToken(runes, i)
		if !ok {
			continue
		}
		after := skipOptionalDecimal(runes, j)
		if after == j {
			if _, end2, hasRange := parseTrailingRangeNumeral(runes, j, v1); hasRange {
				after = end2
			}
		}
		pref := strings.TrimSpace(string(runes[:i]))
		k := skipInlineSpaces(runes, after)
		sEnd := k
		if sEnd < len(runes) && !unicode.IsSpace(runes[sEnd]) && strings.ContainsRune("章节回卷部篇集话.、．:：)）]】》", runes[sEnd]) {
			sEnd++
		}
		suf := strings.TrimSpace(string(runes[k:sEnd]))
		return pref, suf
	}
	return "__none__", ""
}
