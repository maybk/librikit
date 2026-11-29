package outline

import (
	"context"
	"fmt"
	"io"
	"math"
	"slices"
	"strconv"
	"strings"

	"librikit/libricore"
	"librikit/libricore/textio"
)

const (
	maxGapSpan        = 5000
	hardOutlierRunes  = 50000
	minOutlierRunes   = 12000
	subSplitMinScore  = 0.5
	maxExpandedGapMsg = 20
)

// huntMissingOrdinals 在主规则递增序号子序列中定向回扫缺号，并记录跳号与异常倒退诊断。
func huntMissingOrdinals(
	ctx context.Context,
	doc *textio.Document,
	reader io.ReaderAt,
	winner *CompiledRule,
	headings []matchedHeading,
) ([]matchedHeading, []libricore.Diagnostic, error) {
	if winner == nil || len(headings) < 2 {
		return headings, nil, nil
	}

	var recovered []matchedHeading
	var diags []libricore.Diagnostic

	lastIdx := -1
	var lastStart, lastEnd int
	crossedContainer := false

	for i, h := range headings {
		if h.Kind == libricore.NodeHeading && (h.Level == libricore.LevelPart || h.Level == libricore.LevelVolume) {
			crossedContainer = true
			continue
		}
		if h.Kind != libricore.NodeHeading || h.Level != libricore.LevelChapter || h.Ordinal == nil {
			continue
		}
		ord := *h.Ordinal
		endOrd := headingEndOrdinal(h.Ordinal, h.OrdinalEnd)
		if lastIdx < 0 {
			lastIdx = i
			lastStart = ord
			lastEnd = endOrd
			crossedContainer = false
			continue
		}

		// 卷/部重置或从 1 重新编号时开启新子序列。
		if ord == 1 && (crossedContainer || lastEnd > 1) {
			lastIdx = i
			lastStart = ord
			lastEnd = endOrd
			crossedContainer = false
			continue
		}

		// 同主号插章/分段（如 第10章 -> 第10.5章 或 第10章（上）-> 第10章（下））视作续章，不报倒退或跳号。
		if ord == lastStart {
			lastIdx = i
			if endOrd > lastEnd {
				lastEnd = endOrd
			}
			crossedContainer = false
			continue
		}

		if ord < lastStart {
			if !crossedContainer {
				diags = append(diags, libricore.Diagnostic{
					Code:     libricore.DiagOutlineOrdinalReorder,
					Severity: libricore.SeverityWarning,
					Line:     h.Line,
					Params: map[string]string{
						"from": strconv.Itoa(lastEnd),
						"to":   strconv.Itoa(ord),
					},
				})
			}
			lastIdx = i
			lastStart = ord
			lastEnd = endOrd
			crossedContainer = false
			continue
		}

		gap := ord - lastEnd - 1
		if gap > 0 && gap <= maxGapSpan {
			startLine := headings[lastIdx].Line + 1
			endLine := h.Line - 1
			foundMap, err := scanRelaxedRange(ctx, doc, reader, winner, startLine, endLine, lastEnd+1, ord-1)
			if err != nil {
				return nil, nil, err
			}
			missingList := make([]int, 0, gap)
			seenRecLines := make(map[int]struct{})
			for target := lastEnd + 1; target < ord; target++ {
				if rec, ok := foundMap[target]; ok {
					if _, dup := seenRecLines[rec.Line]; !dup {
						seenRecLines[rec.Line] = struct{}{}
						recovered = append(recovered, rec)
						diags = append(diags, libricore.Diagnostic{
							Code:     libricore.DiagOutlineRecovered,
							Severity: libricore.SeverityInfo,
							Line:     rec.Line,
							Params: map[string]string{
								"ordinal": strconv.Itoa(target),
							},
						})
					}
				} else {
					missingList = append(missingList, target)
				}
			}
			if len(missingList) > 0 {
				emitOrdinalGapDiagnostics(&diags, missingList, headings[lastIdx], h)
			}
		}

		lastIdx = i
		lastStart = ord
		lastEnd = endOrd
		crossedContainer = false
	}

	if len(recovered) == 0 {
		return headings, diags, nil
	}
	merged := mergeUniqueByLine(headings, recovered)
	return merged, diags, nil
}

