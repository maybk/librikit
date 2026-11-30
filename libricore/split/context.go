package split

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"librikit/libricore"
)

// ancestorContext 追踪当前遍历到的部/卷祖先上下文，用于多卷重置章号场景下的归属标注。
type ancestorContext struct {
	partIndex   int
	partTitle   string
	volumeIndex int
	volumeTitle string
}

func (a *ancestorContext) enterPart(title string) {
	a.partIndex++
	a.partTitle = strings.TrimSpace(title)
	a.volumeTitle = ""
}

func (a *ancestorContext) enterVolume(title string) {
	a.volumeIndex++
	a.volumeTitle = strings.TrimSpace(title)
}

func (a *ancestorContext) stampSegment(seg *Segment, attachVolume bool) {
	if a.partIndex > 0 && a.partTitle != "" {
		seg.PartIndex = a.partIndex
		seg.PartTitle = a.partTitle
	}
	if attachVolume && a.volumeIndex > 0 && a.volumeTitle != "" {
		seg.VolumeIndex = a.volumeIndex
		seg.VolumeTitle = a.volumeTitle
	}
}

// isPureContainerUnit 判断部/卷标题单元是否除标题行与空行外不含正文内容。
func isPureContainerUnit(sizer *byteSizer, u libricore.CompiledUnit) bool {
	if u.Kind != libricore.NodeHeading || (u.Level != libricore.LevelPart && u.Level != libricore.LevelVolume) {
		return false
	}
	if sizer.doc == nil {
		if sizer.pureContainerIDs != nil {
			return sizer.pureContainerIDs[u.NodeID]
		}
		return u.Title.Line >= 0 && len(u.Ranges) == 1 &&
			u.Ranges[0].StartLine == u.Title.Line && u.Ranges[0].EndLine == u.Title.Line
	}
	for _, r := range u.Ranges {
		for lineNo := r.StartLine; lineNo <= r.EndLine; lineNo++ {
			if lineNo == u.Title.Line {
				continue
			}
			ln, ok := sizer.doc.Line(lineNo)
			if !ok {
				break
			}
			if !ln.Blank {
				return false
			}
		}
	}
	return true
}

// hasDescendantContent 判断 units[idx+1:] 在遇到下一个同级或更高级容器前是否存在下属内容单元。
func hasDescendantContent(units []libricore.CompiledUnit, idx int, containerLevel libricore.Level) bool {
	for j := idx + 1; j < len(units); j++ {
		next := units[j]
		if next.Kind == libricore.NodeHeading && next.Level <= containerLevel {
			return false
		}
		if next.Kind == libricore.NodeHeading || next.Kind == libricore.NodeSpecial || next.Kind == libricore.NodeFullText {
			return true
		}
	}
	return false
}

// finalizePlan 统一分配全局段序号（独立前言段为 0，正文段从 1 递增）以及卷内序号与汇总统计。
func finalizePlan(segments []Segment) Plan {
	var total int64
	contentIdx := 0
	volTotals := make(map[int]int)
	maxVolIdx := 0

	// 第一遍：计算各卷内正文段总数与最大卷序号。
	for i := range segments {
		seg := &segments[i]
		total += seg.EstimatedLen
		if seg.VolumeIndex > maxVolIdx {
			maxVolIdx = seg.VolumeIndex
		}
		if seg.VolumeIndex > 0 && !seg.IsVolumeIntro {
			volTotals[seg.VolumeIndex]++
		}
	}

	// 第二遍：分配全局 Index 与卷内 IndexInVolume。
	volSeq := make(map[int]int, len(volTotals))
	singleFrontMatter := len(segments) == 1 && segments[0].IsFrontMatter
	for i := range segments {
		seg := &segments[i]
		if seg.IsFrontMatter && !singleFrontMatter {
			seg.Index = 0
		} else {
			contentIdx++
			seg.Index = contentIdx
		}
		if seg.VolumeIndex > 0 {
			seg.VolumeTotal = volTotals[seg.VolumeIndex]
			if seg.IsVolumeIntro {
				seg.IndexInVolume = 0
			} else {
				volSeq[seg.VolumeIndex]++
				seg.IndexInVolume = volSeq[seg.VolumeIndex]
			}
		}
	}

	return Plan{
		Segments:        segments,
		Total:           total,
		ContentSegments: contentIdx,
		TotalVolumes:    maxVolIdx,
	}
}

// ShortTitle 从完整章节标题提取紧凑的短标签，用于范围命名（如 "第一章 启程" -> "第一章"、"第10-11章 决战" -> "第10-11章"）。
func ShortTitle(display string) string {
	s := strings.TrimSpace(display)
	if s == "" {
		return ""
	}
	if tag, ok := extractChineseShortTag(s); ok {
		return tag
	}
	if tag, ok := extractEnglishShortTag(s); ok {
		return tag
	}
	if tag, ok := extractSpecialShortTag(s); ok {
		return tag
	}
	// 纯副标题或数字标题：取首个分隔符前，或截断到 12 字符。
	runes := []rune(s)
	if len(runes) <= 12 {
		return s
	}
	return strings.TrimSpace(string(runes[:12]))
}

