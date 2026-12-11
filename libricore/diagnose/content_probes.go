package diagnose

import (
	"bufio"
	"context"
	"errors"
	"io"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"librikit/libricore"
	"librikit/libricore/outline"
)

const (
	defaultMaxProbeChapters    = 12
	maxProbeBytesPerChapter    = 4 * 1024 * 1024
	maxProbeLinesPerChapter    = 40000
	maxCandidatesPerDiagnostic = 5
	maxCandidatePreviewRunes   = 80
	gapPromotionMinRunes       = 6000
	maxLocalSeqCandidates      = 256
)

type scoredCandidate struct {
	cand       libricore.DiagnosticCandidate
	splitTitle string
	level      libricore.Level
	score      float64
}

func runContentProbes(
	ctx context.Context,
	in Input,
	profile bookProfile,
	gapTargets map[int]gapProbeTarget,
	titleAuthorNoteIDs map[string]struct{},
	diags []libricore.Diagnostic,
) []libricore.Diagnostic {
	// 1. 短章正文作者感言启发式（支持增量复用未改章节的历史结果）。
	diags = appendBodyAuthorNotes(ctx, in, titleAuthorNoteIDs, diags)

	if in.OpenContent == nil || ctx.Err() != nil {
		return diags
	}

	// 2. 收集需要深扫章内疑似漏切标题的目标章（超大前言 + 超大章节 + 缺口前章，严格受预算上限保护）。
	maxProbes := in.MaxProbeChapters
	if maxProbes <= 0 {
		maxProbes = defaultMaxProbeChapters
	}

	diagByNode := make(map[string]int)
	for i, d := range diags {
		if d.Code == libricore.DiagOutlineOversized || d.Code == libricore.DiagOutlineOversizedFrontMatter {
			diagByNode[d.NodeID] = i
		}
	}

	type probeJob struct {
		entryIdx int
		priority int // 越小越优先
		runes    int
		gap      *gapProbeTarget
		hasDiag  bool
	}
	seenEntry := make(map[int]bool)
	jobs := make([]probeJob, 0, 16)

	for i, e := range in.Entries {
		if idx, exists := diagByNode[e.ID]; exists {
			prio := 1
			if diags[idx].Code == libricore.DiagOutlineOversizedFrontMatter {
				prio = 0
			}
			var gt *gapProbeTarget
			if g, ok := gapTargets[i]; ok {
				gt = &g
			}
			seenEntry[i] = true
			jobs = append(jobs, probeJob{entryIdx: i, priority: prio, runes: e.Runes, gap: gt, hasDiag: true})
		}
	}
	sparseBook := isSparseBook(profile)
	for entryIdx, g := range gapTargets {
		if seenEntry[entryIdx] || entryIdx < 0 || entryIdx >= len(in.Entries) {
			continue
		}
		e := in.Entries[entryIdx]
		if e.Runes < gapPromotionMinRunes {
			continue
		}
		gCopy := g
		seenEntry[entryIdx] = true
		jobs = append(jobs, probeJob{entryIdx: entryIdx, priority: 2, runes: e.Runes, gap: &gCopy, hasDiag: false})
	}
	// 全书稀疏漏切时（自身中位数已被大章污染），额外探查所有 >= 12,000 字的章节以防漏报。
	if sparseBook {
		for i, e := range in.Entries {
			if seenEntry[i] || isStructuralContainer(e) || e.Runes < outline.SmallSampleOutlierRunes {
				continue
			}
			seenEntry[i] = true
			jobs = append(jobs, probeJob{entryIdx: i, priority: 2, runes: e.Runes, hasDiag: false})
		}
	}

	slices.SortFunc(jobs, func(a, b probeJob) int {
		if a.priority != b.priority {
			return a.priority - b.priority
		}
		return b.runes - a.runes
	})
	if len(jobs) > maxProbes {
		jobs = jobs[:maxProbes]
	}

	probeRules := outline.BuiltinProbeRules()
	if len(in.ExtraProbeRules) > 0 {
		combined := make([]*outline.CompiledRule, 0, len(in.ExtraProbeRules)+len(probeRules))
		for _, r := range in.ExtraProbeRules {
			if r != nil {
				combined = append(combined, r)
			}
		}
		probeRules = append(combined, probeRules...)
	}
	for _, job := range jobs {
		if ctx.Err() != nil {
			break
		}
		e := in.Entries[job.entryIdx]
		if in.BodyCheckIDs != nil {
			if _, dirty := in.BodyCheckIDs[e.ID]; !dirty {
				if prev, ok := in.PreservedProbes[e.ID]; ok {
					applyPreservedProbe(&diags, diagByNode, e, profile, prev)
					continue
				}
				if !job.hasDiag {
					continue
				}
			}
		}
		cands := probeChapterCandidates(ctx, in.OpenContent, e, probeRules, job.gap)
		if len(cands) == 0 {
			continue
		}
		if diagIdx, ok := diagByNode[e.ID]; ok {
			attachCandidates(&diags[diagIdx], cands)
			continue
		}
		// 缺口前驱章或稀疏书大章虽未触发常规字数阈值，但正文探针命中高置信候选标题，自动晋升告警。
		promoted := promoteOversizedDiagnostic(e, profile)
		attachCandidates(&promoted, cands)
		diags = append(diags, promoted)
	}
	return diags
}

func promoteOversizedDiagnostic(e Entry, profile bookProfile) libricore.Diagnostic {
	if e.Kind == libricore.NodeFrontMatter {
		return buildOversizedFrontMatterDiagnostic(e, e.Runes)
	}
	return buildOversizedDiagnostic(e, profile)
}

