package outline

import (
	"io"
	"strconv"
	"strings"

	"librikit/libricore"
	"librikit/libricore/textio"
)

const tinyChapterRuneThreshold = 50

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

// denoiseAndDiagnose 执行一致性去噪与章节质量诊断：仅标记置信度与产出诊断，绝不自动删除内容。
func denoiseAndDiagnose(
	doc *textio.Document,
	reader io.ReaderAt,
	nodes []libricore.Node,
	skeletons map[string]string,
	winnerRuleID string,
) []libricore.Diagnostic {
	var diags []libricore.Diagnostic

	// 1. 一致性去噪：夹在相邻连续编号之间且骨架不一致的章级标题视为疑似误判。
	chapterIndices := make([]int, 0, len(nodes))
	for i, n := range nodes {
		if n.Kind == libricore.NodeHeading && n.Level == libricore.LevelChapter {
			chapterIndices = append(chapterIndices, i)
		}
	}
	for k := 1; k+1 < len(chapterIndices); k++ {
		prevIdx := chapterIndices[k-1]
		curIdx := chapterIndices[k]
		nextIdx := chapterIndices[k+1]

		prevOrd := nodes[prevIdx].Title.Ordinal
		nextOrd := nodes[nextIdx].Title.Ordinal
		if prevOrd == nil || nextOrd == nil {
			continue
		}
		prevEnd := headingEndOrdinal(prevOrd, nodes[prevIdx].Title.OrdinalEnd)
		if *nextOrd != prevEnd+1 {
			continue
		}
		prevSkel := skeletons[nodes[prevIdx].ID]
		nextSkel := skeletons[nodes[nextIdx].ID]
		curSkel := skeletons[nodes[curIdx].ID]
		if prevSkel != "" && prevSkel == nextSkel && curSkel != prevSkel {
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
	}

	// 2. 相邻重名、正文过短与疑似作者感言检测。
	var prevTitle string
	for i := range nodes {
		n := &nodes[i]
		if n.Kind == libricore.NodeFrontMatter || n.Kind == libricore.NodeFullText {
			continue
		}

		// 相邻标题完全相同。
		if n.Title.Display != "" && n.Title.Display == prevTitle {
			diags = append(diags, libricore.Diagnostic{
				Code:     libricore.DiagOutlineDuplicateTitle,
				Severity: libricore.SeverityWarning,
				NodeID:   n.ID,
				Line:     n.Title.Line,
				Params: map[string]string{
					"title": n.Title.Display,
				},
			})
		}
		prevTitle = n.Title.Display

		// 卷/部仅作结构容器，不对其自身空正文报 tiny_chapter。
		isContainer := n.Kind == libricore.NodeHeading && (n.Level == libricore.LevelPart || n.Level == libricore.LevelVolume)
		if !isContainer {
			bodyRunes := estimateBodyRunes(n)
			if bodyRunes < tinyChapterRuneThreshold {
				diags = append(diags, libricore.Diagnostic{
					Code:     libricore.DiagOutlineTinyChapter,
					Severity: libricore.SeverityInfo,
					NodeID:   n.ID,
					Line:     n.Title.Line,
					Params: map[string]string{
						"runes": strconv.Itoa(bodyRunes),
					},
				})
			}

			if isAuthorNote(doc, reader, *n, bodyRunes) {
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
	}

	return diags
}

func estimateBodyRunes(n *libricore.Node) int {
	titleRunes := len([]rune(strings.ReplaceAll(n.Title.Display, " ", "")))
	if n.Runes <= titleRunes {
		return 0
	}
	return n.Runes - titleRunes
}

func isAuthorNote(doc *textio.Document, reader io.ReaderAt, n libricore.Node, bodyRunes int) bool {
	title := n.Title.Display
	for _, kw := range authorNoteTitleKeywords {
		if strings.Contains(title, kw) {
			return true
		}
	}
	if bodyRunes > 400 || n.Title.Line < 0 {
		return false
	}

	// 读取正文前 6 行非空内容评估作者感言结构分。
	var sb strings.Builder
	collected := 0
	for lineNo := n.Title.Line + 1; lineNo <= n.Range.EndLine && collected < 6; lineNo++ {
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
	head := sb.String()
	if head == "" {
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
