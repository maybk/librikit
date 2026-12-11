package outline

import (
	"context"
	"io"
	"slices"
	"strconv"
	"strings"

	"librikit/libricore"
	"librikit/libricore/textio"
)

const (
	maxGapSpan       = 5000
	subSplitMinScore = 0.50
)

type chapterAnchor struct {
	headingIdx int
	ordinal    int
	endOrdinal int
}

// huntMissingOrdinals 基于分段 LIS 主干定位真实序号缺口，先以放宽主规则再以高置信备选规则定向补抓缺章。
// 仅产出过程事实诊断（outline.recovered）；跳号与乱序诊断统一交由 libricore/diagnose 审计。
func huntMissingOrdinals(
	ctx context.Context,
	doc *textio.Document,
	reader io.ReaderAt,
	winner *CompiledRule,
	allRules []*CompiledRule,
	headings []matchedHeading,
) ([]matchedHeading, []libricore.Diagnostic, error) {
	if winner == nil || len(headings) < 2 {
		return headings, nil, nil
	}

	fallbackRules := selectGapFallbackRules(winner, allRules)
	segments := splitOrdinalSegments(headings)

	var recovered []matchedHeading
	var diags []libricore.Diagnostic
	seenRecLines := make(map[int]struct{})

	for _, seg := range segments {
		if len(seg) < 2 {
			continue
		}
		ords := make([]int, len(seg))
		for i, a := range seg {
			ords[i] = a.ordinal
		}
		lisIdx := ComputeLISIndices(ords)
		if len(lisIdx) < 2 {
			continue
		}
		for k := 1; k < len(lisIdx); k++ {
			prev := seg[lisIdx[k-1]]
			cur := seg[lisIdx[k]]
			gap := cur.ordinal - prev.endOrdinal - 1
			if gap <= 0 || gap > maxGapSpan {
				continue
			}
			startLine := headings[prev.headingIdx].Line + 1
			endLine := headings[cur.headingIdx].Line - 1
			foundMap, err := scanGapRange(ctx, doc, reader, winner, fallbackRules, startLine, endLine, prev.endOrdinal+1, cur.ordinal-1)
			if err != nil {
				return nil, nil, err
			}
			for target := prev.endOrdinal + 1; target < cur.ordinal; target++ {
				rec, ok := foundMap[target]
				if !ok {
					continue
				}
				if _, dup := seenRecLines[rec.Line]; dup {
					continue
				}
				seenRecLines[rec.Line] = struct{}{}
				recovered = append(recovered, rec)
				diags = append(diags, libricore.Diagnostic{
					Code:     libricore.DiagOutlineRecovered,
					Severity: libricore.SeverityInfo,
					Scope:    libricore.ScopeChapter,
					Source:   libricore.SourceOutline,
					Line:     rec.Line,
					Params: map[string]string{
						"ordinal": strconv.Itoa(target),
					},
				})
			}
		}
	}

	if len(recovered) == 0 {
		return headings, diags, nil
	}
	return mergeUniqueByLine(headings, recovered), diags, nil
}

func selectGapFallbackRules(winner *CompiledRule, allRules []*CompiledRule) []*CompiledRule {
	out := make([]*CompiledRule, 0, len(allRules))
	for _, r := range allRules {
		if r == nil || r.ID == winner.ID {
			continue
		}
		if r.Level != libricore.LevelChapter || r.IsSpecial || r.RequiresOrderedSeq {
			continue
		}
		out = append(out, r)
	}
	return out
}

func splitOrdinalSegments(headings []matchedHeading) [][]chapterAnchor {
	var segments [][]chapterAnchor
	var cur []chapterAnchor
	flush := func() {
		if len(cur) > 0 {
			segments = append(segments, cur)
			cur = nil
		}
	}

	for i, h := range headings {
		if h.Kind == libricore.NodeHeading && (h.Level == libricore.LevelPart || h.Level == libricore.LevelVolume) {
			// 若跨卷后章节延续顺编号（如 第一卷 1..50 -> 第二卷 52..100），保持连续段以便补抓跨卷缺章。
			if len(cur) > 0 {
				nextOrd := nextChapterOrdinal(headings, i, true)
				if nextOrd > anchorSegmentTailOrdinal(cur) {
					continue
				}
			}
			flush()
			continue
		}
		if h.Kind != libricore.NodeHeading || h.Level != libricore.LevelChapter || h.Ordinal == nil {
			continue
		}
		ord := *h.Ordinal
		endOrd := headingEndOrdinal(h.Ordinal, h.OrdinalEnd)
		// 仅在后续紧跟递增序号（如 1 -> 2）时才视作合法重编号分段，避免正文误切孤立"第一章"截断主干。
		if len(cur) > 0 && ord == 1 && cur[len(cur)-1].endOrdinal > 1 && nextChapterOrdinal(headings, i, false) == 2 {
			flush()
		}
		cur = append(cur, chapterAnchor{headingIdx: i, ordinal: ord, endOrdinal: endOrd})
	}
	flush()
	return segments
}

