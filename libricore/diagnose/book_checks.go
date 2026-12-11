package diagnose

import (
	"fmt"
	"math"
	"strconv"

	"librikit/libricore"
)

const (
	sparseMinDocRunes        = 50000
	sparseMinAvgRunes        = 15000
	denseMinChapters         = 15
	denseMinDocRunes         = 5000
	frontMatterHardRunes     = 10000
	frontMatterMinRelative   = 3000
	frontMatterRelativeRatio = 2.0
)

func isSparseBook(p bookProfile) bool {
	if p.sizes.Count <= 0 || p.totalRunes <= sparseMinDocRunes {
		return false
	}
	largeRatio := float64(p.sizes.LargeCount) / float64(p.sizes.Count)
	return (p.sizes.Count < 5 && p.sizes.Avg > sparseMinAvgRunes) || (p.sizes.LargeCount >= 2 && largeRatio >= 0.35)
}

func isDenseBook(p bookProfile) bool {
	if p.sizes.Count <= denseMinChapters || p.totalRunes <= denseMinDocRunes {
		return false
	}
	shortRatio := float64(p.sizes.ShortCount) / float64(p.sizes.Count)
	return p.sizes.Median < 300 || shortRatio >= 0.30
}

func checkBookHealth(entries []Entry, p bookProfile, summary libricore.RuleSummary) []libricore.Diagnostic {
	var diags []libricore.Diagnostic

	// 1. 整书章节过稀：大篇幅文本仅切出极少章节或大章占比极高，提示整体疑似严重漏切。
	if isSparseBook(p) {
		largeRatio := float64(p.sizes.LargeCount) / float64(p.sizes.Count)
		diags = append(diags, libricore.Diagnostic{
			Code:     libricore.DiagOutlineSparseHeadings,
			Severity: libricore.SeverityWarning,
			Scope:    libricore.ScopeBook,
			Source:   libricore.SourceDiagnose,
			Line:     -1,
			Params: map[string]string{
				"chapters":   strconv.Itoa(p.sizes.Count),
				"avgRunes":   strconv.Itoa(int(math.Round(p.sizes.Avg))),
				"largeRatio": fmt.Sprintf("%d%%", int(math.Round(largeRatio*100))),
			},
			Actions: buildRuleSwitchActions(summary),
		})
	}

	// 2. 整书章节过密：大量极短章节，疑似误切正文行或将列表/对话当作章节。
	if isDenseBook(p) {
		shortRatio := float64(p.sizes.ShortCount) / float64(p.sizes.Count)
		diags = append(diags, libricore.Diagnostic{
			Code:     libricore.DiagOutlineDenseHeadings,
			Severity: libricore.SeverityWarning,
			Scope:    libricore.ScopeBook,
			Source:   libricore.SourceDiagnose,
			Line:     -1,
			Params: map[string]string{
				"chapters":    strconv.Itoa(p.sizes.Count),
				"medianRunes": strconv.Itoa(int(math.Round(p.sizes.Median))),
				"shortRatio":  fmt.Sprintf("%d%%", int(math.Round(shortRatio*100))),
			},
			Actions: buildRuleSwitchActions(summary),
		})
	}

	// 3. 超大前言：开篇章节格式特殊未识别而被整体并入 front_matter。
	if p.frontMatterIdx >= 0 && isOversizedFrontMatter(p) {
		diags = append(diags, buildOversizedFrontMatterDiagnostic(entries[p.frontMatterIdx], p.frontMatterRunes))
	}

	return diags
}

func buildOversizedFrontMatterDiagnostic(fm Entry, runes int) libricore.Diagnostic {
	return libricore.Diagnostic{
		Code:     libricore.DiagOutlineOversizedFrontMatter,
		Severity: libricore.SeverityWarning,
		Scope:    libricore.ScopeBook,
		Source:   libricore.SourceDiagnose,
		NodeID:   fm.ID,
		Line:     -1,
		Params: map[string]string{
			"runes": strconv.Itoa(runes),
		},
		Actions: []libricore.DiagnosticAction{{Kind: libricore.DiagActionOpenRecognition}},
	}
}

func isOversizedFrontMatter(p bookProfile) bool {
	if p.frontMatterRunes > frontMatterHardRunes {
		return true
	}
	if p.sizes.Count >= 3 && p.sizes.Median > 0 && p.frontMatterRunes > frontMatterMinRelative {
		return float64(p.frontMatterRunes) > frontMatterRelativeRatio*p.sizes.Median
	}
	return false
}

func buildRuleSwitchActions(summary libricore.RuleSummary) []libricore.DiagnosticAction {
	actions := []libricore.DiagnosticAction{{Kind: libricore.DiagActionOpenRecognition}}
	if summary.RunnerUp != nil && summary.RunnerUp.RuleID != "" && summary.RunnerUp.RuleID != "auto:derived" {
		actions = append([]libricore.DiagnosticAction{{
			Kind:   libricore.DiagActionSwitchRule,
			RuleID: summary.RunnerUp.RuleID,
		}}, actions...)
	}
	return actions
}
