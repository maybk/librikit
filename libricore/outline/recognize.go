// Package outline 负责章节标题识别、多规则竞争打分、层级判定、漏章回扫、置信度去噪与处置编译。
package outline

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"librikit/libricore"
	"librikit/libricore/outline/builtin"
	"librikit/libricore/textio"
)

// HeadingHint 允许格式读取器（如 Markdown goldmark AST 或 V2 EPUB/DOCX）注入原生标题提示。
type HeadingHint struct {
	Line  int
	Level libricore.Level
	Raw   string
	Title string
}

// RecognizeOptions 控制章节识别的可选扩展输入。
type RecognizeOptions struct {
	ExtraRules   []builtin.RuleDef // 用户预设规则（由调用方注入）
	HeadingHints []HeadingHint     // 原生格式标题（如 Markdown use_source）
}

// Recognize 对规范化文档执行完整章节识别流程并返回通过不变量校验的 Outline。
// Diagnostics 仅记录识别过程事实（no_heading / low_structure_score / recovered）；
// 完整结构与质量审计由独立包 libricore/diagnose 统一产出。
func Recognize(
	ctx context.Context,
	doc *textio.Document,
	spec libricore.RecognitionSpec,
	opts RecognizeOptions,
) (libricore.Outline, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if doc == nil {
		return libricore.Outline{}, libricore.NewError(libricore.CodeInputEmpty, "nil document")
	}
	if err := spec.Validate(); err != nil {
		return libricore.Outline{}, err
	}

	contentRange := doc.ContentRange()
	if contentRange.Empty() {
		return libricore.Outline{Style: libricore.StyleFlat}, nil
	}

	reader, err := doc.OpenReader()
	if err != nil {
		return libricore.Outline{}, err
	}
	defer func() { _ = reader.Close() }()

	candidates, lineRunesPrefix, err := collectCandidatesAndRunes(ctx, doc, reader, contentRange)
	if err != nil {
		return libricore.Outline{}, err
	}
	contentRunes := rangeRunes(lineRunesPrefix, contentRange.StartLine, contentRange.EndLine+1)

	if len(opts.HeadingHints) > 0 && spec.MarkdownHeadings != libricore.MarkdownHeadingsRedetect {
		return buildFromHints(doc, contentRange, lineRunesPrefix, opts.HeadingHints)
	}

	allRules, auxRules, err := resolveRulePool(spec, opts.ExtraRules)
	if err != nil {
		return libricore.Outline{}, err
	}

	winnerRule, primary, summary, diags, err := selectPrimaryHeadings(
		ctx, doc, spec, allRules, candidates, contentRunes, lineRunesPrefix, contentRange.EndLine+1,
	)
	if err != nil {
		return libricore.Outline{}, err
	}

	var auxHits []matchedHeading
	for _, r := range auxRules {
		auxHits = append(auxHits, runRuleOnCandidates(doc, r, candidates)...)
	}

	merged, style := mergeHierarchyHeadings(primary, auxHits)

	if len(merged) > 0 && winnerRule != nil {
		var gapDiags []libricore.Diagnostic
		merged, gapDiags, err = huntMissingOrdinals(ctx, doc, reader, winnerRule, allRules, merged)
		if err != nil {
			return libricore.Outline{}, err
		}
		diags = append(diags, gapDiags...)

		var overDiags []libricore.Diagnostic
		merged, overDiags, err = huntOversizedChapters(ctx, doc, candidates, lineRunesPrefix, allRules, merged, contentRange.EndLine)
		if err != nil {
			return libricore.Outline{}, err
		}
		diags = append(diags, overDiags...)

		style = detectStyle(merged)
		assignSpecialLevels(merged, style)
	}

	nodes, skeletons, emptyDiag := buildNodes(doc, contentRange, lineRunesPrefix, merged)
	if emptyDiag != nil {
		diags = append(diags, *emptyDiag)
	}

	denoiseNodeConfidences(nodes, skeletons)
	attachNodeIDsToDiagnostics(diags, nodes)

	out := libricore.Outline{
		Content:     contentRange,
		Nodes:       nodes,
		Style:       style,
		Rule:        summary,
		Diagnostics: diags,
	}
	if err := out.Validate(); err != nil {
		return libricore.Outline{}, err
	}
	return out, nil
}

