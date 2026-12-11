// Package diagnose 实现 LibriKit 的离线确定性结构与质量诊断引擎（单一事实源）。
package diagnose

import (
	"bytes"
	"context"
	"io"
	"maps"
	"slices"
	"strings"

	"librikit/libricore"
	"librikit/libricore/outline"
	"librikit/libricore/textio"
)

// Entry 描述待审计的单个章节摘要，供 libricore/pipeline 与 internal/library 共用。
type Entry struct {
	ID           string
	Kind         libricore.NodeKind
	Title        string
	RawTitle     string
	Skeleton     string // 可选：识别阶段骨架；留空时按需提取
	Ordinal      *int
	OrdinalEnd   *int
	Level        libricore.Level
	HasTitleLine bool
	Runes        int
	BodyRunes    int
	HasBodyRunes bool // 为 true 时优先使用 BodyRunes，避免标题空白影响空章判定
	RuleID       string
	Edited       bool
}

// ContentOpener 按需打开指定章节的正文流（不含标题行，0-based 起始行对齐章内正文行号）。
type ContentOpener func(ctx context.Context, entry Entry) (io.ReadCloser, error)

// PreservedProbe 记录上一轮正文探针在未改动章节上产出的候选标题与拆章动作快照，供增量审计免重扫复用。
type PreservedProbe struct {
	Candidates []libricore.DiagnosticCandidate
	Actions    []libricore.DiagnosticAction
}

// Input 封装诊断引擎的完整输入。
type Input struct {
	Entries                  []Entry
	RuleSummary              libricore.RuleSummary
	BaseDiagnostics          []libricore.Diagnostic
	OpenContent              ContentOpener
	ExtraProbeRules          []*outline.CompiledRule   // 可选：用户自定义规则，优先于内置规则参与正文探针
	PreservedBodyAuthorNotes map[string]struct{}       // 可选：未变更正文的短章复用历史正文感言结论
	PreservedProbes          map[string]PreservedProbe // 可选：未变更正文的异常章复用历史候选标题快照
	BodyCheckIDs             map[string]struct{}       // 可选：非 nil 时进入增量模式，仅重探正文变动的章节
	MaxProbeChapters         int                       // 可选：定向深扫异常章上限，默认 defaultMaxProbeChapters
}

// Report 返回基于当前章节列表计算出的目录风格与完整结构诊断。
type Report struct {
	Style       libricore.Style
	Diagnostics []libricore.Diagnostic
}

// EntriesFromOutline 将 libricore.Outline 节点切片转换为诊断引擎标准输入条目。
func EntriesFromOutline(out libricore.Outline) []Entry {
	entries := make([]Entry, len(out.Nodes))
	for i, n := range out.Nodes {
		hasTitle := (n.Kind == libricore.NodeHeading || n.Kind == libricore.NodeSpecial) && n.Title.Line >= 0
		entries[i] = Entry{
			ID:           n.ID,
			Kind:         n.Kind,
			Title:        n.Title.Display,
			RawTitle:     n.Title.Raw,
			Ordinal:      n.Title.Ordinal,
			OrdinalEnd:   n.Title.OrdinalEnd,
			Level:        n.Level,
			HasTitleLine: hasTitle,
			Runes:        n.Runes,
			RuleID:       n.RuleID,
		}
	}
	return entries
}

// DocumentContentOpener 基于 textio.Document 与 Outline 构造按章正文只读流回调（自动跳过节点首行标题）。
func DocumentContentOpener(doc *textio.Document, out libricore.Outline) ContentOpener {
	if doc == nil || len(out.Nodes) == 0 {
		return nil
	}
	byID := make(map[string]libricore.Node, len(out.Nodes))
	for _, n := range out.Nodes {
		byID[n.ID] = n
	}
	return func(ctx context.Context, entry Entry) (io.ReadCloser, error) {
		node, ok := byID[entry.ID]
		if !ok {
			return io.NopCloser(bytes.NewReader(nil)), nil
		}
		startLine := node.Range.StartLine
		if entry.HasTitleLine && node.Title.Line == node.Range.StartLine {
			startLine++
		}
		if startLine > node.Range.EndLine {
			return io.NopCloser(bytes.NewReader(nil)), nil
		}
		reader, err := doc.OpenReader()
		if err != nil {
			return nil, err
		}
		defer func() { _ = reader.Close() }()

		sr := doc.NewSequentialReader(reader)
		var buf bytes.Buffer
		var scratch []byte
		for lineNo := startLine; lineNo <= node.Range.EndLine; lineNo++ {
			if lineNo%2048 == 0 && ctx.Err() != nil {
				return nil, ctx.Err()
			}
			lineBytes, readErr := sr.ReadLineBytes(lineNo, scratch)
			if readErr != nil {
				return nil, readErr
			}
			scratch = lineBytes
			if buf.Len()+len(lineBytes)+1 > maxProbeBytesPerChapter {
				break
			}
			buf.Write(lineBytes)
			buf.WriteByte('\n')
		}
		return io.NopCloser(bytes.NewReader(buf.Bytes())), nil
	}
}

