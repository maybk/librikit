package library

import (
	"bufio"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"librikit/internal/apperr"
	"librikit/internal/storage"
	"librikit/libricore"
	"librikit/libricore/outline"
)

const maxAuthorNoteProbeBytes = 32 * 1024

type diagRefreshOptions struct {
	// touchedIDs 标记本次被用户编辑或直接结构操作确认过的章节，用于自动收敛 outline.recovered。
	touchedIDs map[string]struct{}
	// bodyCheckedIDs 标记本次正文发生变动的章节，仅对其中的短章流式重检前若干非空行作者感言启发式。
	bodyCheckedIDs map[string]struct{}
}

func idSet(ids ...string) map[string]struct{} {
	if len(ids) == 0 {
		return nil
	}
	set := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		if id != "" {
			set[id] = struct{}{}
		}
	}
	return set
}

// OpenBook 在单次写锁下打开受管书籍：刷新最近打开时间、对历史旧书诊断与风格做幂等校准，并返回最新状态。
func (m *Manager) OpenBook(bookID string) (BookState, error) {
	unlock, err := m.lockBook(bookID)
	if err != nil {
		return BookState{}, err
	}
	defer unlock()

	dir, err := m.bookDir(bookID)
	if err != nil {
		return BookState{}, err
	}
	state, err := m.loadStateLocked(bookID)
	if err != nil {
		return BookState{}, err
	}
	state.Book.LastOpenedAt = m.nowRFC3339()
	refreshBookDiagnostics("", &state.Book, state.Outline, diagRefreshOptions{})
	if err := writeJSONPrivate(filepath.Join(dir, manifestFileName), state.Book); err != nil {
		return BookState{}, apperr.Wrap(apperr.CodeInternal, "save book manifest", err)
	}
	return state, nil
}

// refreshChapterOrdinal 根据当前展示标题重新提取章节序号（特殊章、前言与全文节点始终清空序号）。
func refreshChapterOrdinal(ch *ChapterEntry) {
	if ch == nil {
		return
	}
	if !ch.HasTitleLine ||
		ch.Kind == libricore.NodeSpecial ||
		ch.Kind == libricore.NodeFrontMatter ||
		ch.Kind == libricore.NodeFullText {
		ch.Ordinal = nil
		ch.OrdinalEnd = nil
		return
	}
	if ord, ordEnd, ok := outline.ExtractOrdinalRange(ch.Title); ok {
		ch.Ordinal = new(ord)
		ch.OrdinalEnd = ordEnd
		return
	}
	ch.Ordinal = nil
	ch.OrdinalEnd = nil
}

// refreshBookDiagnostics 以受管书库当前活跃章节为唯一事实源，实时刷新 OutlineStyle 与 Diagnostics，
// 并将全部章节级与全局诊断的 Line 统一规范为 -1（彻底脱离外部原文件绝对行号）。
func refreshBookDiagnostics(
	bookDir string,
	manifest *BookManifest,
	bookOutline BookOutline,
	opts diagRefreshOptions,
) {
	activeByID, entries := buildAuditEntries(bookOutline.Chapters)
	auditRes := outline.Audit(entries, outline.AuditOptions{
		DefaultRuleID: manifest.RuleSummary.Winner.RuleID,
	})
	manifest.OutlineStyle = auditRes.Style

	auditAuthorNoteIDs := make(map[string]struct{})
	for _, d := range auditRes.Diagnostics {
		if d.Code == libricore.DiagOutlineAuthorNote && d.NodeID != "" {
			auditAuthorNoteIDs[d.NodeID] = struct{}{}
		}
	}

	globalDiags, recoveredDiags, preservedBodyNotes, seenBodyNotes := preserveRecognizedDiagnostics(
		manifest.Diagnostics,
		activeByID,
		auditAuthorNoteIDs,
		opts,
	)
	if bookDir != "" && len(opts.bodyCheckedIDs) > 0 {
		detected := detectBodyAuthorNotes(
			bookDir,
			bookOutline.Chapters,
			opts.bodyCheckedIDs,
			auditAuthorNoteIDs,
			seenBodyNotes,
		)
		preservedBodyNotes = append(preservedBodyNotes, detected...)
	}

	total := len(globalDiags) + len(auditRes.Diagnostics) + len(recoveredDiags) + len(preservedBodyNotes)
	out := make([]libricore.Diagnostic, 0, total)
	out = append(out, globalDiags...)
	out = append(out, auditRes.Diagnostics...)
	out = append(out, recoveredDiags...)
	out = append(out, preservedBodyNotes...)
	manifest.Diagnostics = out
}

func buildAuditEntries(chapters []ChapterEntry) (map[string]ChapterEntry, []outline.AuditEntry) {
	activeByID := make(map[string]ChapterEntry, len(chapters))
	entries := make([]outline.AuditEntry, len(chapters))
	for i, ch := range chapters {
		activeByID[ch.ID] = ch
		entries[i] = outline.AuditEntry{
			ID:           ch.ID,
			Kind:         ch.Kind,
			Title:        ch.Title,
			RawTitle:     ch.RawTitle,
			Ordinal:      ch.Ordinal,
			OrdinalEnd:   ch.OrdinalEnd,
			Level:        ch.Level,
			HasTitleLine: ch.HasTitleLine,
			Line:         -1,
			Runes:        ch.Runes,
			BodyRunes:    chapterBodyRunes(ch),
			HasBodyRunes: true,
			RuleID:       ch.RuleID,
			Edited:       ch.Edited,
		}
	}
	return activeByID, entries
}

