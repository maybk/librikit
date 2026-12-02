package outline

import (
	"fmt"
	"strconv"
	"strings"

	"librikit/libricore"
)

const (
	// AuthorNoteMaxBodyRunes 是正文前几行启发式判定作者感言的正文字数上限。
	AuthorNoteMaxBodyRunes = 400
	// AuthorNoteHeadLines 是正文启发式判定作者感言所需的最多非空行数。
	AuthorNoteHeadLines = 6

	tinyChapterRuneThreshold = 50
	noSkeletonMarker         = "__none__\x00"
)

// AuditEntry 描述待审计的单个章节摘要，供初始识别与受管书库变更后共用同一套结构诊断逻辑。
type AuditEntry struct {
	ID           string
	Kind         libricore.NodeKind
	Title        string
	RawTitle     string
	Skeleton     string // 可选：识别阶段预计算骨架；留空时由标题按需提取
	Ordinal      *int
	OrdinalEnd   *int
	Level        libricore.Level
	HasTitleLine bool
	Line         int // 原始文档 0-based 行号；受管书库内部无原文件行号时固定为 -1
	Runes        int
	BodyRunes    int
	HasBodyRunes bool // 为 true 时优先使用 BodyRunes，避免标题空格影响空章字数判定
	RuleID       string
	Edited       bool
}

// AuditOptions 控制目录结构审计的可选行为。
type AuditOptions struct {
	// DefaultRuleID 用于为未携带 RuleID 的疑似误判标题补充规则标识参数。
	DefaultRuleID string
}

// AuditResult 返回基于当前章节列表实时计算出的目录风格与结构诊断。
type AuditResult struct {
	Style       libricore.Style
	Diagnostics []libricore.Diagnostic
}

// Audit 基于当前章节元数据切片执行无 I/O 目录结构审计，作为初始识别与受管书库变更后的单一规则源。
func Audit(entries []AuditEntry, opts AuditOptions) AuditResult {
	style := DetectStyle(entries)
	if len(entries) == 0 {
		return AuditResult{Style: style}
	}

	if len(entries) == 1 && entries[0].Kind == libricore.NodeFullText {
		return AuditResult{
			Style: style,
			Diagnostics: []libricore.Diagnostic{
				{
					Code:     libricore.DiagOutlineNoHeading,
					Severity: libricore.SeverityInfo,
					NodeID:   entries[0].ID,
					Line:     entries[0].Line,
				},
			},
		}
	}

	var diags []libricore.Diagnostic
	diags = append(diags, auditLevelJumps(entries)...)
	diags = append(diags, auditOrdinalSequence(entries)...)
	diags = append(diags, auditOversizedEntries(entries)...)
	diags = append(diags, auditSuspiciousTitles(entries, opts.DefaultRuleID)...)
	diags = append(diags, auditChapterQuality(entries)...)
	return AuditResult{
		Style:       style,
		Diagnostics: diags,
	}
}

// DetectStyle 根据当前活跃章节的最高结构层级判定目录风格。
func DetectStyle(entries []AuditEntry) libricore.Style {
	hasPart := false
	hasVolume := false
	for _, e := range entries {
		if e.Kind != libricore.NodeHeading {
			continue
		}
		switch e.Level {
		case libricore.LevelPart:
			hasPart = true
		case libricore.LevelVolume:
			hasVolume = true
		}
	}
	if hasPart {
		return libricore.StylePartVolumeChapter
	}
	if hasVolume {
		return libricore.StyleVolumeChapter
	}
	return libricore.StyleFlat
}

// HasAuthorNoteTitleKeyword 判断章节标题是否直接包含典型作者感言/请假/公告关键词。
func HasAuthorNoteTitleKeyword(title string) bool {
	for _, kw := range authorNoteTitleKeywords {
		if strings.Contains(title, kw) {
			return true
		}
	}
	return false
}

// IsAuthorNoteHead 基于正文前若干非空行文本与正文字数评估是否疑似作者感言。
func IsAuthorNoteHead(head string, bodyRunes int) bool {
	if head == "" || bodyRunes > AuthorNoteMaxBodyRunes {
		return false
	}
	score := 0.0
	if bodyRunes < 300 {
		score += 0.4
	}
	if bodyRunes < 120 {
		score += 0.15
	}
	if !containsAny(head, dialogueMarkers) {
		score += 0.2
	}
	if containsAny(head, metaFirstPersonTokens) && containsAny(head, metaContextTokens) {
		score += 0.35
	}
	return score >= 0.8
}

func isIllegalLevelJump(prevLevel, curLevel libricore.Level, hasVolume bool) bool {
	if prevLevel == 0 || curLevel <= prevLevel+1 {
		return false
	}
	// 部(1) -> 章(3) 在无卷书中合法；其余跨级（如卷->节、部->节）视为层级跳变。
	return !(prevLevel == libricore.LevelPart && curLevel == libricore.LevelChapter && !hasVolume)
}

