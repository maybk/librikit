package outline

import (
	"math"
	"slices"

	"librikit/libricore"
)

// 五维结构评分权重与健康阈值。
const (
	weightContinuity = 0.35
	weightUniformity = 0.20
	weightCount      = 0.15
	weightCoherence  = 0.15
	weightCoverage   = 0.15

	lowStructureScoreThreshold = 0.5
	healthyChapterCapRunes     = 25000
	oversizedExcessWeight      = 0.20
	smallSampleDocRunes        = 20000

	// 稳健超大章节共享阈值（outline 超长回扫与 diagnose 审计共用单一事实源）。
	HardOutlierRunes        = 40000
	MinOutlierRunes         = 8000
	SmallSampleOutlierRunes = 12000
	LargeChapterRunes       = 15000
	ShortChapterRunes       = 300
)

// RobustSizeProfile 封装叶级章节字数分布的稳健统计画像（基于 50% 崩溃点 MAD，免疫多章污染掩蔽）。
type RobustSizeProfile struct {
	Count       int
	Avg         float64
	Median      float64
	MAD         float64
	RobustSigma float64
	RobustUpper float64
	SmallSample bool
	LargeCount  int // > LargeChapterRunes 的叶级章数
	ShortCount  int // < ShortChapterRunes 的叶级章数
}

// ComputeRobustSizeProfile 计算叶级章节字数的稳健统计分布画像（供 outline 回扫与 diagnose 复用）。
func ComputeRobustSizeProfile(sizes []int) RobustSizeProfile {
	n := len(sizes)
	if n == 0 {
		return RobustSizeProfile{}
	}
	p := RobustSizeProfile{
		Count:       n,
		SmallSample: n < 4,
	}
	var sum int
	for _, sz := range sizes {
		sum += sz
		if sz > LargeChapterRunes {
			p.LargeCount++
		}
		if sz < ShortChapterRunes {
			p.ShortCount++
		}
	}
	p.Avg = float64(sum) / float64(n)

	sorted := slices.Clone(sizes)
	slices.Sort(sorted)
	p.Median = medianIntSorted(sorted)

	devs := make([]float64, n)
	for i, v := range sorted {
		devs[i] = math.Abs(float64(v) - p.Median)
	}
	slices.Sort(devs)
	p.MAD = medianFloatSorted(devs)
	// 采用 MAD（50% 崩溃点）与 0.25*median 下限，避免 IQR（25% 崩溃点）在多章漏切时产生掩蔽效应。
	p.RobustSigma = math.Max(1.4826*p.MAD, 0.25*p.Median)
	p.RobustUpper = math.Max(2.2*p.Median, p.Median+3.0*p.RobustSigma)
	return p
}

// IsOversized 判断给定字数在当前书籍分布下是否构成显著超大章节。
// forceSmallSample 允许稀疏漏切书（中位数自身已被大章污染）按小样本绝对阈值兜底。
func (p RobustSizeProfile) IsOversized(runes int, forceSmallSample bool) bool {
	if runes > HardOutlierRunes {
		return true
	}
	if p.Count == 0 {
		return false
	}
	if p.SmallSample || forceSmallSample {
		return runes > SmallSampleOutlierRunes
	}
	return runes > MinOutlierRunes && float64(runes) > p.RobustUpper && float64(runes) > 2.2*p.Median
}

func medianIntSorted(sorted []int) float64 {
	n := len(sorted)
	if n == 0 {
		return 0
	}
	if n%2 == 1 {
		return float64(sorted[n/2])
	}
	return 0.5 * float64(sorted[n/2-1]+sorted[n/2])
}