func selectPrimaryHeadings(
	ctx context.Context,
	doc *textio.Document,
	spec libricore.RecognitionSpec,
	allRules []*CompiledRule,
	candidates []candidateLine,
	contentRunes int,
	lineRunesPrefix []int,
	endLineExclusive int,
) (*CompiledRule, []matchedHeading, libricore.RuleSummary, []libricore.Diagnostic, error) {
	mode := spec.Mode
	if mode == "" {
		mode = libricore.RecognitionModeAuto
	}

	if mode == libricore.RecognitionModeManual {
		if len(allRules) == 0 {
			return nil, nil, libricore.RuleSummary{}, nil, libricore.NewError(libricore.CodeRecipeInvalid, "no active rule for manual recognition")
		}
		winner := allRules[0]
		hits := runRuleOnCandidates(doc, winner, candidates)
		if winner.RequiresOrderedSeq {
			hits = filterOrderedSequence(hits, 1)
		}
		sc := scoreRuleCandidate(winner.ID, hits, contentRunes, lineRunesPrefix, endLineExclusive)
		summary := libricore.RuleSummary{Winner: sc}
		var diags []libricore.Diagnostic
		if len(hits) > 0 && sc.Total < lowStructureScoreThreshold {
			diags = append(diags, buildLowScoreDiagnostic(winner.ID, sc.Total, nil))
		}
		return winner, hits, summary, diags, nil
	}

	competeRules := make([]*CompiledRule, 0, len(allRules)+1)
	for _, r := range allRules {
		if r.Level == libricore.LevelPart || r.Level == libricore.LevelVolume || r.IsSpecial || r.Level == libricore.LevelSection {
			continue
		}
		competeRules = append(competeRules, r)
	}
	if derived := deriveCandidateRule(candidates); derived != nil {
		competeRules = append(competeRules, derived)
	}

	type scoredResult struct {
		rule  *CompiledRule
		hits  []matchedHeading
		score libricore.RuleScore
	}
	results := make([]scoredResult, 0, len(competeRules))
	for _, r := range competeRules {
		if err := ctx.Err(); err != nil {
			return nil, nil, libricore.RuleSummary{}, nil, libricore.WrapError(libricore.CodeCanceled, "recognition canceled", err)
		}
		hits := runRuleOnCandidates(doc, r, candidates)
		if r.RequiresOrderedSeq {
			hits = filterOrderedSequence(hits, 1)
		}
		if len(hits) == 0 {
			continue
		}
		sc := scoreRuleCandidate(r.ID, hits, contentRunes, lineRunesPrefix, endLineExclusive)
		results = append(results, scoredResult{rule: r, hits: hits, score: sc})
	}

	if len(results) == 0 {
		return nil, nil, libricore.RuleSummary{}, nil, nil
	}

	slices.SortStableFunc(results, func(a, b scoredResult) int {
		if a.score.Total != b.score.Total {
			if a.score.Total > b.score.Total {
				return -1
			}
			return 1
		}
		if a.rule.IsDerived != b.rule.IsDerived {
			if !a.rule.IsDerived {
				return -1
			}
			return 1
		}
		return a.rule.Order - b.rule.Order
	})

	best := results[0]
	summary := libricore.RuleSummary{Winner: best.score}
	if len(results) > 1 {
		ru := results[1].score
		summary.RunnerUp = &ru
	}
	var diags []libricore.Diagnostic
	if best.score.Total < lowStructureScoreThreshold {
		diags = append(diags, buildLowScoreDiagnostic(best.rule.ID, best.score.Total, summary.RunnerUp))
	}
	return best.rule, best.hits, summary, diags, nil
}