func isOversizedChapter(runes int, statThresh, median float64) bool {
	return runes > hardOutlierRunes ||
		(float64(runes) > statThresh && float64(runes) > 2*median && runes > minOutlierRunes)
}

func auditLevelJumps(entries []AuditEntry) []libricore.Diagnostic {
	hasVolume := false
	for _, e := range entries {
		if e.Kind == libricore.NodeHeading && e.Level == libricore.LevelVolume {
			hasVolume = true
			break
		}
	}
	var diags []libricore.Diagnostic
	var prevLevel libricore.Level
	for _, e := range entries {
		if e.Kind != libricore.NodeHeading {
			continue
		}
		if isIllegalLevelJump(prevLevel, e.Level, hasVolume) {
			diags = append(diags, libricore.Diagnostic{
				Code:     libricore.DiagOutlineLevelJump,
				Severity: libricore.SeverityInfo,
				NodeID:   e.ID,
				Line:     e.Line,
				Params: map[string]string{
					"from": prevLevel.String(),
					"to":   e.Level.String(),
				},
			})
		}
		prevLevel = e.Level
	}
	return diags
}

func auditOrdinalSequence(entries []AuditEntry) []libricore.Diagnostic {
	var diags []libricore.Diagnostic
	lastIdx := -1
	var lastStart, lastEnd int
	crossedContainer := false

	for i, e := range entries {
		if e.Kind == libricore.NodeHeading && (e.Level == libricore.LevelPart || e.Level == libricore.LevelVolume) {
			crossedContainer = true
			continue
		}
		if e.Kind != libricore.NodeHeading || e.Level != libricore.LevelChapter || e.Ordinal == nil {
			continue
		}
		ord := *e.Ordinal
		endOrd := headingEndOrdinal(e.Ordinal, e.OrdinalEnd)
		if lastIdx < 0 {
			lastIdx = i
			lastStart = ord
			lastEnd = endOrd
			crossedContainer = false
			continue
		}
		if ord == 1 && (crossedContainer || lastEnd > 1) {
			lastIdx = i
			lastStart = ord
			lastEnd = endOrd
			crossedContainer = false
			continue
		}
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
					NodeID:   e.ID,
					Line:     e.Line,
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
			emitOrdinalGapRange(&diags, lastEnd+1, ord-1, e.ID, e.Line, entries[lastIdx].Title, e.Title)
		}
		lastIdx = i
		lastStart = ord
		lastEnd = endOrd
		crossedContainer = false
	}
	return diags
}

func emitOrdinalGapRange(
	diags *[]libricore.Diagnostic,
	firstMissing, lastMissing int,
	nodeID string,
	line int,
	afterTitle, beforeTitle string,
) {
	span := lastMissing - firstMissing + 1
	if span <= 0 {
		return
	}
	if span <= maxExpandedGapMsg {
		for m := firstMissing; m <= lastMissing; m++ {
			*diags = append(*diags, libricore.Diagnostic{
				Code:     libricore.DiagOutlineOrdinalGap,
				Severity: libricore.SeverityWarning,
				NodeID:   nodeID,
				Line:     line,
				Params: map[string]string{
					"missing": strconv.Itoa(m),
					"after":   afterTitle,
					"before":  beforeTitle,
				},
			})
		}
		return
	}
	*diags = append(*diags, libricore.Diagnostic{
		Code:     libricore.DiagOutlineOrdinalGap,
		Severity: libricore.SeverityWarning,
		NodeID:   nodeID,
		Line:     line,
		Params: map[string]string{
			"missing": fmt.Sprintf("%d..%d", firstMissing, lastMissing),
			"after":   afterTitle,
			"before":  beforeTitle,
		},
	})
}

func auditOversizedEntries(entries []AuditEntry) []libricore.Diagnostic {
	chapterSizes := make([]int, 0, len(entries))
	for _, e := range entries {
		if e.Kind == libricore.NodeHeading && e.Level == libricore.LevelChapter {
			chapterSizes = append(chapterSizes, e.Runes)
		}
	}
	if len(chapterSizes) == 0 {
		return nil
	}
	mean, std, median := statsOfInts(chapterSizes)
	statThresh := mean + 2*std
	var diags []libricore.Diagnostic
	for _, e := range entries {
		if e.Kind == libricore.NodeFrontMatter || e.Kind == libricore.NodeFullText {
			continue
		}
		if e.Kind == libricore.NodeHeading && (e.Level == libricore.LevelPart || e.Level == libricore.LevelVolume) {
			continue
		}
		if isOversizedChapter(e.Runes, statThresh, median) {
			diags = append(diags, libricore.Diagnostic{
				Code:     libricore.DiagOutlineOversized,
				Severity: libricore.SeverityWarning,
				NodeID:   e.ID,
				Line:     e.Line,
				Params: map[string]string{
					"runes": strconv.Itoa(e.Runes),
				},
			})
		}
	}
	return diags
}

