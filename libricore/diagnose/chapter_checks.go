package diagnose

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"librikit/libricore"
	"librikit/libricore/outline"
)

const (
	tocClusterMinCount       = 5
	tocClusterMaxBodyRunes   = 40
	maxDuplicatePerTitleKey  = 3
	proseTitleMinRunes       = 20
	proseTitleMaxCommaNormal = 2
)

var commonRepeatableSpecialTitles = map[string]bool{
	"序": true, "序章": true, "序言": true, "楔子": true, "引子": true,
	"前言": true, "后记": true, "尾声": true, "终章": true, "番外": true,
	"间章": true, "幕间": true, "prologue": true, "epilogue": true, "interlude": true,
}

func checkChaptersQuality(
	entries []Entry,
	profile bookProfile,
	seqModel sequenceModel,
	tocMemberIdx map[int]bool,
	suspiciousFromSeq map[int]bool,
	defaultRuleID string,
) ([]libricore.Diagnostic, map[string]struct{}) {
	var diags []libricore.Diagnostic
	titleAuthorNoteIDs := make(map[string]struct{})

	// 1. 稳健超大章节检测。
	for _, e := range entries {
		if isStructuralContainer(e) {
			continue
		}
		if !isOversizedRunes(e.Runes, profile) {
			continue
		}
		diags = append(diags, buildOversizedDiagnostic(e, profile))
	}

	// 2. 疑似误判标题（异构骨架夹心 + LIS 孤立离群夹心 + 强规则正文长句/对话特征）。
	suspiciousIdx := collectSuspiciousIndices(entries, seqModel, tocMemberIdx, suspiciousFromSeq)
	for _, idx := range suspiciousIdx {
		cur := entries[idx]
		diags = append(diags, libricore.Diagnostic{
			Code:     libricore.DiagOutlineSuspiciousTitle,
			Severity: libricore.SeverityWarning,
			Scope:    libricore.ScopeChapter,
			Source:   libricore.SourceDiagnose,
			NodeID:   cur.ID,
			Line:     -1,
			Params: map[string]string{
				"title": cur.Title,
				"rule":  firstNonEmpty(cur.RuleID, defaultRuleID),
			},
			Actions: []libricore.DiagnosticAction{{Kind: libricore.DiagActionAttachPrevious}},
		})
	}

	// 3. 全局归一化重复标题（裸序号标题按卷/部容器隔离，避免多卷同号误报）、极短章与标题型作者感言。
	seenTitles := make(map[string]int, len(entries))
	reportedDupKey := make(map[string]int)
	containerID := 0
	for i, e := range entries {
		if e.Kind == libricore.NodeHeading && (e.Level == libricore.LevelPart || e.Level == libricore.LevelVolume) {
			containerID++
		}
		if e.Kind == libricore.NodeFrontMatter || e.Kind == libricore.NodeFullText || tocMemberIdx[i] {
			continue
		}
		if key := normalizeTitleKey(e.Title); key != "" && !commonRepeatableSpecialTitles[key] {
			dupScopeKey := key
			if !isStructuralContainer(e) && e.Ordinal != nil && isBareOrdinalTitle(e.Title) {
				dupScopeKey = fmt.Sprintf("c%d:%s", containerID, key)
			}
			if _, seen := seenTitles[dupScopeKey]; seen {
				if reportedDupKey[dupScopeKey] < maxDuplicatePerTitleKey {
					reportedDupKey[dupScopeKey]++
					diags = append(diags, libricore.Diagnostic{
						Code:     libricore.DiagOutlineDuplicateTitle,
						Severity: libricore.SeverityWarning,
						Scope:    libricore.ScopeChapter,
						Source:   libricore.SourceDiagnose,
						NodeID:   e.ID,
						Line:     -1,
						Params: map[string]string{
							"title": e.Title,
						},
						Actions: []libricore.DiagnosticAction{{Kind: libricore.DiagActionDeleteChapter}},
					})
				}
			} else {
				seenTitles[dupScopeKey] = i
			}
		}

		if isStructuralContainer(e) {
			continue
		}
		bodyRunes := entryBodyRunes(e)
		if bodyRunes < tinyChapterRuneThreshold {
			diags = append(diags, libricore.Diagnostic{
				Code:     libricore.DiagOutlineTinyChapter,
				Severity: libricore.SeverityInfo,
				Scope:    libricore.ScopeChapter,
				Source:   libricore.SourceDiagnose,
				NodeID:   e.ID,
				Line:     -1,
				Params: map[string]string{
					"runes": strconv.Itoa(bodyRunes),
				},
				Actions: []libricore.DiagnosticAction{
					{Kind: libricore.DiagActionAttachPrevious},
					{Kind: libricore.DiagActionDeleteChapter},
				},
			})
		}
		if HasAuthorNoteTitleKeyword(e.Title) {
			titleAuthorNoteIDs[e.ID] = struct{}{}
			diags = append(diags, libricore.Diagnostic{
				Code:     libricore.DiagOutlineAuthorNote,
				Severity: libricore.SeverityInfo,
				Scope:    libricore.ScopeChapter,
				Source:   libricore.SourceDiagnose,
				NodeID:   e.ID,
				Line:     -1,
				Params: map[string]string{
					"title": e.Title,
				},
				Actions: []libricore.DiagnosticAction{
					{Kind: libricore.DiagActionDeleteChapter},
					{Kind: libricore.DiagActionAttachPrevious},
				},
			})
		}
	}

	return diags, titleAuthorNoteIDs
}

