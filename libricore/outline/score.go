package outline

import (
	"math"
	"slices"
	"strings"

	"librikit/libricore"
	"librikit/libricore/internal/regexguard"
)

// 五维结构评分权重。
const (
	weightContinuity = 0.35
	weightUniformity = 0.20
	weightCount      = 0.15
	weightCoherence  = 0.15
	weightCoverage   = 0.15

	lowStructureScoreThreshold = 0.5
)

type matchedHeading struct {
	Line       int
	StartByte  int64
	Raw        string
	Display    string
	Ordinal    *int
	OrdinalEnd *int
	Level      libricore.Level
	Kind       libricore.NodeKind
	RuleID     string
	Confidence float64
	Skeleton   string
	Recovered  bool
}

func headingEndOrdinal(ord, ordEnd *int) int {
	if ord == nil {
		return 0
	}
	if ordEnd != nil && *ordEnd > *ord {
		return *ordEnd
	}
	return *ord
}

// scoreRuleCandidate 对某条主规则产出的命中序列执行五维结构评分。
func scoreRuleCandidate(ruleID string, hits []matchedHeading, docTotalRunes int, lineRunesPrefix []int, totalLines int) libricore.RuleScore {
	n := len(hits)
	if n == 0 || docTotalRunes <= 0 {
		return libricore.RuleScore{RuleID: ruleID}
	}

	// 计算每章正文字数与覆盖字数。
	sizes := make([]int, n)
	assigned := 0
	for i, h := range hits {
		endLine := totalLines
		if i+1 < n {
			endLine = hits[i+1].Line
		}
		sz := rangeRunes(lineRunesPrefix, h.Line, endLine)
		sizes[i] = sz
		assigned += sz
	}

	// 1. 序号连续性（0.35）：合章区间 [start..end] 展开计入覆盖槽位，避免合章拉低连续分。
	seqsRaw := make([]int, 0, n)
	hasOrdCount := 0
	for _, h := range hits {
		if h.Ordinal != nil {
			hasOrdCount++
			start := *h.Ordinal
			end := headingEndOrdinal(h.Ordinal, h.OrdinalEnd)
			if end > start && end-start <= maxCombinedChapterSpan {
				for v := start; v <= end; v++ {
					seqsRaw = append(seqsRaw, v)
				}
			} else {
				seqsRaw = append(seqsRaw, start)
			}
		}
	}
	seqs := seqsRaw
	if len(seqsRaw) >= 20 {
		tmp := slices.Clone(seqsRaw)
		slices.Sort(tmp)
		p99 := tmp[int(float64(len(tmp))*0.99)]
		capVal := max(p99*2, len(seqsRaw)*2)
		filtered := make([]int, 0, len(seqsRaw))
		for _, v := range seqsRaw {
			if v <= capVal {
				filtered = append(filtered, v)
			}
		}
		seqs = filtered
	}

	var continuity float64
	if len(seqs) < 2 {
		continuity = 0.3
	} else {
		ss := slices.Clone(seqs)
		slices.Sort(ss)
		span := ss[len(ss)-1] - ss[0] + 1
		uniq := countUniqueSorted(ss)
		covRatio := 0.0
		if span > 0 {
			covRatio = float64(uniq) / float64(span)
		}
		haveRatio := float64(hasOrdCount) / float64(n)
		continuity = clamp01(covRatio * (0.5 + 0.5*haveRatio))
	}

	// 2. 长度均匀度（0.20）：1 - min(cv, 1)
	var sum float64
	for _, sz := range sizes {
		sum += float64(sz)
	}
	mean := sum / float64(n)
	var uniformity float64
	if mean > 0 {
		var variance float64
		for _, sz := range sizes {
			diff := float64(sz) - mean
			variance += diff * diff
		}
		cv := math.Sqrt(variance/float64(n)) / mean
		uniformity = math.Max(0, 1.0-math.Min(cv, 1.0))
	}

	// 3. 数量合理性（0.15）：[total/8000, total/1500] 区间内记 1
	lo := float64(docTotalRunes) / 8000.0
	hi := float64(docTotalRunes) / 1500.0
	nf := float64(n)
	var countSanity float64
	switch {
	case hi < 1:
		// 极短文本（< 1500 字）只要识别出 1..N 合理章数给予平滑分值。
		if n >= 1 && n <= 10 {
			countSanity = 1.0
		} else {
			countSanity = clamp01(10.0 / nf)
		}
	case nf >= lo && nf <= hi:
		countSanity = 1.0
	case nf < lo:
		if lo > 0 {
			countSanity = clamp01(nf / lo)
		}
	default:
		countSanity = clamp01(hi / nf)
	}

	// 4. 标记一致性（0.15）：主骨架占比
	skelCounts := make(map[string]int, 4)
	maxSkel := 0
	for _, h := range hits {
		skelCounts[h.Skeleton]++
		if skelCounts[h.Skeleton] > maxSkel {
			maxSkel = skelCounts[h.Skeleton]
		}
	}
	coherence := float64(maxSkel) / float64(n)

	// 5. 覆盖率（0.15）：归入章节的字数 / 正文总字数
	coverage := clamp01(float64(assigned) / float64(docTotalRunes))

	total := weightContinuity*continuity +
		weightUniformity*uniformity +
		weightCount*countSanity +
		weightCoherence*coherence +
		weightCoverage*coverage

	return libricore.RuleScore{
		RuleID:     ruleID,
		Total:      round4(total),
		Continuity: round4(continuity),
		Uniformity: round4(uniformity),
		Count:      round4(countSanity),
		Coherence:  round4(coherence),
		Coverage:   round4(coverage),
	}
}