func applyPreservedProbe(
	diags *[]libricore.Diagnostic,
	diagByNode map[string]int,
	e Entry,
	profile bookProfile,
	prev PreservedProbe,
) {
	if len(prev.Candidates) == 0 {
		return
	}
	var target *libricore.Diagnostic
	if diagIdx, ok := diagByNode[e.ID]; ok {
		target = &(*diags)[diagIdx]
	} else {
		*diags = append(*diags, promoteOversizedDiagnostic(e, profile))
		target = &(*diags)[len(*diags)-1]
	}
	target.Candidates = slices.Clone(prev.Candidates)
	if target.Line < 0 {
		target.Line = prev.Candidates[0].Line
	}
	if target.Params == nil {
		target.Params = make(map[string]string, 2)
	}
	target.Params["candidateCount"] = strconv.Itoa(len(prev.Candidates))
	for _, a := range prev.Actions {
		if a.Kind == libricore.DiagActionSplitAtLine {
			target.Actions = append(target.Actions, a)
		}
	}
}

func attachCandidates(d *libricore.Diagnostic, hits []scoredCandidate) {
	if len(hits) == 0 {
		return
	}
	cands := make([]libricore.DiagnosticCandidate, len(hits))
	for i, h := range hits {
		cands[i] = h.cand
	}
	d.Candidates = cands
	if d.Line < 0 {
		d.Line = cands[0].Line
	}
	if d.Params == nil {
		d.Params = make(map[string]string, 2)
	}
	d.Params["candidateCount"] = strconv.Itoa(len(cands))
	for _, h := range hits {
		title := h.splitTitle
		if title == "" {
			title = outline.CleanDisplayTitle(h.cand.Text)
		}
		lvl := h.level
		if !lvl.Valid() {
			lvl = libricore.LevelChapter
		}
		d.Actions = append(d.Actions, libricore.DiagnosticAction{
			Kind:  libricore.DiagActionSplitAtLine,
			Line:  h.cand.Line,
			Title: title,
			Level: lvl,
		})
	}
}

func probeChapterCandidates(
	ctx context.Context,
	opener ContentOpener,
	entry Entry,
	rules []*outline.CompiledRule,
	gap *gapProbeTarget,
) []scoredCandidate {
	rc, err := opener(ctx, entry)
	if err != nil || rc == nil {
		return nil
	}
	defer func() { _ = rc.Close() }()

	br := bufio.NewReaderSize(io.LimitReader(rc, maxProbeBytesPerChapter), 16*1024)
	var strongHits []scoredCandidate
	deferredSeq := make(map[string][]scoredCandidate)
	var layoutHits []scoredCandidate

	prevBlank := true
	lineNo := 0
	var pendingLayout *scoredCandidate

	for lineNo < maxProbeLinesPerChapter {
		if lineNo%2048 == 0 && ctx.Err() != nil {
			break
		}
		rawLine, readErr := br.ReadString('\n')
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			break
		}
		trimmed := strings.TrimRight(rawLine, "\r\n")
		cleaned := strings.TrimSpace(outline.StripInvisible(trimmed))
		isBlank := cleaned == ""

		// 补确认上一行孤立短行是否后接空行。
		if pendingLayout != nil {
			if isBlank {
				layoutHits = append(layoutHits, *pendingLayout)
			}
			pendingLayout = nil
		}

		// 跳过正文第 0 行（与 SplitChapter 约束对齐，避免切出空首段或对 front_matter 越界）。
		canSplitAt := lineNo > 0
		if !isBlank && canSplitAt && utf8.RuneCountInString(cleaned) <= outline.DefaultMaxTitleRunes && !outline.IsNoiseLine(cleaned) {
			if sc, deferred, ok := scoreCandidateLine(lineNo, cleaned, prevBlank, rules, gap); ok {
				if deferred {
					deferredSeq[sc.cand.RuleID] = append(deferredSeq[sc.cand.RuleID], sc)
				} else {
					strongHits = append(strongHits, sc)
				}
			} else if prevBlank && looksLikeIsolatedHeading(cleaned) {
				pendingLayout = &scoredCandidate{
					cand: libricore.DiagnosticCandidate{
						Line:   lineNo,
						Text:   truncateRunes(cleaned, maxCandidatePreviewRunes),
						RuleID: "heuristic:layout",
					},
					splitTitle: outline.CleanDisplayTitle(cleaned),
					level:      libricore.LevelChapter,
					score:      0.65,
				}
			}
		}

		prevBlank = isBlank
		lineNo++
		if errors.Is(readErr, io.EOF) {
			break
		}
	}

	// 兼容无空行排版的中文 TXT：纯数字/中文数字标题若在章内构成连续递增序列，同样晋升为可信候选。
	for _, seqCandidates := range deferredSeq {
		if seq := extractLocalOrderedSequence(seqCandidates); len(seq) >= 2 {
			strongHits = append(strongHits, seq...)
		}
	}

	chosen := strongHits
	if len(chosen) == 0 && len(layoutHits) >= 2 {
		chosen = filterSpacedLayoutCandidates(layoutHits)
	}
	if len(chosen) == 0 {
		return nil
	}

	// 按置信度降序取前 maxCandidatesPerDiagnostic 条，再按行号升序返回便于阅读与拆章。
	slices.SortStableFunc(chosen, func(a, b scoredCandidate) int {
		if a.score != b.score {
			if a.score > b.score {
				return -1
			}
			return 1
		}
		return a.cand.Line - b.cand.Line
	})
	if len(chosen) > maxCandidatesPerDiagnostic {
		chosen = chosen[:maxCandidatesPerDiagnostic]
	}
	slices.SortFunc(chosen, func(a, b scoredCandidate) int {
		return a.cand.Line - b.cand.Line
	})
	return chosen
}
