package diagnose

import (
	"bufio"
	"context"
	"errors"
	"io"
	"strings"

	"librikit/libricore"
)

const (
	// AuthorNoteMaxBodyRunes 是正文前几行启发式判定作者感言的正文字数上限。
	AuthorNoteMaxBodyRunes = 400
	// AuthorNoteHeadLines 是正文启发式判定作者感言所需的最多非空行数。
	AuthorNoteHeadLines = 6

	maxAuthorNoteProbeBytes = 32 * 1024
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

// HasAuthorNoteTitleKeyword 判断章节标题是否包含典型作者感言/请假/公告关键词。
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

func appendBodyAuthorNotes(
	ctx context.Context,
	in Input,
	titleAuthorNoteIDs map[string]struct{},
	diags []libricore.Diagnostic,
) []libricore.Diagnostic {
	seen := make(map[string]struct{}, len(titleAuthorNoteIDs))
	for id := range titleAuthorNoteIDs {
		seen[id] = struct{}{}
	}
	for _, e := range in.Entries {
		if isStructuralContainer(e) {
			continue
		}
		if _, already := seen[e.ID]; already {
			continue
		}
		bodyRunes := entryBodyRunes(e)
		if bodyRunes <= 0 || bodyRunes > AuthorNoteMaxBodyRunes {
			continue
		}
		needProbe := in.BodyCheckIDs == nil
		if !needProbe {
			_, needProbe = in.BodyCheckIDs[e.ID]
		}
		if !needProbe {
			if _, preserved := in.PreservedBodyAuthorNotes[e.ID]; preserved {
				seen[e.ID] = struct{}{}
				diags = append(diags, buildBodyAuthorNoteDiag(e))
			}
			continue
		}
		if in.OpenContent == nil || ctx.Err() != nil {
			continue
		}
		if probeBodyAuthorNote(ctx, in.OpenContent, e, bodyRunes) {
			seen[e.ID] = struct{}{}
			diags = append(diags, buildBodyAuthorNoteDiag(e))
		}
	}
	return diags
}

func buildBodyAuthorNoteDiag(e Entry) libricore.Diagnostic {
	return libricore.Diagnostic{
		Code:     libricore.DiagOutlineAuthorNote,
		Severity: libricore.SeverityInfo,
		Scope:    libricore.ScopeChapter,
		Source:   libricore.SourceDiagnose,
		NodeID:   e.ID,
		Line:     -1,
		Params:   map[string]string{"title": e.Title},
		Actions: []libricore.DiagnosticAction{
			{Kind: libricore.DiagActionDeleteChapter},
			{Kind: libricore.DiagActionAttachPrevious},
		},
	}
}

func probeBodyAuthorNote(ctx context.Context, opener ContentOpener, e Entry, bodyRunes int) bool {
	rc, err := opener(ctx, e)
	if err != nil || rc == nil {
		return false
	}
	defer func() { _ = rc.Close() }()

	br := bufio.NewReaderSize(io.LimitReader(rc, maxAuthorNoteProbeBytes), 8*1024)
	var sb strings.Builder
	collected := 0
	for collected < AuthorNoteHeadLines {
		rawLine, readErr := br.ReadString('\n')
		if readErr != nil && !errors.Is(readErr, io.EOF) {
			break
		}
		line := strings.TrimSpace(rawLine)
		if line != "" {
			sb.WriteString(line)
			sb.WriteByte('\n')
			collected++
		}
		if errors.Is(readErr, io.EOF) {
			break
		}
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
