package outline

import (
	"fmt"
	"io"
	"slices"
	"strings"

	"librikit/libricore"
	"librikit/libricore/textio"
)

const (
	// RuleIDManualSplit 标识由用户在工作台手工拆出的章节节点。
	RuleIDManualSplit = "manual:split"
	// MaxManualSplits 限制单个会话允许叠加的最大手工切分点数量，防止恶意或异常输入。
	MaxManualSplits = 2000
)

// ValidateManualSplitLine 校验指定 0-based 行号是否可作为合法手工切分点（必须严格位于某节点内部）。
func ValidateManualSplitLine(out libricore.Outline, line int) (string, error) {
	if line < 0 {
		return "", libricore.NewError(libricore.CodeRecipeInvalid, "manual split line must be non-negative")
	}
	for _, n := range out.Nodes {
		if line >= n.Range.StartLine && line <= n.Range.EndLine {
			if line == n.Range.StartLine {
				return "", libricore.NewError(libricore.CodeRecipeInvalid, "line is already the start of a chapter")
			}
			return n.ID, nil
		}
	}
	return "", libricore.NewError(libricore.CodeRecipeInvalid, "manual split line is outside outline content")
}

// ApplyManualSplits 在自动识别基线目录上确定性地重放手工切分点，返回通过不变量校验的新目录。
// 越界或已恰为现有节点首行的切分点会被静默忽略，确保重识别或清洗重定位后安全降级。
func ApplyManualSplits(
	doc *textio.Document,
	base libricore.Outline,
	splits []libricore.ManualSplit,
) (libricore.Outline, error) {
	if doc == nil {
		return libricore.Outline{}, libricore.NewError(libricore.CodeInputEmpty, "nil document")
	}
	if len(splits) == 0 || len(base.Nodes) == 0 || base.Content.Empty() {
		return cloneOutlineShallow(base), nil
	}
	if len(splits) > MaxManualSplits {
		return libricore.Outline{}, libricore.NewError(libricore.CodeRecipeInvalid, "too many manual splits")
	}

	normalized := normalizeManualSplits(splits, base.Content)
	if len(normalized) == 0 {
		return cloneOutlineShallow(base), nil
	}

	reader, err := doc.OpenReader()
	if err != nil {
		return libricore.Outline{}, err
	}
	defer func() { _ = reader.Close() }()

	nextNodes := make([]libricore.Node, 0, len(base.Nodes)+len(normalized))
	splitFullText := false
	spIdx := 0

	for _, node := range base.Nodes {
		// 跳过落在当前节点之前的拆点或恰好位于当前节点首行的拆点（已有标题边界）。
		for spIdx < len(normalized) && normalized[spIdx].Line <= node.Range.StartLine {
			spIdx++
		}
		startSp := spIdx
		for spIdx < len(normalized) && normalized[spIdx].Line <= node.Range.EndLine {
			spIdx++
		}
		inner := normalized[startSp:spIdx]
		if len(inner) == 0 {
			nextNodes = append(nextNodes, node)
			continue
		}

		pieces, err := splitSingleNode(doc, reader, node, inner)
		if err != nil {
			return libricore.Outline{}, err
		}
		if node.Kind == libricore.NodeFullText {
			splitFullText = true
		}
		nextNodes = append(nextNodes, pieces...)
	}

	out := libricore.Outline{
		Content:     base.Content,
		Nodes:       nextNodes,
		Style:       detectStyleFromNodes(nextNodes),
		Rule:        base.Rule,
		Diagnostics: rebuildDiagnosticsAfterSplits(base.Diagnostics, nextNodes, splitFullText),
	}
	if err := out.Validate(); err != nil {
		return libricore.Outline{}, err
	}
	return out, nil
}

func normalizeManualSplits(splits []libricore.ManualSplit, content libricore.Range) []libricore.ManualSplit {
	byLine := make(map[int]libricore.ManualSplit, len(splits))
	for _, sp := range splits {
		if sp.Line <= content.StartLine || sp.Line > content.EndLine {
			continue
		}
		lvl := sp.Level
		if !lvl.Valid() {
			lvl = libricore.LevelChapter
		}
		byLine[sp.Line] = libricore.ManualSplit{
			Line:  sp.Line,
			Title: strings.TrimSpace(sp.Title),
			Level: lvl,
		}
	}
	if len(byLine) == 0 {
		return nil
	}
	out := make([]libricore.ManualSplit, 0, len(byLine))
	for _, sp := range byLine {
		out = append(out, sp)
	}
	slices.SortFunc(out, func(a, b libricore.ManualSplit) int {
		return a.Line - b.Line
	})
	return out
}

