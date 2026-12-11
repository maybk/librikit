package library

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"uuid"

	"librikit/internal/apperr"
	"librikit/internal/storage"
	"librikit/libricore"
	"librikit/libricore/outline"
)

// SplitChapter 在章内 0-based 行号 splitLine 处将指定章节拆分为相邻两章。
// 当新标题留空或与起始行原文相同时，起始行直接作为新章标题行；否则保留起始行在正文首行以防丢字。
func (m *Manager) SplitChapter(
	bookID, chapterID string,
	splitLine int,
	newTitle string,
	level libricore.Level,
) (BookState, string, error) {
	if !level.Valid() {
		level = libricore.LevelChapter
	}
	unlock, err := m.lockBook(bookID)
	if err != nil {
		return BookState{}, "", err
	}
	defer unlock()

	dir, err := m.bookDir(bookID)
	if err != nil {
		return BookState{}, "", err
	}
	state, err := m.loadStateLocked(bookID)
	if err != nil {
		return BookState{}, "", err
	}
	idx := findChapterIndex(state.Outline.Chapters, chapterID)
	if idx < 0 {
		return BookState{}, "", apperr.New(apperr.CodeNotFound, "chapter not found").WithParam("chapterId", chapterID)
	}
	orig := state.Outline.Chapters[idx]
	origPath, err := chapterFilePath(dir, orig.ID)
	if err != nil {
		return BookState{}, "", err
	}
	raw, err := storage.ReadRegularFileBounded(origPath, MaxSaveChapterBytes*4)
	if err != nil {
		return BookState{}, "", apperr.Wrap(apperr.CodeInternal, "read chapter for split", err)
	}
	lines := splitLinesNormalized(string(raw))
	minSplitLine := 0
	if !orig.HasTitleLine {
		minSplitLine = 1
	}
	if splitLine < minSplitLine || splitLine >= len(lines) {
		return BookState{}, "", apperr.New(apperr.CodeInvalidConfig, "split line out of chapter range")
	}

	leftLines := lines[:splitLine]
	anchorLine := lines[splitLine]
	trimmedNew := strings.TrimSpace(newTitle)
	trimmedAnchor := strings.TrimSpace(anchorLine)

	var rightTitle string
	var rightRawTitle string
	var rightLines []string
	if trimmedNew == "" {
		rightTitle = trimmedAnchor
		rightRawTitle = anchorLine
		rightLines = lines[splitLine+1:]
	} else if trimmedNew == trimmedAnchor || trimmedNew == outline.CleanDisplayTitle(anchorLine) {
		rightTitle = trimmedNew
		rightRawTitle = anchorLine
		rightLines = lines[splitLine+1:]
	} else {
		rightTitle = trimmedNew
		rightRawTitle = trimmedNew
		rightLines = lines[splitLine:]
	}
	if rightTitle == "" {
		rightTitle = "Untitled"
	}

	leftBody := strings.Join(leftLines, "\n")
	rightBody := strings.Join(rightLines, "\n")
	leftBytes := []byte(leftBody)
	rightBytes := []byte(rightBody)

	newID := uuid.NewV7().String()
	newPath, err := chapterFilePath(dir, newID)
	if err != nil {
		return BookState{}, "", err
	}
	if err := storage.WritePrivateFile(newPath, rightBytes); err != nil {
		return BookState{}, "", apperr.Wrap(apperr.CodeInternal, "write split chapter", err)
	}
	if err := storage.WritePrivateFile(origPath, leftBytes); err != nil {
		_ = os.Remove(newPath)
		return BookState{}, "", apperr.Wrap(apperr.CodeInternal, "update original chapter after split", err)
	}

	now := m.nowRFC3339()
	leftSHA := storage.SHA256Hex(leftBytes)
	rightSHA := storage.SHA256Hex(rightBytes)
	if orig.Kind == libricore.NodeFullText {
		orig.Kind = libricore.NodeFrontMatter
		orig.Title = ""
		orig.RawTitle = ""
		orig.OriginalDisplay = ""
		orig.HasTitleLine = false
		orig.Ordinal = nil
		orig.OrdinalEnd = nil
	}
	orig.Runes = countChapterRunes(orig.Title, orig.HasTitleLine, leftBody)
	orig.Lines = len(leftLines)
	orig.Bytes = int64(len(leftBytes))
	orig.ContentSHA256 = leftSHA
	orig.OriginalSHA256 = leftSHA
	orig.OriginalDisplay = orig.Title
	orig.Edited = false
	orig.UpdatedAt = now

	rightEntry := ChapterEntry{
		ID:              newID,
		Kind:            libricore.NodeHeading,
		Title:           rightTitle,
		RawTitle:        rightRawTitle,
		OriginalDisplay: rightTitle,
		Level:           level,
		HasTitleLine:    true,
		Runes:           countChapterRunes(rightTitle, true, rightBody),
		Lines:           len(rightLines),
		Bytes:           int64(len(rightBytes)),
		ContentSHA256:   rightSHA,
		OriginalSHA256:  rightSHA,
		RuleID:          RuleIDManualSplit,
		Confidence:      1,
		Edited:          false,
		Cleaned:         orig.Cleaned,
		UpdatedAt:       now,
	}
	refreshChapterOrdinal(&rightEntry)

	nextChapters := make([]ChapterEntry, 0, len(state.Outline.Chapters)+1)
	nextChapters = append(nextChapters, state.Outline.Chapters[:idx]...)
	nextChapters = append(nextChapters, orig, rightEntry)
	nextChapters = append(nextChapters, state.Outline.Chapters[idx+1:]...)
	state.Outline.Chapters = nextChapters
	if err := refreshBookDiagnostics(context.Background(), dir, &state.Book, state.Outline, diagRefreshOptions{
		touchedIDs:     idSet(orig.ID, newID),
		bodyCheckedIDs: idSet(orig.ID, newID),
	}); err != nil {
		return BookState{}, "", err
	}
	state.Book.Stats = recomputeBookStats(state.Outline, state.Book.Stats.CleanAppliedCount, true)
	state.Book.Revision++
	state.Book.UpdatedAt = now

	if err := writeJSONPrivate(filepath.Join(dir, outlineFileName), state.Outline); err != nil {
		_ = storage.WritePrivateFile(origPath, raw)
		_ = os.Remove(newPath)
		return BookState{}, "", apperr.Wrap(apperr.CodeInternal, "save outline after split", err)
	}
	if err := writeJSONPrivate(filepath.Join(dir, manifestFileName), state.Book); err != nil {
		return BookState{}, "", apperr.Wrap(apperr.CodeInternal, "save manifest after split", err)
	}
	removeBaselineFile(dir, orig.ID)
	return state, newID, nil
}