// Analyze 执行完整两阶段诊断（Fast 元数据审计 + Targeted 定向正文探针），返回排序且去重的 Report。
func Analyze(ctx context.Context, in Input) Report {
	if ctx == nil {
		ctx = context.Background()
	}
	style := DetectStyle(in.Entries)
	activeIndex := make(map[string]int, len(in.Entries))
	for i, e := range in.Entries {
		activeIndex[e.ID] = i
	}

	baseDiags := normalizeBaseDiagnostics(in.BaseDiagnostics, in.Entries, activeIndex, in.RuleSummary)
	if len(in.Entries) == 0 {
		return Report{Style: style, Diagnostics: sortDiagnostics(baseDiags, activeIndex)}
	}

	if len(in.Entries) == 1 && in.Entries[0].Kind == libricore.NodeFullText {
		diags := ensureNoHeadingDiagnostic(baseDiags, in.Entries[0].ID)
		return Report{Style: style, Diagnostics: sortDiagnostics(diags, activeIndex)}
	}

	profile := computeBookProfile(in.Entries)
	tocDiags, tocMemberIdx := detectTOCClusters(in.Entries)
	seqModel := buildSequenceModel(in.Entries, tocMemberIdx)
	baseDiags = dropConvergedLowStructureScore(baseDiags, in.Entries, profile)

	diags := make([]libricore.Diagnostic, 0, len(baseDiags)+len(tocDiags)+16)
	diags = append(diags, baseDiags...)
	diags = append(diags, checkBookHealth(in.Entries, profile, in.RuleSummary)...)
	seqDiags, gapTargets, suspiciousFromSeq := checkSequencesAndLevels(in.Entries, seqModel, profile)
	diags = append(diags, seqDiags...)
	diags = append(diags, tocDiags...)
	chDiags, titleAuthorNoteIDs := checkChaptersQuality(in.Entries, profile, seqModel, tocMemberIdx, suspiciousFromSeq, in.RuleSummary.Winner.RuleID)
	diags = append(diags, chDiags...)

	diags = runContentProbes(ctx, in, profile, gapTargets, titleAuthorNoteIDs, diags)
	sanitizeDiagnosticActions(diags, len(in.Entries), activeIndex)
	return Report{
		Style:       style,
		Diagnostics: sortDiagnostics(diags, activeIndex),
	}
}

func normalizeBaseDiagnostics(
	base []libricore.Diagnostic,
	entries []Entry,
	activeIndex map[string]int,
	summary libricore.RuleSummary,
) []libricore.Diagnostic {
	if len(base) == 0 {
		return nil
	}
	out := make([]libricore.Diagnostic, 0, len(base))
	seenGlobal := make(map[string]struct{})
	seenRecovered := make(map[string]struct{})

	for _, d := range base {
		switch d.Code {
		case libricore.DiagTextIOLowConfidence, libricore.DiagTextIOMaybeWrongCharset:
			if _, dup := seenGlobal[d.Code]; dup {
				continue
			}
			seenGlobal[d.Code] = struct{}{}
			norm := cloneDiag(d)
			norm.Scope = libricore.ScopeBook
			norm.Source = libricore.SourceTextIO
			norm.NodeID = ""
			norm.Line = -1
			out = append(out, norm)

		case libricore.DiagOutlineLowStructureScore:
			if _, dup := seenGlobal[d.Code]; dup {
				continue
			}
			seenGlobal[d.Code] = struct{}{}
			norm := cloneDiag(d)
			norm.Scope = libricore.ScopeBook
			norm.Source = libricore.SourceOutline
			norm.NodeID = ""
			norm.Line = -1
			if len(norm.Actions) == 0 {
				norm.Actions = buildRuleSwitchActions(summary)
			}
			out = append(out, norm)

		case libricore.DiagOutlineRecovered:
			idx, ok := activeIndex[d.NodeID]
			if !ok || entries[idx].Edited {
				continue
			}
			if _, dup := seenRecovered[d.NodeID]; dup {
				continue
			}
			seenRecovered[d.NodeID] = struct{}{}
			norm := cloneDiag(d)
			norm.Scope = libricore.ScopeChapter
			norm.Source = libricore.SourceOutline
			norm.Line = -1
			out = append(out, norm)

		case libricore.DiagCleanMojibakeLine:
			norm := cloneDiag(d)
			if norm.Scope == "" {
				if norm.NodeID != "" {
					norm.Scope = libricore.ScopeChapter
				} else {
					norm.Scope = libricore.ScopeBook
				}
			}
			if norm.Source == "" {
				norm.Source = libricore.SourceClean
			}
			out = append(out, norm)
		}
	}
	return out
}