func auditSuspiciousTitles(entries []AuditEntry, defaultRuleID string) []libricore.Diagnostic {
	indices := suspiciousChapterIndices(entries)
	if len(indices) == 0 {
		return nil
	}
	diags := make([]libricore.Diagnostic, 0, len(indices))
	for _, curIdx := range indices {
		cur := entries[curIdx]
		diags = append(diags, libricore.Diagnostic{
			Code:     libricore.DiagOutlineSuspiciousTitle,
			Severity: libricore.SeverityWarning,
			NodeID:   cur.ID,
			Line:     cur.Line,
			Params: map[string]string{
				"title": cur.Title,
				"rule":  firstNonEmpty(cur.RuleID, defaultRuleID),
			},
		})
	}
	return diags
}

func suspiciousChapterIndices(entries []AuditEntry) []int {
	chapterIndices := make([]int, 0, len(entries))
	for i, e := range entries {
		if e.Kind == libricore.NodeHeading && e.Level == libricore.LevelChapter {
			chapterIndices = append(chapterIndices, i)
		}
	}
	var suspicious []int
	for k := 1; k+1 < len(chapterIndices); k++ {
		prevIdx := chapterIndices[k-1]
		curIdx := chapterIndices[k]
		nextIdx := chapterIndices[k+1]
		cur := entries[curIdx]
		if cur.RuleID == RuleIDManualSplit || cur.Edited {
			continue
		}
		prevOrd := entries[prevIdx].Ordinal
		nextOrd := entries[nextIdx].Ordinal
		if prevOrd == nil || nextOrd == nil {
			continue
		}
		prevEnd := headingEndOrdinal(prevOrd, entries[prevIdx].OrdinalEnd)
		if *nextOrd != prevEnd+1 {
			continue
		}
		prevSkel := entrySkeleton(entries[prevIdx])
		nextSkel := entrySkeleton(entries[nextIdx])
		curSkel := entrySkeleton(cur)
		if prevSkel != "" && prevSkel != noSkeletonMarker && prevSkel == nextSkel && curSkel != prevSkel {
			suspicious = append(suspicious, curIdx)
		}
	}
	return suspicious
}

func entrySkeleton(e AuditEntry) string {
	if e.Skeleton != "" {
		return e.Skeleton
	}
	src := e.Title
	if !e.Edited && strings.TrimSpace(e.RawTitle) != "" {
		src = e.RawTitle
	}
	pref, suf := ExtractSkeleton(src)
	return pref + "\x00" + suf
}

func auditChapterQuality(entries []AuditEntry) []libricore.Diagnostic {
	var diags []libricore.Diagnostic
	var prevTitle string
	for _, e := range entries {
		if e.Kind == libricore.NodeFrontMatter || e.Kind == libricore.NodeFullText {
			continue
		}
		if e.Title != "" && e.Title == prevTitle {
			diags = append(diags, libricore.Diagnostic{
				Code:     libricore.DiagOutlineDuplicateTitle,
				Severity: libricore.SeverityWarning,
				NodeID:   e.ID,
				Line:     e.Line,
				Params: map[string]string{
					"title": e.Title,
				},
			})
		}
		prevTitle = e.Title

		isContainer := e.Kind == libricore.NodeHeading && (e.Level == libricore.LevelPart || e.Level == libricore.LevelVolume)
		if isContainer {
			continue
		}
		bodyRunes := entryBodyRunes(e)
		if bodyRunes < tinyChapterRuneThreshold {
			diags = append(diags, libricore.Diagnostic{
				Code:     libricore.DiagOutlineTinyChapter,
				Severity: libricore.SeverityInfo,
				NodeID:   e.ID,
				Line:     e.Line,
				Params: map[string]string{
					"runes": strconv.Itoa(bodyRunes),
				},
			})
		}
		if HasAuthorNoteTitleKeyword(e.Title) {
			diags = append(diags, libricore.Diagnostic{
				Code:     libricore.DiagOutlineAuthorNote,
				Severity: libricore.SeverityInfo,
				NodeID:   e.ID,
				Line:     e.Line,
				Params: map[string]string{
					"title": e.Title,
				},
			})
		}
	}
	return diags
}

func entryBodyRunes(e AuditEntry) int {
	if e.HasBodyRunes {
		return max(0, e.BodyRunes)
	}
	titleRunes := len([]rune(strings.ReplaceAll(e.Title, " ", "")))
	if e.Runes <= titleRunes {
		return 0
	}
	return e.Runes - titleRunes
}