// MergeChapters 将两个及以上相邻章节合并为一个章节，保留首章 ID 与合并后完整正文（含次章原标题行防丢字）。
func (m *Manager) MergeChapters(bookID string, chapterIDs []string, title string) (BookState, string, error) {
	unlock, err := m.lockBook(bookID)
	if err != nil {
		return BookState{}, "", err
	}
	defer unlock()
	return m.mergeChaptersLocked(bookID, chapterIDs, title, 0)
}

// AttachChapter 将指定章节并入上一章或下一章，消除多余分章边界且完整保留该章全部内容。
func (m *Manager) AttachChapter(bookID, chapterID, direction string) (BookState, string, error) {
	unlock, err := m.lockBook(bookID)
	if err != nil {
		return BookState{}, "", err
	}
	defer unlock()

	state, err := m.loadStateLocked(bookID)
	if err != nil {
		return BookState{}, "", err
	}
	idx := findChapterIndex(state.Outline.Chapters, chapterID)
	if idx < 0 {
		return BookState{}, "", apperr.New(apperr.CodeNotFound, "chapter not found").WithParam("chapterId", chapterID)
	}

	switch direction {
	case "previous":
		if idx == 0 {
			return BookState{}, "", apperr.New(apperr.CodePlanDanglingAttach, "first chapter cannot attach to previous")
		}
		target := state.Outline.Chapters[idx-1]
		return m.mergeChaptersLocked(bookID, []string{target.ID, chapterID}, target.Title, 0)
	case "next":
		if idx+1 >= len(state.Outline.Chapters) {
			return BookState{}, "", apperr.New(apperr.CodePlanDanglingAttach, "last chapter cannot attach to next")
		}
		target := state.Outline.Chapters[idx+1]
		return m.mergeChaptersLocked(bookID, []string{chapterID, target.ID}, target.Title, 1)
	default:
		return BookState{}, "", apperr.New(apperr.CodeInvalidConfig, "invalid attach direction")
	}
}