func buildLowScoreDiagnostic(ruleID string, score float64, runnerUp *libricore.RuleScore) libricore.Diagnostic {
	actions := []libricore.DiagnosticAction{{Kind: libricore.DiagActionOpenRecognition}}
	if runnerUp != nil && runnerUp.RuleID != "" && runnerUp.RuleID != "auto:derived" {
		actions = append([]libricore.DiagnosticAction{{
			Kind:   libricore.DiagActionSwitchRule,
			RuleID: runnerUp.RuleID,
		}}, actions...)
	}
	return libricore.Diagnostic{
		Code:     libricore.DiagOutlineLowStructureScore,
		Severity: libricore.SeverityWarning,
		Scope:    libricore.ScopeBook,
		Source:   libricore.SourceOutline,
		Line:     -1,
		Params: map[string]string{
			"rule":  ruleID,
			"score": fmt.Sprintf("%.2f", score),
		},
		Actions: actions,
	}
}

func resolveRulePool(spec libricore.RecognitionSpec, extra []builtin.RuleDef) (primary []*CompiledRule, aux []*CompiledRule, err error) {
	builtins := builtin.Rules()
	catalog := make(map[string]builtin.RuleDef, len(builtins)+len(extra))
	for _, r := range builtins {
		catalog[r.ID] = r
	}
	for _, r := range extra {
		catalog[r.ID] = r
	}

	if spec.Custom != nil {
		customCompiled, cErr := CompileCustomRule(*spec.Custom)
		if cErr != nil {
			return nil, nil, cErr
		}
		primary = append(primary, customCompiled)
		for _, base := range builtins {
			r := catalog[base.ID]
			if !r.Enabled {
				continue
			}
			if r.Level == "part" || r.Level == "volume" || r.Level == "special" {
				if cr, compileErr := CompileRuleDef(r); compileErr == nil {
					aux = append(aux, cr)
				}
			}
		}
		return primary, aux, nil
	}

	var defs []builtin.RuleDef
	if len(spec.Rules) > 0 {
		for _, id := range spec.Rules {
			def, ok := catalog[id]
			if !ok {
				return nil, nil, libricore.NewError(libricore.CodeRecipeInvalid, "unknown recognition rule id", "ruleId", id)
			}
			defs = append(defs, def)
		}
	} else {
		for _, r := range catalog {
			if r.Enabled {
				defs = append(defs, r)
			}
		}
		slices.SortFunc(defs, func(a, b builtin.RuleDef) int {
			if a.Order != b.Order {
				return a.Order - b.Order
			}
			return strings.Compare(a.ID, b.ID)
		})
	}

	for _, def := range defs {
		cr, compileErr := CompileRuleDef(def)
		if compileErr != nil {
			return nil, nil, compileErr
		}
		primary = append(primary, cr)
		if cr.Level == libricore.LevelPart || cr.Level == libricore.LevelVolume || cr.IsSpecial || cr.Level == libricore.LevelSection {
			aux = append(aux, cr)
		}
	}
	return primary, aux, nil
}

func runRuleOnCandidates(doc *textio.Document, rule *CompiledRule, candidates []candidateLine) []matchedHeading {
	hits := make([]matchedHeading, 0, 32)
	for _, c := range candidates {
		ok, err := rule.matchCandidate(c)
		if err != nil || !ok {
			continue
		}
		ln, exists := doc.Line(c.Index)
		if !exists {
			continue
		}
		var ordPtr, ordEndPtr *int
		if !rule.IsSpecial {
			if ord, ordEnd, hasOrd := ExtractOrdinalRange(c.Cleaned); hasOrd {
				v := ord
				ordPtr = &v
				ordEndPtr = ordEnd
			}
		}
		kind := libricore.NodeHeading
		if rule.IsSpecial {
			kind = libricore.NodeSpecial
		}
		pref, suf := ExtractSkeleton(c.Cleaned)
		conf := 0.95
		if !rule.Strong {
			conf = 0.85
		}
		hits = append(hits, matchedHeading{
			Line:       c.Index,
			StartByte:  ln.Start,
			Raw:        c.Raw,
			Display:    CleanDisplayTitle(c.Raw),
			Ordinal:    ordPtr,
			OrdinalEnd: ordEndPtr,
			Level:      rule.Level,
			Kind:       kind,
			RuleID:     rule.ID,
			Confidence: conf,
			Skeleton:   pref + "\x00" + suf,
		})
	}
	return hits
}