func splitSingleNode(
	doc *textio.Document,
	reader io.ReaderAt,
	node libricore.Node,
	inner []libricore.ManualSplit,
) ([]libricore.Node, error) {
	pieces := make([]libricore.Node, 0, len(inner)+1)

	// 左侧保留原节点身份（full_text 降级为 front_matter 以满足 Outline 不变量）。
	leftEndLine := inner[0].Line - 1
	leftRange, err := subRangeForLines(doc, node.Range, node.Range.StartLine, leftEndLine)
	if err != nil {
		return nil, err
	}
	leftRunes, err := countRangeRunes(doc, reader, leftRange)
	if err != nil {
		return nil, err
	}
	left := node
	left.Range = leftRange
	left.Runes = leftRunes
	if left.Kind == libricore.NodeFullText {
		left.Kind = libricore.NodeFrontMatter
		left.Title = libricore.Title{Line: -1}
		left.Level = libricore.LevelChapter
		left.Disposition = libricore.DispositionInclude
	}
	pieces = append(pieces, left)

	for i, sp := range inner {
		endLine := node.Range.EndLine
		if i+1 < len(inner) {
			endLine = inner[i+1].Line - 1
		}
		rng, err := subRangeForLines(doc, node.Range, sp.Line, endLine)
		if err != nil {
			return nil, err
		}
		runes, err := countRangeRunes(doc, reader, rng)
		if err != nil {
			return nil, err
		}
		rawLine, _ := doc.ReadLineAt(reader, sp.Line)
		display := sp.Title
		if display == "" {
			display = CleanDisplayTitle(rawLine)
		}
		if display == "" {
			display = fmt.Sprintf("L%d", sp.Line+1)
		}
		var ordPtr, ordEndPtr *int
		if ord, ordEnd, hasOrd := ExtractOrdinalRange(display); hasOrd {
			v := ord
			ordPtr = &v
			ordEndPtr = ordEnd
		}
		pieces = append(pieces, libricore.Node{
			ID:   ManualSplitNodeID(sp.Line),
			Kind: libricore.NodeHeading,
			Title: libricore.Title{
				Raw:        strings.TrimSpace(rawLine),
				Display:    display,
				Ordinal:    ordPtr,
				OrdinalEnd: ordEndPtr,
				Line:       sp.Line,
			},
			Level:       sp.Level,
			Range:       rng,
			Runes:       runes,
			RuleID:      RuleIDManualSplit,
			Confidence:  1.0,
			Disposition: libricore.DispositionInclude,
		})
	}
	return pieces, nil
}

// ManualSplitNodeID 根据 0-based 切分行号生成确定性节点 ID，避免与自动识别节点（n0001）冲突。
func ManualSplitNodeID(line int) string {
	return fmt.Sprintf("m%06d", line)
}

func subRangeForLines(doc *textio.Document, parent libricore.Range, startLine, endLine int) (libricore.Range, error) {
	startLn, okS := doc.Line(startLine)
	endLn, okE := doc.Line(endLine)
	if !okS || !okE || startLine > endLine {
		return libricore.Range{}, libricore.NewError(libricore.CodePlanNoChapters, "invalid manual split line range")
	}
	startByte := startLn.Start
	if startLine == parent.StartLine {
		startByte = parent.Start
	}
	endByte := endLn.End
	if endLine == parent.EndLine {
		endByte = parent.End
	}
	return libricore.Range{
		StartLine: startLine,
		EndLine:   endLine,
		Start:     startByte,
		End:       endByte,
	}, nil
}

func countRangeRunes(doc *textio.Document, reader io.ReaderAt, rng libricore.Range) (int, error) {
	buf := make([]byte, 0, 1024)
	total := 0
	for i := rng.StartLine; i <= rng.EndLine; i++ {
		ln, ok := doc.Line(i)
		if !ok || ln.Blank {
			continue
		}
		segStart := max(ln.Start, rng.Start)
		segEnd := min(ln.ContentEnd, rng.End)
		if segEnd <= segStart {
			continue
		}
		need := int(segEnd - segStart)
		if cap(buf) < need {
			buf = make([]byte, need)
		} else {
			buf = buf[:need]
		}
		if err := textio.ReadIndexedAt(reader, buf, segStart); err != nil {
			return 0, err
		}
		total += countNonSpaceRunesBytes(buf)
	}
	return total, nil
}

func detectStyleFromNodes(nodes []libricore.Node) libricore.Style {
	hasPart := false
	hasVolume := false
	for _, n := range nodes {
		if n.Kind != libricore.NodeHeading {
			continue
		}
		switch n.Level {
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

func rebuildDiagnosticsAfterSplits(diags []libricore.Diagnostic, nodes []libricore.Node, dropNoHeading bool) []libricore.Diagnostic {
	if len(diags) == 0 {
		return nil
	}
	out := make([]libricore.Diagnostic, 0, len(diags))
	for _, d := range diags {
		if dropNoHeading && d.Code == libricore.DiagOutlineNoHeading {
			continue
		}
		if d.Line >= 0 {
			d.NodeID = ""
		}
		out = append(out, d)
	}
	attachNodeIDsToDiagnostics(out, nodes)
	return out
}

func cloneOutlineShallow(o libricore.Outline) libricore.Outline {
	out := o
	out.Nodes = slices.Clone(o.Nodes)
	out.Diagnostics = slices.Clone(o.Diagnostics)
	return out
}