// filterNumberSequence 对纯数字标题候选施加从 1 连续递增约束。
func filterNumberSequence(hits []matchedHeading) []matchedHeading {
	if len(hits) == 0 {
		return nil
	}
	out := make([]matchedHeading, 0, len(hits))
	expected := 1
	last := 0
	for _, h := range hits {
		if h.Ordinal == nil {
			continue
		}
		num := *h.Ordinal
		endNum := headingEndOrdinal(h.Ordinal, h.OrdinalEnd)
		isNext := num == expected
		isPartSplit := num == last && last > 0 && hasPartMarker(h.Display)
		if !isNext && !isPartSplit {
			continue
		}
		if isPartSplit {
			h.Confidence = 0.94
		} else {
			h.Confidence = 0.96
			last = endNum
			expected = endNum + 1
		}
		out = append(out, h)
	}
	return out
}

func hasPartMarker(title string) bool {
	lower := strings.ToLower(title)
	return strings.Contains(lower, "上") ||
		strings.Contains(lower, "中") ||
		strings.Contains(lower, "下") ||
		strings.Contains(lower, "篇") ||
		strings.Contains(lower, "part")
}

// deriveCandidateRule 扫描候选行学习本书最高频且序号最连贯的自推导骨架规则（auto:derived）。
func deriveCandidateRule(candidates []candidateLine) *CompiledRule {
	type skelStat struct {
		prefix string
		suffix string
		count  int
		seqs   []int
	}
	stats := make(map[string]*skelStat)
	for _, c := range candidates {
		if c.RuneLen > 40 || c.HasSentenceEnd || c.CommaCount > 1 {
			continue
		}
		pref, suf := ExtractSkeleton(c.Cleaned)
		if pref == "__none__" || (pref == "" && suf == "") {
			continue
		}
		ord, ok := ExtractOrdinal(c.Cleaned)
		if !ok {
			continue
		}
		key := pref + "\x00" + suf
		st := stats[key]
		if st == nil {
			st = &skelStat{prefix: pref, suffix: suf}
			stats[key] = st
		}
		st.count++
		st.seqs = append(st.seqs, ord)
	}
	if len(stats) == 0 {
		return nil
	}

	var best *skelStat
	bestQuality := 0.0
	for _, st := range stats {
		if st.count < 3 {
			continue
		}
		ss := slices.Clone(st.seqs)
		slices.Sort(ss)
		cont := 0.0
		if len(ss) >= 2 {
			span := ss[len(ss)-1] - ss[0] + 1
			if span > 0 {
				cont = float64(countUniqueSorted(ss)) / float64(span)
			}
		}
		quality := float64(st.count) * (0.4 + 0.6*cont)
		if quality > bestQuality {
			bestQuality = quality
			best = st
		}
	}
	if best == nil {
		return nil
	}

	var sb strings.Builder
	sb.WriteString(`^[\s　]{0,4}`)
	sb.WriteString(regexEscapeLiteral(best.prefix))
	sb.WriteString(anyOrdinalExpr)
	if best.suffix != "" {
		sb.WriteString(regexEscapeLiteral(best.suffix))
	}
	sb.WriteString(`(?:$|[\s　:：、.．·\-—_（(【\[].*)$`)

	re, err := regexguard.Compile(sb.String(), regexguard.Options{})
	if err != nil {
		return nil
	}
	return &CompiledRule{
		ID:            "auto:derived",
		Level:         libricore.LevelChapter,
		Strong:        false,
		MaxTitleRunes: 50,
		Order:         999,
		IsDerived:     true,
		RawPattern:    sb.String(),
		Regex:         re,
	}
}

func regexEscapeLiteral(s string) string {
	const meta = `\.+*?()|[]{}^$`
	var sb strings.Builder
	for _, r := range s {
		if strings.ContainsRune(meta, r) {
			sb.WriteByte('\\')
		}
		sb.WriteRune(r)
	}
	return sb.String()
}

func rangeRunes(prefix []int, startLine, endLine int) int {
	if startLine < 0 {
		startLine = 0
	}
	if endLine > len(prefix)-1 {
		endLine = len(prefix) - 1
	}
	if endLine <= startLine {
		return 0
	}
	return prefix[endLine] - prefix[startLine]
}

func countUniqueSorted(sorted []int) int {
	if len(sorted) == 0 {
		return 0
	}
	uniq := 1
	for i := 1; i < len(sorted); i++ {
		if sorted[i] != sorted[i-1] {
			uniq++
		}
	}
	return uniq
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

func round4(v float64) float64 {
	return math.Round(v*10000) / 10000
}
