package outline

import (
	"io"
	"strings"

	"librikit/libricore"
	"librikit/libricore/textio"
)

var (
	authorNoteTitleKeywords = []string{
		"请假", "感言", "上架", "求票", "求月票", "求订阅", "求推荐",
		"作者的话", "作者有话", "有话说", "有话要说", "卷末小结", "卷首语",
		"完本感言", "完结感言", "完结撒花", "新书", "断更", "停更",
		"恢复更新", "加更", "通知", "公告", "致谢",
	}
	metaFirstPersonTokens = []string{"我", "笔者", "作者", "本人", "咱"}
	metaContextTokens     = []string{
		"明天", "今天", "这章", "这一章", "下一章", "更新", "码字", "存稿",
		"大家", "读者", "月票", "推荐票", "订阅", "抱歉", "不好意思", "请假", "加更", "谢谢",
	}
	dialogueMarkers = []string{"“", "”", "「", "」", "『", "』", "说道", "问道", "答道", "笑道", "喊道", "低声"}
)

// denoiseAndDiagnose 执行一致性去噪与章节质量诊断：复用 audit.go 单一规则源并补跑正文前几行作者感言启发式。
func denoiseAndDiagnose(
	doc *textio.Document,
	reader io.ReaderAt,
	nodes []libricore.Node,
	skeletons map[string]string,
	winnerRuleID string,
) []libricore.Diagnostic {
	auditEntries := make([]AuditEntry, len(nodes))
	for i, n := range nodes {
		auditEntries[i] = AuditEntry{
			ID:           n.ID,
			Kind:         n.Kind,
			Title:        n.Title.Display,
			RawTitle:     n.Title.Raw,
			Skeleton:     skeletons[n.ID],
			Ordinal:      n.Title.Ordinal,
			OrdinalEnd:   n.Title.OrdinalEnd,
			Level:        n.Level,
			HasTitleLine: n.Title.Line >= 0,
			Line:         n.Title.Line,
			Runes:        n.Runes,
			RuleID:       n.RuleID,
		}
	}

	var diags []libricore.Diagnostic

	// 1. 一致性去噪：夹在相邻连续编号之间且骨架不一致的章级标题降权并产出诊断。
	for _, curIdx := range suspiciousChapterIndices(auditEntries) {
		if nodes[curIdx].Confidence > 0.4 {
			nodes[curIdx].Confidence = 0.4
		}
		diags = append(diags, libricore.Diagnostic{
			Code:     libricore.DiagOutlineSuspiciousTitle,
			Severity: libricore.SeverityWarning,
			NodeID:   nodes[curIdx].ID,
			Line:     nodes[curIdx].Title.Line,
			Params: map[string]string{
				"title": nodes[curIdx].Title.Display,
				"rule":  firstNonEmpty(nodes[curIdx].RuleID, winnerRuleID),
			},
		})
	}

	// 2. 复用统一结构质量审计（相邻重名、极短章节与标题型作者感言）。
	qualityDiags := auditChapterQuality(auditEntries)
	diags = append(diags, qualityDiags...)

	// 3. 补跑正文前若干非空行的作者感言启发式（跳过已被标题关键词命中的节点）。
	titleAuthorNotes := make(map[string]struct{})
	for _, d := range qualityDiags {
		if d.Code == libricore.DiagOutlineAuthorNote && d.NodeID != "" {
			titleAuthorNotes[d.NodeID] = struct{}{}
		}
	}
	for i := range nodes {
		n := &nodes[i]
		if n.Kind == libricore.NodeFrontMatter || n.Kind == libricore.NodeFullText {
			continue
		}
		if n.Kind == libricore.NodeHeading && (n.Level == libricore.LevelPart || n.Level == libricore.LevelVolume) {
			continue
		}
		if _, already := titleAuthorNotes[n.ID]; already {
			continue
		}
		bodyRunes := entryBodyRunes(auditEntries[i])
		if isAuthorNoteBody(doc, reader, *n, bodyRunes) {
			diags = append(diags, libricore.Diagnostic{
				Code:     libricore.DiagOutlineAuthorNote,
				Severity: libricore.SeverityInfo,
				NodeID:   n.ID,
				Line:     n.Title.Line,
				Params: map[string]string{
					"title": n.Title.Display,
				},
			})
		}
	}

	return diags
}

func isAuthorNoteBody(doc *textio.Document, reader io.ReaderAt, n libricore.Node, bodyRunes int) bool {
	if bodyRunes > AuthorNoteMaxBodyRunes || n.Title.Line < 0 {
		return false
	}

	var sb strings.Builder
	collected := 0
	for lineNo := n.Title.Line + 1; lineNo <= n.Range.EndLine && collected < AuthorNoteHeadLines; lineNo++ {
		ln, ok := doc.Line(lineNo)
		if !ok || ln.Blank {
			continue
		}
		text, err := doc.ReadLineAt(reader, lineNo)
		if err != nil {
			break
		}
		sb.WriteString(text)
		sb.WriteByte('\n')
		collected++
	}
	return IsAuthorNoteHead(sb.String(), bodyRunes)
}

func containsAny(s string, tokens []string) bool {
	for _, tok := range tokens {
		if strings.Contains(s, tok) {
			return true
		}
	}
	return false
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