func buildOversizedDiagnostic(e Entry, p bookProfile) libricore.Diagnostic {
	params := map[string]string{
		"runes": strconv.Itoa(e.Runes),
	}
	if p.sizes.Median > 0 {
		params["median"] = strconv.Itoa(int(math.Round(p.sizes.Median)))
		params["ratio"] = fmt.Sprintf("%.1f", float64(e.Runes)/p.sizes.Median)
	}
	return libricore.Diagnostic{
		Code:     libricore.DiagOutlineOversized,
		Severity: libricore.SeverityWarning,
		Scope:    libricore.ScopeChapter,
		Source:   libricore.SourceDiagnose,
		NodeID:   e.ID,
		Line:     -1,
		Params:   params,
	}
}

func detectTOCClusters(entries []Entry) ([]libricore.Diagnostic, map[int]bool) {
	var diags []libricore.Diagnostic
	members := make(map[int]bool)

	runStart := -1
	flush := func(runEnd int) {
		if runStart < 0 {
			return
		}
		count := runEnd - runStart
		if count >= tocClusterMinCount {
			memberIDs := make([]string, 0, count)
			for i := runStart; i < runEnd; i++ {
				members[i] = true
				memberIDs = append(memberIDs, entries[i].ID)
			}
			first := entries[runStart]
			last := entries[runEnd-1]
			diags = append(diags, libricore.Diagnostic{
				Code:     libricore.DiagOutlineTOCCluster,
				Severity: libricore.SeverityWarning,
				Scope:    libricore.ScopeChapter,
				Source:   libricore.SourceDiagnose,
				NodeID:   first.ID,
				Line:     -1,
				Params: map[string]string{
					"count":      strconv.Itoa(count),
					"firstTitle": first.Title,
					"lastTitle":  last.Title,
				},
				Actions: []libricore.DiagnosticAction{{
					Kind:       libricore.DiagActionDeleteChapter,
					ChapterIDs: memberIDs,
				}},
			})
		}
		runStart = -1
	}

	for i, e := range entries {
		isTOCLike := !isStructuralContainer(e) && e.HasTitleLine && entryBodyRunes(e) < tocClusterMaxBodyRunes
		if isTOCLike {
			if runStart < 0 {
				runStart = i
			}
			continue
		}
		flush(i)
	}
	flush(len(entries))
	return diags, members
}

