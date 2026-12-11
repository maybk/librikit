package pipeline

import (
	"context"
	"reflect"
	"slices"

	"librikit/libricore"
	"librikit/libricore/clean"
	"librikit/libricore/codec/md"
	"librikit/libricore/diagnose"
	"librikit/libricore/outline"
	"librikit/libricore/outline/builtin"
	"librikit/libricore/textio"
)

type recognitionSnapshot struct {
	spec  libricore.RecognitionSpec
	rules []builtin.RuleDef
}

func captureRecognition(spec libricore.RecognitionSpec, rules []builtin.RuleDef) recognitionSnapshot {
	spec.Rules = slices.Clone(spec.Rules)
	if spec.Custom != nil {
		custom := *spec.Custom
		spec.Custom = &custom
	}
	return recognitionSnapshot{spec: spec, rules: slices.Clone(rules)}
}

func (r recognitionSnapshot) matches(spec libricore.RecognitionSpec, rules []builtin.RuleDef) bool {
	return reflect.DeepEqual(r.spec, spec) && slices.Equal(r.rules, rules)
}

func recognizePlanOutline(
	ctx context.Context,
	doc *textio.Document,
	spec libricore.RecognitionSpec,
	rules []builtin.RuleDef,
	hints []outline.HeadingHint,
	splits []libricore.ManualSplit,
) (libricore.Outline, error) {
	out, err := outline.Recognize(ctx, doc, spec, outline.RecognizeOptions{ExtraRules: rules, HeadingHints: hints})
	if err != nil {
		return libricore.Outline{}, err
	}
	return applyPlanManualSplits(doc, out, splits)
}

func applyPlanManualSplits(doc *textio.Document, base libricore.Outline, splits []libricore.ManualSplit) (libricore.Outline, error) {
	if len(splits) == 0 {
		out := base
		out.Nodes = slices.Clone(base.Nodes)
		return out, nil
	}
	for _, sp := range splits {
		if _, err := outline.ValidateManualSplitLine(base, sp.Line); err != nil {
			return libricore.Outline{}, libricore.WrapError(libricore.CodePlanEditsUnmapped, "manual split no longer has a valid chapter anchor", err)
		}
	}
	return outline.ApplyManualSplits(doc, base, splits)
}

func enrichOutlineDiagnostics(
	ctx context.Context,
	doc *textio.Document,
	customRule *libricore.CustomRuleSpec,
	out *libricore.Outline,
) error {
	if out == nil {
		return nil
	}
	if ctx != nil && ctx.Err() != nil {
		return libricore.WrapError(libricore.CodeCanceled, "outline diagnostics canceled", ctx.Err())
	}
	var extraProbe []*outline.CompiledRule
	if customRule != nil {
		if cr, err := outline.CompileCustomProbeRule(*customRule); err == nil {
			extraProbe = []*outline.CompiledRule{cr}
		}
	}
	rep := diagnose.Analyze(ctx, diagnose.Input{
		Entries:         diagnose.EntriesFromOutline(*out),
		RuleSummary:     out.Rule,
		BaseDiagnostics: out.Diagnostics,
		OpenContent:     diagnose.DocumentContentOpener(doc, *out),
		ExtraProbeRules: extraProbe,
	})
	if ctx != nil && ctx.Err() != nil {
		return libricore.WrapError(libricore.CodeCanceled, "outline diagnostics canceled", ctx.Err())
	}
	out.Style = rep.Style
	out.Diagnostics = rep.Diagnostics
	return nil
}

// planSource 应用清洗后重新识别（复用清洗文档与识别缓存），并保留校对使用的原始节点身份。
func (s *Session) planSource(
	ctx context.Context,
	rawDoc *textio.Document,
	sourceOutline libricore.Outline,
	manualSplits []libricore.ManualSplit,
	recipe libricore.Recipe,
	edits libricore.Dispositions,
	rules []builtin.RuleDef,
	emit func(ProgressStage, int),
) (*textio.Document, libricore.Outline, error) {
	if !clean.HasMutatingRules(recipe.Clean) {
		return rawDoc, sourceOutline, nil
	}
	doc, origins, changed, err := s.ensureCleanDocLocked(ctx, recipe.Clean)
	if err != nil {
		return nil, libricore.Outline{}, err
	}
	if !changed {
		return rawDoc, sourceOutline, nil
	}

	if emit != nil {
		emit(StageRecognize, 40)
	}
	baseOut, err := s.ensureCleanOutlineLocked(ctx, doc, recipe.Recognition, rules)
	if err != nil {
		return nil, libricore.Outline{}, err
	}
	splits := mapManualSplitsToClean(origins, manualSplits)
	if len(splits) != len(manualSplits) {
		return nil, libricore.Outline{}, libricore.NewError(libricore.CodePlanEditsUnmapped, "cleaning removed a manual split line")
	}
	out, err := applyPlanManualSplits(doc, baseOut, splits)
	if err != nil {
		return nil, libricore.Outline{}, err
	}
	if err := preserveSourceNodeIDs(sourceOutline, &out, origins, edits); err != nil {
		return nil, libricore.Outline{}, err
	}
	return doc, out, nil
}