func preserveRecognizedDiagnostics(
	existing []libricore.Diagnostic,
	activeByID map[string]ChapterEntry,
	auditAuthorNoteIDs map[string]struct{},
	opts diagRefreshOptions,
) (globalDiags, recoveredDiags, bodyNotes []libricore.Diagnostic, seenBodyNotes map[string]struct{}) {
	seenGlobal := make(map[string]struct{})
	seenRecovered := make(map[string]struct{})
	seenBodyNotes = make(map[string]struct{})

	for _, d := range existing {
		switch d.Code {
		case libricore.DiagTextIOLowConfidence,
			libricore.DiagTextIOMaybeWrongCharset,
			libricore.DiagOutlineLowStructureScore:
			if _, dup := seenGlobal[d.Code]; dup {
				continue
			}
			seenGlobal[d.Code] = struct{}{}
			norm := d
			norm.NodeID = ""
			norm.Line = -1
			globalDiags = append(globalDiags, norm)

		case libricore.DiagOutlineRecovered:
			if d.NodeID == "" {
				continue
			}
			ch, exists := activeByID[d.NodeID]
			if !exists || ch.Edited {
				continue
			}
			if _, touched := opts.touchedIDs[d.NodeID]; touched {
				continue
			}
			if _, dup := seenRecovered[d.NodeID]; dup {
				continue
			}
			seenRecovered[d.NodeID] = struct{}{}
			norm := d
			norm.Line = -1
			recoveredDiags = append(recoveredDiags, norm)

		case libricore.DiagOutlineAuthorNote:
			if d.NodeID == "" {
				continue
			}
			if _, alreadyByTitle := auditAuthorNoteIDs[d.NodeID]; alreadyByTitle {
				continue
			}
			if _, willRecheck := opts.bodyCheckedIDs[d.NodeID]; willRecheck {
				continue
			}
			ch, exists := activeByID[d.NodeID]
			if !exists || isStructuralContainerChapter(ch) || chapterBodyRunes(ch) > outline.AuthorNoteMaxBodyRunes {
				continue
			}
			if _, dup := seenBodyNotes[d.NodeID]; dup {
				continue
			}
			seenBodyNotes[d.NodeID] = struct{}{}
			bodyNotes = append(bodyNotes, libricore.Diagnostic{
				Code:     libricore.DiagOutlineAuthorNote,
				Severity: libricore.SeverityInfo,
				NodeID:   ch.ID,
				Line:     -1,
				Params:   map[string]string{"title": ch.Title},
			})
		}
	}
	return globalDiags, recoveredDiags, bodyNotes, seenBodyNotes
}

func detectBodyAuthorNotes(
	bookDir string,
	chapters []ChapterEntry,
	bodyCheckedIDs map[string]struct{},
	auditAuthorNoteIDs map[string]struct{},
	seenBodyNotes map[string]struct{},
) []libricore.Diagnostic {
	var detected []libricore.Diagnostic
	for _, ch := range chapters {
		if _, check := bodyCheckedIDs[ch.ID]; !check {
			continue
		}
		if isStructuralContainerChapter(ch) {
			continue
		}
		if _, already := auditAuthorNoteIDs[ch.ID]; already {
			continue
		}
		if _, dup := seenBodyNotes[ch.ID]; dup {
			continue
		}
		bodyRunes := chapterBodyRunes(ch)
		if bodyRunes <= 0 || bodyRunes > outline.AuthorNoteMaxBodyRunes {
			continue
		}
		if isChapterBodyAuthorNote(bookDir, ch.ID, bodyRunes) {
			seenBodyNotes[ch.ID] = struct{}{}
			detected = append(detected, libricore.Diagnostic{
				Code:     libricore.DiagOutlineAuthorNote,
				Severity: libricore.SeverityInfo,
				NodeID:   ch.ID,
				Line:     -1,
				Params:   map[string]string{"title": ch.Title},
			})
		}
	}
	return detected
}

func isStructuralContainerChapter(ch ChapterEntry) bool {
	if ch.Kind == libricore.NodeFrontMatter || ch.Kind == libricore.NodeFullText {
		return true
	}
	return ch.Kind == libricore.NodeHeading && (ch.Level == libricore.LevelPart || ch.Level == libricore.LevelVolume)
}

func chapterBodyRunes(ch ChapterEntry) int {
	if ch.Bytes <= 0 || ch.Lines <= 0 {
		return 0
	}
	if !ch.HasTitleLine {
		return max(0, ch.Runes)
	}
	return max(0, ch.Runes-utf8.RuneCountInString(ch.Title))
}

func isChapterBodyAuthorNote(bookDir, chapterID string, bodyRunes int) bool {
	chPath, err := chapterFilePath(bookDir, chapterID)
	if err != nil {
		return false
	}
	f, info, err := storage.OpenRegularFileNoFollow(chPath)
	if err != nil {
		return false
	}
	defer func() { _ = f.Close() }()
	if info.Size() == 0 {
		return false
	}

	br := bufio.NewReaderSize(io.LimitReader(f, maxAuthorNoteProbeBytes), 8*1024)
	var sb strings.Builder
	collected := 0
	for collected < outline.AuthorNoteHeadLines {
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
	return outline.IsAuthorNoteHead(sb.String(), bodyRunes)
}