func collectSuspiciousIndices(entries []Entry, seqModel sequenceModel, tocMemberIdx map[int]bool, fromSeq map[int]bool) []int {
	flagged := make(map[int]bool, len(fromSeq))
	for idx := range fromSeq {
		if !tocMemberIdx[idx] && !entries[idx].Edited && entries[idx].RuleID != outline.RuleIDManualSplit {
			flagged[idx] = true
		}
	}

	// 1. 夹在相邻连续序号之间的异构骨架标题。
	leafIndices := make([]int, 0, len(entries))
	for i, e := range entries {
		if !tocMemberIdx[i] && e.Kind == libricore.NodeHeading && e.Level == seqModel.leafLevel {
			leafIndices = append(leafIndices, i)
		}
	}
	for k := 1; k+1 < len(leafIndices); k++ {
		prevIdx := leafIndices[k-1]
		curIdx := leafIndices[k]
		nextIdx := leafIndices[k+1]
		cur := entries[curIdx]
		if cur.RuleID == outline.RuleIDManualSplit || cur.Edited {
			continue
		}
		prevOrd := entries[prevIdx].Ordinal
		nextOrd := entries[nextIdx].Ordinal
		if prevOrd == nil || nextOrd == nil {
			continue
		}
		if *nextOrd != entryEndOrdinal(prevOrd, entries[prevIdx].OrdinalEnd)+1 {
			continue
		}
		prevSkel := entrySkeleton(entries[prevIdx])
		nextSkel := entrySkeleton(entries[nextIdx])
		curSkel := entrySkeleton(cur)
		if prevSkel != "" && prevSkel != noSkeletonMarker && prevSkel == nextSkel && curSkel != prevSkel {
			flagged[curIdx] = true
		}
	}

	// 2. 强规则误切正文句子检测（句末标点+长句、成对对话引号、多逗号叙述句）。
	for i, e := range entries {
		if tocMemberIdx[i] || isStructuralContainer(e) || e.Edited || e.RuleID == outline.RuleIDManualSplit || !e.HasTitleLine {
			continue
		}
		if looksLikeProseTitle(e.Title) {
			flagged[i] = true
		}
	}

	out := make([]int, 0, len(flagged))
	for i := range entries {
		if flagged[i] {
			out = append(out, i)
		}
	}
	return out
}

func looksLikeProseTitle(title string) bool {
	trimmed := strings.TrimSpace(title)
	if trimmed == "" {
		return false
	}
	runeLen := utf8.RuneCountInString(trimmed)
	commas := strings.Count(trimmed, "，") + strings.Count(trimmed, ",")
	if commas > proseTitleMaxCommaNormal {
		return true
	}
	if hasDialogueQuote(trimmed, runeLen, "“", "”") || hasDialogueQuote(trimmed, runeLen, "「", "」") {
		return true
	}
	if runeLen > proseTitleMinRunes {
		lastRune, _ := utf8.DecodeLastRuneInString(trimmed)
		if outline.IsSentenceEndPunct(lastRune) {
			return true
		}
	}
	return false
}

// hasDialogueQuote 区分正文对话引语与合法短引号副标题（如 "第02章 “夜袭”"）。
func hasDialogueQuote(trimmed string, runeLen int, openQ, closeQ string) bool {
	_, rest, ok := strings.Cut(trimmed, openQ)
	if !ok {
		return false
	}
	inner, after, ok := strings.Cut(rest, closeQ)
	if !ok {
		return false
	}
	if strings.ContainsAny(inner, "，,。！？!?；;") {
		return true
	}
	if runeLen > 22 {
		return true
	}
	return strings.ContainsAny(after, "道说问喊叫笑叹")
}

// isBareOrdinalTitle 判断标题是否仅包含序号标识而无副标题（如 "第一章"、"Chapter 1"、"01"），
// 用于在多卷各自重新编号的书籍中避免跨卷误报 duplicate_title。
func isBareOrdinalTitle(title string) bool {
	clean := strings.TrimSpace(outline.CleanDisplayTitle(title))
	if clean == "" {
		return false
	}
	lower := strings.ToLower(clean)
	for _, pref := range []string{"chapters", "chapter", "chap.", "chap", "part", "book", "volume", "vol.", "vol"} {
		if strings.HasPrefix(lower, pref) {
			rest := strings.TrimSpace(lower[len(pref):])
			rest = strings.Trim(rest, ".:：-—_ ")
			if rest != "" {
				if _, ok := outline.ParseOrdinal(rest); ok {
					return true
				}
			}
		}
	}
	trimmed := strings.Trim(clean, ".:：、．·-—_ 　")
	trimmed = strings.TrimPrefix(trimmed, "第")
	trimmed = strings.TrimPrefix(trimmed, "章")
	trimmed = strings.TrimPrefix(trimmed, "卷")
	trimmed = strings.TrimRight(trimmed, "章回节话卷部篇集")
	trimmed = strings.TrimSpace(trimmed)
	if trimmed == "" {
		return false
	}
	_, ok := outline.ParseOrdinal(trimmed)
	return ok
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