func anchorSegmentTailOrdinal(seg []chapterAnchor) int {
	ords := make([]int, len(seg))
	for i, a := range seg {
		ords[i] = a.ordinal
	}
	lis := ComputeLISIndices(ords)
	if len(lis) == 0 {
		return seg[len(seg)-1].endOrdinal
	}
	return seg[lis[len(lis)-1]].endOrdinal
}

func nextChapterOrdinal(headings []matchedHeading, from int, skipContainers bool) int {
	for i := from + 1; i < len(headings); i++ {
		h := headings[i]
		if h.Kind == libricore.NodeHeading && (h.Level == libricore.LevelPart || h.Level == libricore.LevelVolume) {
			if skipContainers {
				continue
			}
			return -1
		}
		if h.Kind == libricore.NodeHeading && h.Level == libricore.LevelChapter && h.Ordinal != nil {
			return *h.Ordinal
		}
	}
	return -1
}

func scanGapRange(
	ctx context.Context,
	doc *textio.Document,
	reader io.ReaderAt,
	winner *CompiledRule,
	fallbackRules []*CompiledRule,
	startLine, endLine, minOrd, maxOrd int,
) (map[int]matchedHeading, error) {
	found := make(map[int]matchedHeading)
	if startLine > endLine {
		return found, nil
	}
	for lineNo := startLine; lineNo <= endLine; lineNo++ {
		if lineNo%4096 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, libricore.WrapError(libricore.CodeCanceled, "gap hunt canceled", err)
			}
		}
		ln, ok := doc.Line(lineNo)
		if !ok || ln.Blank || ln.Continuation {
			continue
		}
		if ln.ContentEnd-ln.Start > int64(DefaultMaxTitleRunes*4+64) {
			continue
		}
		raw, err := doc.ReadLineAt(reader, lineNo)
		if err != nil {
			return nil, err
		}
		cleaned := strings.TrimSpace(StripInvisible(raw))
		if cleaned == "" || isNoiseLine(cleaned) {
			continue
		}
		ord, ordEnd, okOrd := ExtractOrdinalRange(cleaned)
		if !okOrd || ord < minOrd || ord > maxOrd {
			continue
		}
		if _, already := found[ord]; already {
			continue
		}

		matchedRuleID := ""
		matched, err := winner.matchRelaxed(cleaned)
		if err == nil && matched {
			matchedRuleID = winner.ID + "#hunt"
		} else if cand, okCand := inspectCandidateLine(lineNo, raw, DefaultMaxTitleRunes); okCand {
			for _, fb := range fallbackRules {
				if fbOK, fbErr := fb.matchCandidate(cand); fbErr == nil && fbOK {
					matchedRuleID = fb.ID + "#hunt"
					break
				}
			}
		}
		if matchedRuleID == "" {
			continue
		}

		ordVal := ord
		pref, suf := ExtractSkeleton(cleaned)
		rec := matchedHeading{
			Line:       lineNo,
			StartByte:  ln.Start,
			Raw:        raw,
			Display:    CleanDisplayTitle(raw),
			Ordinal:    &ordVal,
			OrdinalEnd: ordEnd,
			Level:      winner.Level,
			Kind:       libricore.NodeHeading,
			RuleID:     matchedRuleID,
			Confidence: 0.7,
			Skeleton:   pref + "\x00" + suf,
			Recovered:  true,
		}
		found[ord] = rec
		if ordEnd != nil && *ordEnd > ord && *ordEnd-ord <= maxCombinedChapterSpan {
			for covered := ord + 1; covered <= *ordEnd && covered <= maxOrd; covered++ {
				if _, exists := found[covered]; !exists {
					found[covered] = rec
				}
			}
		}
	}
	return found, nil
}