func (m *Manager) mergeChaptersLocked(bookID string, chapterIDs []string, title string, hostOffset int) (BookState, string, error) {
	if len(chapterIDs) < 2 {
		return BookState{}, "", apperr.New(apperr.CodeInvalidConfig, "merge requires at least two adjacent chapters")
	}
	dir, err := m.bookDir(bookID)
	if err != nil {
		return BookState{}, "", err
	}
	state, err := m.loadStateLocked(bookID)
	if err != nil {
		return BookState{}, "", err
	}

	indices := make([]int, 0, len(chapterIDs))
	seen := make(map[string]struct{}, len(chapterIDs))
	for _, id := range chapterIDs {
		if _, dup := seen[id]; dup {
			return BookState{}, "", apperr.New(apperr.CodeInvalidConfig, "duplicate chapter id in merge")
		}
		seen[id] = struct{}{}
		idx := findChapterIndex(state.Outline.Chapters, id)
		if idx < 0 {
			return BookState{}, "", apperr.New(apperr.CodeNotFound, "chapter not found").WithParam("chapterId", id)
		}
		indices = append(indices, idx)
	}
	slices.Sort(indices)
	for i := 1; i < len(indices); i++ {
		if indices[i] != indices[i-1]+1 {
			return BookState{}, "", apperr.New(apperr.CodeInvalidConfig, "only adjacent chapters can be merged")
		}
	}
	if hostOffset < 0 || hostOffset >= len(indices) {
		hostOffset = 0
	}

	firstIdx := indices[0]
	lastIdx := indices[len(indices)-1]
	host := state.Outline.Chapters[indices[hostOffset]]

	var hostOrigRaw []byte
	var mergedParts []string
	allCleaned := true
	for offset, pos := range indices {
		ch := state.Outline.Chapters[pos]
		if !ch.Cleaned {
			allCleaned = false
		}
		chPath, pathErr := chapterFilePath(dir, ch.ID)
		if pathErr != nil {
			return BookState{}, "", pathErr
		}
		raw, readErr := storage.ReadRegularFileBounded(chPath, MaxSaveChapterBytes*4)
		if readErr != nil {
			return BookState{}, "", apperr.Wrap(apperr.CodeInternal, "read chapter for merge", readErr)
		}
		if offset == hostOffset {
			hostOrigRaw = raw
		}
		body := normalizeLF(string(raw))
		if offset != hostOffset && ch.HasTitleLine {
			heading := strings.TrimSpace(ch.RawTitle)
			if heading == "" || (ch.OriginalDisplay != "" && ch.Title != ch.OriginalDisplay) {
				heading = strings.TrimSpace(ch.Title)
			}
			if heading != "" {
				if body != "" {
					body = heading + "\n" + body
				} else {
					body = heading
				}
			}
		}
		if body != "" {
			mergedParts = append(mergedParts, body)
		}
	}

	mergedBody := strings.Join(mergedParts, "\n")
	mergedBytes := []byte(mergedBody)
	hostPath, err := chapterFilePath(dir, host.ID)
	if err != nil {
		return BookState{}, "", err
	}
	if err := storage.WritePrivateFile(hostPath, mergedBytes); err != nil {
		return BookState{}, "", apperr.Wrap(apperr.CodeInternal, "write merged chapter body", err)
	}

	nextTitle := strings.TrimSpace(title)
	if nextTitle == "" {
		nextTitle = host.Title
	}
	titleRenamed := nextTitle != host.Title
	now := m.nowRFC3339()
	mergedSHA := storage.SHA256Hex(mergedBytes)
	host.Title = nextTitle
	host.OriginalDisplay = nextTitle
	if titleRenamed {
		refreshChapterOrdinal(&host)
	}
	host.Runes = countChapterRunes(host.Title, host.HasTitleLine, mergedBody)
	host.Lines = countTextLines(mergedBody)
	host.Bytes = int64(len(mergedBytes))
	host.ContentSHA256 = mergedSHA
	host.OriginalSHA256 = mergedSHA
	host.Edited = false
	host.Cleaned = allCleaned
	host.UpdatedAt = now

	nextChapters := make([]ChapterEntry, 0, len(state.Outline.Chapters)-len(indices)+1)
	nextChapters = append(nextChapters, state.Outline.Chapters[:firstIdx]...)
	nextChapters = append(nextChapters, host)
	nextChapters = append(nextChapters, state.Outline.Chapters[lastIdx+1:]...)

	state.Outline.Chapters = nextChapters
	if err := refreshBookDiagnostics(context.Background(), dir, &state.Book, state.Outline, diagRefreshOptions{
		touchedIDs:     idSet(host.ID),
		bodyCheckedIDs: idSet(host.ID),
	}); err != nil {
		return BookState{}, "", err
	}
	state.Book.Stats = recomputeBookStats(state.Outline, state.Book.Stats.CleanAppliedCount, true)
	state.Book.Revision++
	state.Book.UpdatedAt = now

	if err := writeJSONPrivate(filepath.Join(dir, outlineFileName), state.Outline); err != nil {
		_ = storage.WritePrivateFile(hostPath, hostOrigRaw)
		return BookState{}, "", apperr.Wrap(apperr.CodeInternal, "save outline after merge", err)
	}
	if err := writeJSONPrivate(filepath.Join(dir, manifestFileName), state.Book); err != nil {
		return BookState{}, "", apperr.Wrap(apperr.CodeInternal, "save manifest after merge", err)
	}
	for _, id := range chapterIDs {
		removeBaselineFile(dir, id)
		if id == host.ID {
			continue
		}
		if rmPath, pathErr := chapterFilePath(dir, id); pathErr == nil {
			_ = os.Remove(rmPath)
		}
	}
	return state, host.ID, nil
}
