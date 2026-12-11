package outline

import (
	"slices"
	"strings"

	"librikit/libricore"
	"librikit/libricore/internal/regexguard"
)

// ComputeLISIndices 以 O(N log N) 计算严格递增最长子序列的下标列表。
// 遇到重复值时优先保留首次出现的索引，确保同号重复章中的正主留在主干上、后续重号/分部归类为非主干。
func ComputeLISIndices(nums []int) []int {
	n := len(nums)
	if n == 0 {
		return nil
	}
	tails := make([]int, 0, n)
	tailIdx := make([]int, 0, n)
	prev := make([]int, n)
	for i := range prev {
		prev[i] = -1
	}

	for i, v := range nums {
		pos, found := slices.BinarySearch(tails, v)
		if found {
			// 保持首次出现的正主索引，不让后续重号覆盖 LIS 主干。
			continue
		}
		if pos == len(tails) {
			tails = append(tails, v)
			tailIdx = append(tailIdx, i)
		} else {
			tails[pos] = v
			tailIdx[pos] = i
		}
		if pos > 0 {
			prev[i] = tailIdx[pos-1]
		}
	}

	res := make([]int, len(tails))
	cur := tailIdx[len(tailIdx)-1]
	for k := len(res) - 1; k >= 0; k-- {
		res[k] = cur
		cur = prev[cur]
	}
	return res
}

// filterOrderedSequence 对纯数字或纯中文数字标题施加连续递增序列约束。
// expectedStart >= 1 时要求从 expectedStart 起步；expectedStart <= 0 时自动挑选最长的连续递增子链（至少 2 项）。
func filterOrderedSequence(hits []matchedHeading, expectedStart int) []matchedHeading {
	if len(hits) == 0 {
		return nil
	}
	if expectedStart > 0 {
		return collectContiguousFrom(hits, expectedStart)
	}
	var best []matchedHeading
	tried := make(map[int]struct{}, len(hits))
	for _, h := range hits {
		if h.Ordinal == nil || *h.Ordinal <= 0 {
			continue
		}
		st := *h.Ordinal
		if _, seen := tried[st]; seen {
			continue
		}
		tried[st] = struct{}{}
		seq := collectContiguousFrom(hits, st)
		if len(seq) >= 2 && len(seq) > len(best) {
			best = seq
		}
	}
	return best
}

func collectContiguousFrom(hits []matchedHeading, startOrd int) []matchedHeading {
	out := make([]matchedHeading, 0, len(hits))
	expected := startOrd
	last := 0
	for _, h := range hits {
		if h.Ordinal == nil {
			continue
		}
		num := *h.Ordinal
		endNum := headingEndOrdinal(h.Ordinal, h.OrdinalEnd)
		isNext := num == expected
		isPartSplit := num == last && last > 0 && HasPartMarker(h.Display)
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
	sb.WriteString(`(?:$|[\s　:：、.．·\-—_（(【\[「『《“].*)$`)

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