// huntOversizedChapters 使用稳健离群统计筛选超长章，尝试全部规则与局部自推导规则二次切分。
// 仅产出补回章节的 outline.recovered；未拆开的超长章由 libricore/diagnose 统一审计并探查线索。
func huntOversizedChapters(
	ctx context.Context,
	doc *textio.Document,
	candidates []candidateLine,
	lineRunesPrefix []int,
	rules []*CompiledRule,
	headings []matchedHeading,
	contentEndLine int,
) ([]matchedHeading, []libricore.Diagnostic, error) {
	if len(headings) == 0 {
		return headings, nil, nil
	}

	sizes := make([]int, len(headings))
	chapterSizes := make([]int, 0, len(headings))
	sectionSizes := make([]int, 0, len(headings))
	for i, h := range headings {
		end := contentEndLine + 1
		if i+1 < len(headings) {
			end = headings[i+1].Line
		}
		sz := rangeRunes(lineRunesPrefix, h.Line, end)
		sizes[i] = sz
		if h.Kind == libricore.NodeHeading {
			switch h.Level {
			case libricore.LevelChapter:
				chapterSizes = append(chapterSizes, sz)
			case libricore.LevelSection:
				sectionSizes = append(sectionSizes, sz)
			}
		}
	}
	leafSizes := chapterSizes
	if len(leafSizes) == 0 {
		leafSizes = sectionSizes
	}
	if len(leafSizes) == 0 {
		return headings, nil, nil
	}

	sizeProfile := ComputeRobustSizeProfile(leafSizes)
	sparseBook := sizeProfile.LargeCount >= 2 && float64(sizeProfile.LargeCount)/float64(sizeProfile.Count) >= 0.35
	var recovered []matchedHeading
	var diags []libricore.Diagnostic

	for i, h := range headings {
		if err := ctx.Err(); err != nil {
			return nil, nil, libricore.WrapError(libricore.CodeCanceled, "oversized hunt canceled", err)
		}
		if h.Kind == libricore.NodeHeading && (h.Level == libricore.LevelPart || h.Level == libricore.LevelVolume) {
			continue
		}
		sz := sizes[i]
		if !sizeProfile.IsOversized(sz, sparseBook) {
			continue
		}

		blockStart := h.Line + 1
		blockEnd := contentEndLine
		if i+1 < len(headings) {
			blockEnd = headings[i+1].Line - 1
		}
		expectedStart := 0
		if h.Ordinal != nil {
			expectedStart = headingEndOrdinal(h.Ordinal, h.OrdinalEnd) + 1
		}
		subCands := sliceCandidatesInRange(candidates, blockStart, blockEnd)
		bestSub, bestScore := tryResplitBlock(doc, subCands, lineRunesPrefix, rules, h.Line, blockEnd+1, sz, expectedStart)
		if len(bestSub) > 0 && bestScore >= subSplitMinScore {
			for _, sub := range bestSub {
				sub.Confidence = 0.75
				sub.Recovered = true
				recovered = append(recovered, sub)
				diags = append(diags, libricore.Diagnostic{
					Code:     libricore.DiagOutlineRecovered,
					Severity: libricore.SeverityInfo,
					Scope:    libricore.ScopeChapter,
					Source:   libricore.SourceOutline,
					Line:     sub.Line,
					Params: map[string]string{
						"ordinal": ordinalString(sub.Ordinal),
					},
				})
			}
		}
	}

	if len(recovered) == 0 {
		return headings, diags, nil
	}
	return mergeUniqueByLine(headings, recovered), diags, nil
}

func tryResplitBlock(
	doc *textio.Document,
	subCands []candidateLine,
	lineRunesPrefix []int,
	rules []*CompiledRule,
	blockAnchorLine int,
	blockEndExclusive int,
	blockRunes int,
	expectedStart int,
) ([]matchedHeading, float64) {
	if len(subCands) == 0 {
		return nil, 0
	}
	evalRules := make([]*CompiledRule, 0, len(rules)+1)
	for _, r := range rules {
		if r.Level == libricore.LevelPart || r.Level == libricore.LevelVolume || r.IsSpecial {
			continue
		}
		evalRules = append(evalRules, r)
	}
	if derived := deriveCandidateRule(subCands); derived != nil {
		evalRules = append(evalRules, derived)
	}

	var bestHits []matchedHeading
	bestScore := 0.0
	for _, r := range evalRules {
		hits := runRuleOnCandidates(doc, r, subCands)
		if r.RequiresOrderedSeq {
			seqHits := filterOrderedSequence(hits, expectedStart)
			if len(seqHits) == 0 && expectedStart > 1 {
				seqHits = filterOrderedSequence(hits, 0)
			}
			hits = seqHits
		}
		if len(hits) == 0 {
			continue
		}
		sc := scoreSubSplit(r.ID, hits, blockRunes, lineRunesPrefix, blockAnchorLine, blockEndExclusive)
		if sc.Total > bestScore {
			bestScore = sc.Total
			bestHits = hits
		}
	}
	return bestHits, bestScore
}

func sliceCandidatesInRange(candidates []candidateLine, startLine, endLine int) []candidateLine {
	lo, _ := slices.BinarySearchFunc(candidates, startLine, func(c candidateLine, target int) int {
		return c.Index - target
	})
	hi, _ := slices.BinarySearchFunc(candidates, endLine+1, func(c candidateLine, target int) int {
		return c.Index - target
	})
	if lo >= hi {
		return nil
	}
	return candidates[lo:hi]
}

func mergeUniqueByLine(base, extra []matchedHeading) []matchedHeading {
	seen := make(map[int]struct{}, len(base)+len(extra))
	out := make([]matchedHeading, 0, len(base)+len(extra))
	for _, h := range base {
		seen[h.Line] = struct{}{}
		out = append(out, h)
	}
	for _, h := range extra {
		if _, dup := seen[h.Line]; dup {
			continue
		}
		seen[h.Line] = struct{}{}
		out = append(out, h)
	}
	slices.SortFunc(out, func(a, b matchedHeading) int {
		return a.Line - b.Line
	})
	return out
}

func ordinalString(ord *int) string {
	if ord == nil {
		return ""
	}
	return strconv.Itoa(*ord)
}
