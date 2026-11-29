package outline

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"librikit/libricore"
	"librikit/libricore/textio"
)

// collectCandidatesAndRunes 单遍复用缓冲区读取文档，同步完成每行字数前缀和统计与标题候选行收集。
func collectCandidatesAndRunes(
	ctx context.Context,
	doc *textio.Document,
	reader io.ReaderAt,
	contentRange libricore.Range,
) ([]candidateLine, []int, error) {
	totalLines := doc.LineCount()
	prefix := make([]int, totalLines+1)
	candidates := make([]candidateLine, 0, min(totalLines/10+16, 4096))

	// 复用行字节缓冲，避免对数十万正文行逐行堆分配 string。
	buf := make([]byte, 0, 1024)
	maxCandBytes := int64(DefaultMaxTitleRunes*4 + 64)

	for i := range totalLines {
		if i%4096 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, nil, libricore.WrapError(libricore.CodeCanceled, "candidate scan canceled", err)
			}
		}
		ln, ok := doc.Line(i)
		if !ok {
			break
		}
		prefix[i+1] = prefix[i]
		if ln.Blank {
			continue
		}
		length := ln.ContentEnd - ln.Start
		if length <= 0 {
			continue
		}
		if cap(buf) < int(length) {
			buf = make([]byte, length)
		} else {
			buf = buf[:length]
		}
		if err := textio.ReadIndexedAt(reader, buf, ln.Start); err != nil {
			return nil, nil, err
		}
		prefix[i+1] += countNonSpaceRunesBytes(buf)

		if i < contentRange.StartLine || i > contentRange.EndLine || ln.Continuation || length > maxCandBytes {
			continue
		}
		raw := string(buf)
		if cand, ok := inspectCandidateLine(i, raw, DefaultMaxTitleRunes); ok {
			candidates = append(candidates, cand)
		}
	}
	return candidates, prefix, nil
}

func countNonSpaceRunesBytes(b []byte) int {
	n := 0
	for i := 0; i < len(b); {
		if b[i] < utf8.RuneSelf {
			c := b[i]
			if c != ' ' && c != '\t' && c != '\r' && c != '\n' && c != '\v' && c != '\f' {
				n++
			}
			i++
			continue
		}
		r, size := utf8.DecodeRune(b[i:])
		if !unicode.IsSpace(r) {
			n++
		}
		i += size
	}
	return n
}

func buildFromHints(
	doc *textio.Document,
	reader io.ReaderAt,
	contentRange libricore.Range,
	lineRunesPrefix []int,
	hints []HeadingHint,
) (libricore.Outline, error) {
	hits := make([]matchedHeading, 0, len(hints))
	for _, h := range hints {
		if h.Line < contentRange.StartLine || h.Line > contentRange.EndLine {
			continue
		}
		ln, ok := doc.Line(h.Line)
		if !ok {
			continue
		}
		lvl := h.Level
		if !lvl.Valid() {
			lvl = libricore.LevelChapter
		}
		display := strings.TrimSpace(h.Title)
		if display == "" {
			display = CleanDisplayTitle(h.Raw)
		}
		var ordPtr, ordEndPtr *int
		if ord, ordEnd, hasOrd := ExtractOrdinalRange(display); hasOrd {
			v := ord
			ordPtr = &v
			ordEndPtr = ordEnd
		}
		hits = append(hits, matchedHeading{
			Line:       h.Line,
			StartByte:  ln.Start,
			Raw:        h.Raw,
			Display:    display,
			Ordinal:    ordPtr,
			OrdinalEnd: ordEndPtr,
			Level:      lvl,
			Kind:       libricore.NodeHeading,
			RuleID:     "source:markdown",
			Confidence: 1.0,
		})
	}
	slices.SortFunc(hits, func(a, b matchedHeading) int { return a.Line - b.Line })
	style := detectStyle(hits)
	nodes, skeletons, emptyDiag := buildNodes(doc, contentRange, lineRunesPrefix, hits)
	var diags []libricore.Diagnostic
	if emptyDiag != nil {
		diags = append(diags, *emptyDiag)
	}
	diags = append(diags, detectLevelJumps(hits)...)
	diags = append(diags, denoiseAndDiagnose(doc, reader, nodes, skeletons, "source:markdown")...)
	attachNodeIDsToDiagnostics(diags, nodes)

	out := libricore.Outline{
		Content: contentRange,
		Nodes:   nodes,
		Style:   style,
		Rule: libricore.RuleSummary{
			Winner: libricore.RuleScore{RuleID: "source:markdown", Total: 1},
		},
		Diagnostics: diags,
	}
	if err := out.Validate(); err != nil {
		return libricore.Outline{}, err
	}
	return out, nil
}