func ensureNoHeadingDiagnostic(base []libricore.Diagnostic, fullNodeID string) []libricore.Diagnostic {
	out := make([]libricore.Diagnostic, 0, len(base)+1)
	out = append(out, base...)
	out = append(out, libricore.Diagnostic{
		Code:     libricore.DiagOutlineNoHeading,
		Severity: libricore.SeverityInfo,
		Scope:    libricore.ScopeBook,
		Source:   libricore.SourceDiagnose,
		NodeID:   fullNodeID,
		Line:     -1,
		Actions:  []libricore.DiagnosticAction{{Kind: libricore.DiagActionOpenRecognition}},
	})
	return out
}

func cloneDiag(d libricore.Diagnostic) libricore.Diagnostic {
	cp := d
	if len(d.Params) > 0 {
		cp.Params = maps.Clone(d.Params)
	}
	if len(d.Candidates) > 0 {
		cp.Candidates = slices.Clone(d.Candidates)
	}
	if len(d.Actions) > 0 {
		cp.Actions = make([]libricore.DiagnosticAction, len(d.Actions))
		for i, a := range d.Actions {
			cp.Actions[i] = a
			if len(a.ChapterIDs) > 0 {
				cp.Actions[i].ChapterIDs = slices.Clone(a.ChapterIDs)
			}
		}
	}
	return cp
}

// sanitizeDiagnosticActions 在引擎出口统一收口动作安全不变量（首章禁并入、末章禁删除、有效拆章行），
// 避免各检查器重复维护边界判断导致遗漏。
func sanitizeDiagnosticActions(diags []libricore.Diagnostic, totalEntries int, activeIndex map[string]int) {
	for i := range diags {
		d := &diags[i]
		if len(d.Actions) == 0 {
			continue
		}
		nodeIdx, hasNode := activeIndex[d.NodeID]
		filtered := d.Actions[:0]
		for _, a := range d.Actions {
			switch a.Kind {
			case libricore.DiagActionAttachPrevious:
				if !hasNode || nodeIdx <= 0 {
					continue
				}
			case libricore.DiagActionDeleteChapter:
				if len(a.ChapterIDs) > 0 {
					valid := make([]string, 0, len(a.ChapterIDs))
					for _, id := range a.ChapterIDs {
						if _, ok := activeIndex[id]; ok {
							valid = append(valid, id)
						}
					}
					if len(valid) == 0 || len(valid) >= totalEntries {
						continue
					}
					a.ChapterIDs = valid
				} else if !hasNode || totalEntries <= 1 {
					continue
				}
			case libricore.DiagActionSplitAtLine:
				if !hasNode || a.Line < 1 {
					continue
				}
			case libricore.DiagActionSwitchRule:
				if a.RuleID == "" {
					continue
				}
			}
			filtered = append(filtered, a)
		}
		if len(filtered) == 0 {
			d.Actions = nil
		} else {
			d.Actions = filtered
		}
	}
}

// dropConvergedLowStructureScore 当用户手动拆改后当前目录不再稀疏或过密时，自动收敛过期的识别阶段低分提示。
func dropConvergedLowStructureScore(
	base []libricore.Diagnostic,
	entries []Entry,
	profile bookProfile,
) []libricore.Diagnostic {
	if len(base) == 0 || profile.sizes.Count < 3 || isSparseBook(profile) || isDenseBook(profile) {
		return base
	}
	anyManualFix := false
	for _, e := range entries {
		if e.Edited || e.RuleID == outline.RuleIDManualSplit {
			anyManualFix = true
			break
		}
	}
	if !anyManualFix {
		return base
	}
	out := make([]libricore.Diagnostic, 0, len(base))
	for _, d := range base {
		if d.Code == libricore.DiagOutlineLowStructureScore {
			continue
		}
		out = append(out, d)
	}
	return out
}

func sortDiagnostics(diags []libricore.Diagnostic, activeIndex map[string]int) []libricore.Diagnostic {
	if len(diags) <= 1 {
		return diags
	}
	scopeRank := func(s libricore.DiagnosticScope) int {
		if s == libricore.ScopeBook {
			return 0
		}
		return 1
	}
	sevRank := func(s libricore.Severity) int {
		switch s {
		case libricore.SeverityError:
			return 0
		case libricore.SeverityWarning:
			return 1
		default:
			return 2
		}
	}
	nodePos := func(id string) int {
		if idx, ok := activeIndex[id]; ok {
			return idx
		}
		return 1 << 30
	}
	slices.SortStableFunc(diags, func(a, b libricore.Diagnostic) int {
		if sr := scopeRank(a.Scope) - scopeRank(b.Scope); sr != 0 {
			return sr
		}
		if sv := sevRank(a.Severity) - sevRank(b.Severity); sv != 0 {
			return sv
		}
		if np := nodePos(a.NodeID) - nodePos(b.NodeID); np != 0 {
			return np
		}
		if a.Line != b.Line {
			return a.Line - b.Line
		}
		return strings.Compare(a.Code, b.Code)
	})
	return diags
}