func scanRelaxedRange(
	ctx context.Context,
	doc *textio.Document,
	reader io.ReaderAt,
	winner *CompiledRule,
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
		matched, err := winner.matchRelaxed(cleaned)
		if err != nil {
			continue
		}
		if !matched {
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
			RuleID:     winner.ID + "#hunt",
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

func emitOrdinalGapDiagnostics(diags *[]libricore.Diagnostic, missing []int, after, before matchedHeading) {
	if len(missing) <= maxExpandedGapMsg {
		for _, m := range missing {
			*diags = append(*diags, libricore.Diagnostic{
				Code:     libricore.DiagOutlineOrdinalGap,
				Severity: libricore.SeverityWarning,
				Line:     before.Line,
				Params: map[string]string{
					"missing": strconv.Itoa(m),
					"after":   after.Display,
					"before":  before.Display,
				},
			})
		}
		return
	}
	*diags = append(*diags, libricore.Diagnostic{
		Code:     libricore.DiagOutlineOrdinalGap,
		Severity: libricore.SeverityWarning,
		Line:     before.Line,
		Params: map[string]string{
			"missing": fmt.Sprintf("%d..%d", missing[0], missing[len(missing)-1]),
			"after":   after.Display,
			"before":  before.Display,
		},
	})
}

// huntOversizedChapters 对超长章节块使用全部候选规则二次回扫，仅子切分结构分 ≥ 0.5 时采纳。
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
	for i, h := range headings {
		end := contentEndLine + 1
		if i+1 < len(headings) {
			end = headings[i+1].Line
		}
		sz := rangeRunes(lineRunesPrefix, h.Line, end)
		sizes[i] = sz
		if h.Kind == libricore.NodeHeading && h.Level == libricore.LevelChapter {
			chapterSizes = append(chapterSizes, sz)
		}
	}
	if len(chapterSizes) == 0 {
		return headings, nil, nil
	}

	mean, std, median := statsOfInts(chapterSizes)
	statThresh := mean + 2*std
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
		isOversized := sz > hardOutlierRunes ||
			(float64(sz) > statThresh && float64(sz) > 2*median && sz > minOutlierRunes)
		if !isOversized {
			continue
		}

		blockStart := h.Line + 1
		blockEnd := contentEndLine
		if i+1 < len(headings) {
			blockEnd = headings[i+1].Line - 1
		}
		subCands := sliceCandidatesInRange(candidates, blockStart, blockEnd)
		bestSub, bestScore := tryResplitBlock(doc, subCands, lineRunesPrefix, rules, h.Line, blockEnd+1, sz)
		if len(bestSub) > 0 && bestScore >= subSplitMinScore {
			for _, sub := range bestSub {
				sub.Confidence = 0.75
				sub.Recovered = true
				recovered = append(recovered, sub)
				diags = append(diags, libricore.Diagnostic{
					Code:     libricore.DiagOutlineRecovered,
					Severity: libricore.SeverityInfo,
					Line:     sub.Line,
					Params: map[string]string{
						"ordinal": ordinalString(sub.Ordinal),
					},
				})
			}
		} else {
			diags = append(diags, libricore.Diagnostic{
				Code:     libricore.DiagOutlineOversized,
				Severity: libricore.SeverityWarning,
				Line:     h.Line,
				Params: map[string]string{
					"runes": strconv.Itoa(sz),
				},
			})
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
) ([]matchedHeading, float64) {
	if len(subCands) == 0 {
		return nil, 0
	}
	var bestHits []matchedHeading
	bestScore := 0.0
	for _, r := range rules {
		if r.Level == libricore.LevelPart || r.Level == libricore.LevelVolume || r.IsSpecial {
			continue
		}
		hits := runRuleOnCandidates(doc, r, subCands)
		if r.IsNumberOnly {
			hits = filterNumberSequence(hits)
		}
		if len(hits) == 0 {
			continue
		}
		// 把当前块首部作为第 0 段纳入打分，确保与整个超长块长度对比准确。
		evalHits := make([]matchedHeading, 0, len(hits)+1)
		evalHits = append(evalHits, matchedHeading{
			Line:     blockAnchorLine,
			Skeleton: hits[0].Skeleton,
		})
		evalHits = append(evalHits, hits...)
		sc := scoreRuleCandidate(r.ID, evalHits, blockRunes, lineRunesPrefix, blockEndExclusive)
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

func statsOfInts(vals []int) (mean, std, median float64) {
	if len(vals) == 0 {
		return 0, 0, 0
	}
	sorted := slices.Clone(vals)
	slices.Sort(sorted)
	median = float64(sorted[len(sorted)/2])
	var sum float64
	for _, v := range vals {
		sum += float64(v)
	}
	mean = sum / float64(len(vals))
	var variance float64
	for _, v := range vals {
		diff := float64(v) - mean
		variance += diff * diff
	}
	std = math.Sqrt(variance / float64(len(vals)))
	return mean, std, median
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