func buildNodes(
	doc *textio.Document,
	contentRange libricore.Range,
	lineRunesPrefix []int,
	headings []matchedHeading,
) ([]libricore.Node, map[string]string, *libricore.Diagnostic) {
	if len(headings) == 0 {
		full := libricore.Node{
			ID:          "n0001",
			Kind:        libricore.NodeFullText,
			Title:       libricore.Title{Line: -1},
			Level:       libricore.LevelChapter,
			Range:       contentRange,
			Runes:       rangeRunes(lineRunesPrefix, contentRange.StartLine, contentRange.EndLine+1),
			Confidence:  1.0,
			Disposition: libricore.DispositionInclude,
		}
		diag := &libricore.Diagnostic{
			Code:     libricore.DiagOutlineNoHeading,
			Severity: libricore.SeverityInfo,
			NodeID:   full.ID,
			Line:     -1,
		}
		return []libricore.Node{full}, map[string]string{}, diag
	}

	nodes := make([]libricore.Node, 0, len(headings)+1)
	skeletons := make(map[string]string, len(headings))
	nextID := 1
	genID := func() string {
		id := fmt.Sprintf("n%04d", nextID)
		nextID++
		return id
	}

	if headings[0].Line > contentRange.StartLine {
		prevLine, _ := doc.Line(headings[0].Line - 1)
		fmRange := libricore.Range{
			StartLine: contentRange.StartLine,
			EndLine:   prevLine.Index,
			Start:     contentRange.Start,
			End:       prevLine.End,
		}
		nodes = append(nodes, libricore.Node{
			ID:          genID(),
			Kind:        libricore.NodeFrontMatter,
			Title:       libricore.Title{Line: -1},
			Level:       libricore.LevelChapter,
			Range:       fmRange,
			Runes:       rangeRunes(lineRunesPrefix, fmRange.StartLine, fmRange.EndLine+1),
			Confidence:  1.0,
			Disposition: libricore.DispositionInclude,
		})
	}

	for i, h := range headings {
		endLine := contentRange.EndLine
		endByte := contentRange.End
		if i+1 < len(headings) {
			prevLn, _ := doc.Line(headings[i+1].Line - 1)
			endLine = prevLn.Index
			endByte = prevLn.End
		}
		id := genID()
		skeletons[id] = h.Skeleton
		nodes = append(nodes, libricore.Node{
			ID:   id,
			Kind: h.Kind,
			Title: libricore.Title{
				Raw:        h.Raw,
				Display:    h.Display,
				Ordinal:    h.Ordinal,
				OrdinalEnd: h.OrdinalEnd,
				Line:       h.Line,
			},
			Level: h.Level,
			Range: libricore.Range{
				StartLine: h.Line,
				EndLine:   endLine,
				Start:     h.StartByte,
				End:       endByte,
			},
			Runes:       rangeRunes(lineRunesPrefix, h.Line, endLine+1),
			RuleID:      h.RuleID,
			Confidence:  h.Confidence,
			Disposition: libricore.DispositionInclude,
		})
	}
	return nodes, skeletons, nil
}

func attachNodeIDsToDiagnostics(diags []libricore.Diagnostic, nodes []libricore.Node) {
	for i := range diags {
		if diags[i].NodeID != "" || diags[i].Line < 0 {
			continue
		}
		line := diags[i].Line
		for _, n := range nodes {
			if line >= n.Range.StartLine && line <= n.Range.EndLine {
				diags[i].NodeID = n.ID
				break
			}
		}
	}
}