func extractChineseShortTag(s string) (string, bool) {
	runes := []rune(s)
	var fallback string
	for i := range runes {
		if runes[i] != '第' && runes[i] != '卷' {
			continue
		}
		p := i + 1
		for p < len(runes) && (runes[p] == ' ' || runes[p] == '\u3000') {
			p++
		}
		numStart := p
		for p < len(runes) && isTagNumeralRune(runes[p]) {
			p++
		}
		if p == numStart {
			continue
		}
		// 跳过可选小数（10.5）或区间（10-11 / 十、十一）。
		if p+1 < len(runes) && runes[p] == '.' && runes[p+1] >= '0' && runes[p+1] <= '9' {
			p++
			for p < len(runes) && runes[p] >= '0' && runes[p] <= '9' {
				p++
			}
		} else {
			q := p
			for q < len(runes) && (runes[q] == ' ' || runes[q] == '\u3000') {
				q++
			}
			if q < len(runes) && strings.ContainsRune("-—~～、,至/&", runes[q]) {
				q++
				for q < len(runes) && (runes[q] == ' ' || runes[q] == '\u3000') {
					q++
				}
				n2 := q
				for q < len(runes) && isTagNumeralRune(runes[q]) {
					q++
				}
				if q > n2 {
					p = q
				}
			}
		}

		if runes[i] == '卷' {
			if fallback == "" {
				fallback = compactInlineSpaces(string(runes[i:p]))
			}
			continue
		}

		u := p
		for u < len(runes) && (runes[u] == ' ' || runes[u] == '\u3000') {
			u++
		}
		if u >= len(runes) {
			continue
		}
		unit := runes[u]
		end := u + 1
		// 检查重复单位合章如 "第10章-第11章"。
		if unit == '章' || unit == '回' || unit == '节' || unit == '话' {
			q := end
			for q < len(runes) && (runes[q] == ' ' || runes[q] == '\u3000') {
				q++
			}
			if q < len(runes) && strings.ContainsRune("-—~～、,/&", runes[q]) {
				q++
				for q < len(runes) && (runes[q] == ' ' || runes[q] == '\u3000') {
					q++
				}
				if q < len(runes) && runes[q] == '第' {
					q++
					for q < len(runes) && (runes[q] == ' ' || runes[q] == '\u3000') {
						q++
					}
					n2 := q
					for q < len(runes) && isTagNumeralRune(runes[q]) {
						q++
					}
					if q > n2 {
						for q < len(runes) && (runes[q] == ' ' || runes[q] == '\u3000') {
							q++
						}
						if q < len(runes) && runes[q] == unit {
							end = q + 1
						}
					}
				}
			}
			return compactInlineSpaces(string(runes[i:end])), true
		}
		if unit == '卷' || unit == '部' || unit == '篇' || unit == '集' {
			if fallback == "" {
				fallback = compactInlineSpaces(string(runes[i:end]))
			}
		}
	}
	if fallback != "" {
		return fallback, true
	}
	return "", false
}

func extractEnglishShortTag(s string) (string, bool) {
	fields := strings.Fields(s)
	if len(fields) < 2 {
		return "", false
	}
	head := strings.ToLower(strings.Trim(fields[0], "[]()"))
	switch head {
	case "chapter", "chapters", "chap.", "chap", "part", "book", "volume", "vol.", "vol":
		num := strings.TrimRight(fields[1], ".,:;!?")
		if len(fields) >= 4 && (fields[2] == "&" || fields[2] == "-" || fields[2] == "~") {
			num2 := strings.TrimRight(fields[3], ".,:;!?")
			return fields[0] + " " + num + "-" + num2, true
		}
		return fields[0] + " " + num, true
	}
	return "", false
}

var specialShortTagPrefixes = [...]string{
	"完结感言", "完本感言", "大结局", "后日谈",
	"序章", "序言", "序曲", "序幕", "楔子", "引子", "引言", "前言",
	"后记", "尾声", "尾章", "终章", "终幕", "间章", "幕间", "特典", "外篇", "外传",
	"Prologue", "Epilogue", "Preface", "Afterword", "Interlude",
}

func extractSpecialShortTag(s string) (string, bool) {
	for _, pref := range specialShortTagPrefixes {
		if len(s) >= len(pref) && strings.EqualFold(s[:len(pref)], pref) {
			return s[:len(pref)], true
		}
	}
	if strings.HasPrefix(s, "番外") {
		rest := s[len("番外"):]
		idx := strings.IndexAny(rest, " \t　:：·-—_")
		if idx < 0 {
			if utf8.RuneCountInString(s) <= 8 {
				return s, true
			}
			return "番外", true
		}
		head := s[:len("番外")+idx]
		if utf8.RuneCountInString(head) <= 8 {
			return head, true
		}
		return "番外", true
	}
	return "", false
}

func isTagNumeralRune(r rune) bool {
	if (r >= '0' && r <= '9') || (r >= '０' && r <= '９') {
		return true
	}
	return strings.ContainsRune("零〇一二两三四五六七八九十百千万壹贰叁肆伍陆柒捌玖拾佰仟萬", r)
}

func compactInlineSpaces(s string) string {
	var sb strings.Builder
	sb.Grow(len(s))
	for _, r := range s {
		if !unicode.IsSpace(r) {
			sb.WriteRune(r)
		}
	}
	return sb.String()
}