// ensureCleanOutlineLocked 需在持有 s.cleanMu 时调用；缓存清洗文档的标题提示与自动识别基线，
// 避免工作台高频预览（如改处置、调切分、改命名模板）反复全书扫描与解析 Markdown AST。
func (s *Session) ensureCleanOutlineLocked(
	ctx context.Context,
	doc *textio.Document,
	spec libricore.RecognitionSpec,
	rules []builtin.RuleDef,
) (libricore.Outline, error) {
	s.mu.Lock()
	if s.cleanDoc == doc && s.cleanOutlineValid && s.cleanRecog.matches(spec, rules) {
		cached := s.cleanBaseOutline
		s.mu.Unlock()
		return cached, nil
	}
	hints := s.cleanHints
	hintsValid := s.cleanDoc == doc && s.cleanHintsValid
	s.mu.Unlock()

	if !hintsValid {
		if doc.Source().Format == libricore.FormatMarkdown {
			headings, err := md.ExtractHeadingHints(ctx, doc)
			if err != nil {
				return libricore.Outline{}, err
			}
			hints = convertHeadingHints(headings)
		} else {
			hints = nil
		}
		s.mu.Lock()
		if s.cleanDoc == doc {
			s.cleanHints = hints
			s.cleanHintsValid = true
		}
		s.mu.Unlock()
	}

	out, err := outline.Recognize(ctx, doc, spec, outline.RecognizeOptions{ExtraRules: rules, HeadingHints: hints})
	if err != nil {
		return libricore.Outline{}, err
	}
	s.mu.Lock()
	if s.cleanDoc == doc {
		s.cleanRecog = captureRecognition(spec, rules)
		s.cleanBaseOutline = out
		s.cleanOutlineValid = true
	}
	s.mu.Unlock()
	return out, nil
}

type chapterAnchor struct {
	kind libricore.NodeKind
	line int
}

// preserveSourceNodeIDs 保留清洗前目录的节点 ID，供校对与前端高亮共同使用。
func preserveSourceNodeIDs(original libricore.Outline, cleaned *libricore.Outline, originLines []int, edits libricore.Dispositions) error {
	sourceIDs := make(map[chapterAnchor]string, len(original.Nodes))
	for _, node := range original.Nodes {
		key := chapterAnchor{kind: node.Kind, line: node.Title.Line}
		sourceIDs[key] = node.ID
	}

	anchors := make([]chapterAnchor, len(cleaned.Nodes))
	counts := make(map[chapterAnchor]int, len(cleaned.Nodes))
	for i, node := range cleaned.Nodes {
		key := chapterAnchor{kind: node.Kind, line: node.Title.Line}
		if key.line >= 0 {
			if key.line >= len(originLines) {
				return libricore.NewError(libricore.CodePlanEditsUnmapped, "cleaned chapter is outside the source line map")
			}
			key.line = originLines[key.line]
		}
		anchors[i] = key
		counts[key]++
	}

	matchedEdits := 0
	for i := range cleaned.Nodes {
		node := &cleaned.Nodes[i]
		key := anchors[i]
		id, found := sourceIDs[key]
		if !found || counts[key] != 1 {
			node.ID = "clean:" + node.ID
			continue
		}
		node.ID = id
		if _, edited := edits[id]; edited {
			matchedEdits++
		}
	}
	if matchedEdits != len(edits) {
		return libricore.NewError(libricore.CodePlanEditsUnmapped, "cleaning changed the anchor of a chapter with user edits")
	}
	return nil
}