func medianFloatSorted(sorted []float64) float64 {
	n := len(sorted)
	if n == 0 {
		return 0
	}
	if n%2 == 1 {
		return sorted[n/2]
	}
	return 0.5 * (sorted[n/2-1] + sorted[n/2])
}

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

	sizes := make([]int, n)
	effectiveAssigned := 0.0
	for i, h := range hits {
		endLine := totalLines
		if i+1 < n {
			endLine = hits[i+1].Line
		}
		sz := rangeRunes(lineRunesPrefix, h.Line, endLine)
		sizes[i] = sz
		if sz <= healthyChapterCapRunes {
			effectiveAssigned += float64(sz)
		} else {
			effectiveAssigned += float64(healthyChapterCapRunes) + float64(sz-healthyChapterCapRunes)*oversizedExcessWeight
		}
	}

	continuity := scoreContinuity(hits, docTotalRunes)
	uniformity := scoreUniformity(sizes)

	lo := float64(docTotalRunes) / 10000.0
	hi := float64(docTotalRunes) / 1000.0
	nf := float64(n)
	var countSanity float64
	switch {
	case hi < 1:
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

	skelCounts := make(map[string]int, 4)
	maxSkel := 0
	for _, h := range hits {
		skelCounts[h.Skeleton]++
		if skelCounts[h.Skeleton] > maxSkel {
			maxSkel = skelCounts[h.Skeleton]
		}
	}
	coherence := float64(maxSkel) / float64(n)
	coverage := clamp01(effectiveAssigned / float64(docTotalRunes))

	total := weightContinuity*continuity +
		weightUniformity*uniformity +
		weightCount*countSanity +
		weightCoherence*coherence +
		weightCoverage*coverage

	// 严重稀疏门控：大书仅切出极少巨章时，防止等长/同骨架白嫖虚假高分。
	if countSanity < 0.25 && coverage < 0.55 {
		total *= 0.45 + 0.55*coverage
	}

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

func scoreContinuity(hits []matchedHeading, docTotalRunes int) float64 {
	n := len(hits)
	seqsRaw := make([]int, 0, n)
	hasOrdCount := 0
	for _, h := range hits {
		if h.Ordinal == nil {
			continue
		}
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
	if len(seqsRaw) < 2 {
		return 0.3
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
		if len(filtered) >= 2 {
			seqs = filtered
		}
	}

	lisTotal := 0
	segStart := 0
	for i := 1; i < len(seqs); i++ {
		if seqs[i] == 1 && seqs[i-1] > 1 && i+1 < len(seqs) && seqs[i+1] > 1 {
			lisTotal += len(ComputeLISIndices(seqs[segStart:i]))
			segStart = i
		}
	}
	lisTotal += len(ComputeLISIndices(seqs[segStart:]))
	monotonicity := clamp01(float64(lisTotal) / float64(len(seqs)))

	ss := slices.Clone(seqs)
	slices.Sort(ss)
	span := ss[len(ss)-1] - ss[0] + 1
	uniq := countUniqueSorted(ss)
	covRatio := 0.0
	if span > 0 {
		covRatio = float64(uniq) / float64(span)
	}
	haveRatio := float64(hasOrdCount) / float64(n)
	cont := clamp01(covRatio * (0.35 + 0.65*monotonicity) * (0.5 + 0.5*haveRatio))
	if hasOrdCount <= 2 && docTotalRunes > smallSampleDocRunes && cont > 0.65 {
		cont = 0.65
	}
	return cont
}

func scoreUniformity(sizes []int) float64 {
	n := len(sizes)
	if n == 0 {
		return 0
	}
	var sum float64
	for _, sz := range sizes {
		sum += float64(sz)
	}
	mean := sum / float64(n)
	if mean <= 0 {
		return 0
	}
	var variance float64
	for _, sz := range sizes {
		diff := float64(sz) - mean
		variance += diff * diff
	}
	cv := math.Sqrt(variance/float64(n)) / mean
	cvScore := math.Max(0, 1.0-math.Min(cv, 1.0))
	if n < 4 {
		return cvScore
	}
	sorted := slices.Clone(sizes)
	slices.Sort(sorted)
	median := medianIntSorted(sorted)
	if median <= 0 {
		return cvScore
	}
	q1 := float64(sorted[n/4])
	q3 := float64(sorted[(3*n)/4])
	iqrRatio := (q3 - q1) / median
	robustScore := math.Max(0, 1.0-math.Min(iqrRatio, 1.0))
	return 0.5*cvScore + 0.5*robustScore
}

// scoreSubSplit 专用于评估超长块内部子切分质量（避免全书级章数/锚点偏差误拒合法子章）。
func scoreSubSplit(
	ruleID string,
	subHits []matchedHeading,
	blockRunes int,
	lineRunesPrefix []int,
	blockAnchorLine int,
	blockEndExclusive int,
) libricore.RuleScore {
	if len(subHits) == 0 || blockRunes <= 0 {
		return libricore.RuleScore{RuleID: ruleID}
	}
	segStarts := make([]int, 0, len(subHits)+1)
	segStarts = append(segStarts, blockAnchorLine)
	for _, h := range subHits {
		segStarts = append(segStarts, h.Line)
	}
	sizes := make([]int, len(segStarts))
	minSeg := blockRunes
	for i, st := range segStarts {
		end := blockEndExclusive
		if i+1 < len(segStarts) {
			end = segStarts[i+1]
		}
		sz := rangeRunes(lineRunesPrefix, st, end)
		sizes[i] = sz
		if sz < minSeg {
			minSeg = sz
		}
	}
	avgSeg := float64(blockRunes) / float64(len(sizes))
	if avgSeg < 350 {
		return libricore.RuleScore{RuleID: ruleID, Total: 0.15}
	}

	cont := scoreContinuity(subHits, blockRunes)
	if len(subHits) == 1 && subHits[0].Ordinal != nil {
		cont = 0.65
	}
	unif := scoreUniformity(sizes)
	skelCounts := make(map[string]int, 2)
	maxSkel := 0
	for _, h := range subHits {
		skelCounts[h.Skeleton]++
		if skelCounts[h.Skeleton] > maxSkel {
			maxSkel = skelCounts[h.Skeleton]
		}
	}
	coh := float64(maxSkel) / float64(len(subHits))
	maxSeg := 0
	for _, sz := range sizes {
		if sz > maxSeg {
			maxSeg = sz
		}
	}
	reduction := clamp01(1.0 - float64(maxSeg)/float64(blockRunes))
	if minSeg < 80 {
		reduction *= 0.5
	}
	total := 0.35*cont + 0.25*unif + 0.20*coh + 0.20*clamp01(reduction*1.6)
	return libricore.RuleScore{
		RuleID:     ruleID,
		Total:      round4(total),
		Continuity: round4(cont),
		Uniformity: round4(unif),
		Coherence:  round4(coh),
		Coverage:   1.0,
	}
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
