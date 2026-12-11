package library

import (
	"bufio"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"librikit/internal/apperr"
	"librikit/internal/storage"
)

// ReplaceBook 在受管书籍当前活跃章节（含标题与正文，不含回收站）执行全书、单章或单处原子替换，
// 并为全部改动章节保留写时复制基线以便随时在「对比改动」中逐块或整章还原。
func (m *Manager) ReplaceBook(
	ctx context.Context,
	bookID string,
	req BookReplaceRequest,
) (BookReplaceResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return BookReplaceResult{}, apperr.Wrap(apperr.CodeCanceled, "replace canceled", err)
	}
	if req.Query == "" {
		return BookReplaceResult{}, apperr.New(apperr.CodeInvalidConfig, "replace query cannot be empty")
	}
	if len(req.Query) > MaxSearchQueryBytes {
		return BookReplaceResult{}, apperr.New(apperr.CodeRuleTooLong, "search query too long")
	}
	if len(req.Replacement) > MaxReplaceTextBytes {
		return BookReplaceResult{}, apperr.New(apperr.CodeRuleTooLong, "replacement text too long")
	}
	switch req.Scope {
	case ReplaceScopeAll, ReplaceScopeChapter, ReplaceScopeMatch:
	default:
		return BookReplaceResult{}, apperr.New(apperr.CodeInvalidConfig, "invalid replace scope")
	}
	if req.Scope != ReplaceScopeAll && req.ChapterID == "" {
		return BookReplaceResult{}, apperr.New(apperr.CodeInvalidConfig, "chapterId is required for scoped replace")
	}

	matcher, err := compileLineMatcher(req.Query, req.MatchCase, req.Regex)
	if err != nil {
		return BookReplaceResult{}, err
	}
	bodyReplacement := normalizeLF(req.Replacement)
	titleReplacement := flattenTitleReplacement(bodyReplacement)

	unlock, err := m.lockBook(bookID)
	if err != nil {
		return BookReplaceResult{}, err
	}
	defer unlock()

	dir, err := m.bookDir(bookID)
	if err != nil {
		return BookReplaceResult{}, err
	}
	state, err := m.loadStateLocked(bookID)
	if err != nil {
		return BookReplaceResult{}, err
	}

	if req.Scope == ReplaceScopeAll {
		return m.replaceBookAllLocked(ctx, bookID, dir, state, matcher, bodyReplacement, titleReplacement)
	}
	return m.replaceSingleChapterLocked(ctx, dir, state, req, matcher, bodyReplacement, titleReplacement)
}

func (m *Manager) replaceBookAllLocked(
	ctx context.Context,
	bookID, dir string,
	state BookState,
	matcher *lineMatcher,
	bodyReplacement, titleReplacement string,
) (BookReplaceResult, error) {
	now := m.nowRFC3339()
	nextChapters := make([]ChapterEntry, len(state.Outline.Chapters))
	bodyChangedIDs := make(map[string]struct{})
	changedIDs := make([]string, 0, 8)

	var stage *bookStage
	defer func() { stage.cleanup() }()

	baselinesDirReady := false
	bw := bufio.NewWriterSize(nil, stagedWriteBufferBytes)

	ensureStage := func(priorCount int) error {
		if stage != nil {
			return nil
		}
		s, err := m.newBookStage("." + bookID + ".staged-replace-")
		if err != nil {
			return err
		}
		stage = s
		if err := linkCleanStaticAssets(ctx, dir, stage, state.Book.Source.Format, state.Outline.Trash); err != nil {
			return err
		}
		ready, err := linkExistingBaselines(ctx, dir, stage)
		if err != nil {
			return err
		}
		baselinesDirReady = ready
		for k := range priorCount {
			prev := state.Outline.Chapters[k]
			srcPath, sErr := chapterFilePath(dir, prev.ID)
			if sErr != nil {
				return sErr
			}
			dstPath, dErr := chapterFilePath(stage.dir, prev.ID)
			if dErr != nil {
				return dErr
			}
			if err := storage.LinkOrCopyStagedContext(ctx, srcPath, dstPath, 0o600); err != nil {
				return mapCopyError(err)
			}
		}
		return nil
	}

	ensureStagedBaseline := func(chPath string, ch *ChapterEntry) error {
		if ch.OriginalSHA256 == "" {
			ch.OriginalSHA256 = ch.ContentSHA256
		}
		if ch.ContentSHA256 != ch.OriginalSHA256 {
			return nil
		}
		if !baselinesDirReady {
			if err := os.MkdirAll(stage.path(baselinesDirName), 0o700); err != nil {
				return apperr.Wrap(apperr.CodeInternal, "prepare replace staging baselines dir", err)
			}
			baselinesDirReady = true
		}
		dstBase, err := baselineFilePath(stage.dir, ch.ID)
		if err != nil {
			return err
		}
		if _, statErr := os.Lstat(dstBase); statErr == nil {
			return nil
		}
		if err := storage.LinkOrCopyStagedContext(ctx, chPath, dstBase, 0o600); err != nil {
			return mapCopyError(err)
		}
		return nil
	}

	totalMatches := 0
	totalChapters := 0
	totalTitles := 0
	skippedEmptyTitles := 0

	for i, ch := range state.Outline.Chapters {
		if ctx.Err() != nil {
			return BookReplaceResult{}, apperr.Wrap(apperr.CodeCanceled, "replace canceled", ctx.Err())
		}
		chPath, err := chapterFilePath(dir, ch.ID)
		if err != nil {
			return BookReplaceResult{}, err
		}
		raw, err := storage.ReadRegularFileBounded(chPath, maxCleanChapterSize)
		if err != nil {
			return BookReplaceResult{}, apperr.Wrap(apperr.CodeInternal, "read chapter for replace", err)
		}
		lines := splitLinesNormalized(string(raw))

		next := ch
		titleReplaced, skippedEmpty := applyChapterTitleReplace(&next, matcher, titleReplacement, -1)
		if skippedEmpty {
			skippedEmptyTitles++
		}
		titleChanged := titleReplaced > 0

		bodyMatches := 0
		for li, line := range lines {
			if nextLine, cnt := matcher.replaceAll(line, bodyReplacement); cnt > 0 {
				lines[li] = nextLine
				bodyMatches += cnt
			}
		}
		bodyChanged := bodyMatches > 0

		if titleChanged || bodyChanged {
			if err := ensureStage(i); err != nil {
				return BookReplaceResult{}, err
			}
			dstPath, pathErr := chapterFilePath(stage.dir, ch.ID)
			if pathErr != nil {
				return BookReplaceResult{}, pathErr
			}
			if bodyChanged {
				if err := ensureStagedBaseline(chPath, &next); err != nil {
					return BookReplaceResult{}, err
				}
				shaHex, nBytes, bodyRunes, writeErr := writeStagedLines(dstPath, lines, bw)
				if writeErr != nil {
					return BookReplaceResult{}, apperr.Wrap(apperr.CodeInternal, "write replaced chapter", writeErr)
				}
				next.Lines = countLinesInSlice(lines)
				next.Bytes = nBytes
				next.ContentSHA256 = shaHex
				next.Runes = bodyRunes
				if next.HasTitleLine {
					next.Runes += utf8.RuneCountInString(next.Title)
				}
				cleanupBaselineIfUnmodified(stage.dir, next)
				bodyChangedIDs[ch.ID] = struct{}{}
			} else {
				if err := storage.LinkOrCopyStagedContext(ctx, chPath, dstPath, 0o600); err != nil {
					return BookReplaceResult{}, mapCopyError(err)
				}
				next.Runes = countChapterRunes(next.Title, next.HasTitleLine, string(raw))
			}
			next.Edited = isChapterModified(next)
			next.UpdatedAt = now
			totalMatches += titleReplaced + bodyMatches
			totalChapters++
			if titleChanged {
				totalTitles += titleReplaced
			}
			changedIDs = append(changedIDs, ch.ID)
		} else if stage != nil {
			dstPath, pathErr := chapterFilePath(stage.dir, ch.ID)
			if pathErr != nil {
				return BookReplaceResult{}, pathErr
			}
			if err := storage.LinkOrCopyStagedContext(ctx, chPath, dstPath, 0o600); err != nil {
				return BookReplaceResult{}, mapCopyError(err)
			}
		}
		nextChapters[i] = next
	}

	if stage == nil || totalMatches == 0 {
		return BookReplaceResult{
			State:              state,
			SkippedEmptyTitles: skippedEmptyTitles,
		}, nil
	}

	nextOutline := BookOutline{
		SchemaVersion: BookSchemaVersion,
		Chapters:      nextChapters,
		Trash:         state.Outline.Trash,
	}
	nextBook := state.Book
	nextBook.Revision++
	if err := refreshBookDiagnostics(ctx, stage.dir, &nextBook, nextOutline, diagRefreshOptions{
		touchedIDs:     idSet(changedIDs...),
		bodyCheckedIDs: bodyChangedIDs,
	}); err != nil {
		return BookReplaceResult{}, err
	}
	nextBook.Stats = recomputeBookStats(nextOutline, state.Book.Stats.CleanAppliedCount, state.Book.Stats.StructureModified)
	nextBook.UpdatedAt = now

	if err := stage.writeMetadata(nextBook, nextOutline); err != nil {
		return BookReplaceResult{}, err
	}
	if err := stage.replaceExisting(dir, m.journalsDir); err != nil {
		return BookReplaceResult{}, err
	}
	return BookReplaceResult{
		State:              BookState{Book: nextBook, Outline: nextOutline},
		ReplacedMatches:    totalMatches,
		ReplacedChapters:   totalChapters,
		ReplacedTitles:     totalTitles,
		SkippedEmptyTitles: skippedEmptyTitles,
		ChangedChapterIDs:  changedIDs,
	}, nil
}

func (m *Manager) replaceSingleChapterLocked(
	ctx context.Context,
	dir string,
	state BookState,
	req BookReplaceRequest,
	matcher *lineMatcher,
	bodyReplacement, titleReplacement string,
) (BookReplaceResult, error) {
	if req.Scope == ReplaceScopeMatch && req.ExpectedRevision != state.Book.Revision {
		return BookReplaceResult{}, apperr.New(apperr.CodeBookRevisionConflict, "book revision changed; refresh search results")
	}
	idx := findChapterIndex(state.Outline.Chapters, req.ChapterID)
	if idx < 0 {
		return BookReplaceResult{}, apperr.New(apperr.CodeNotFound, "chapter not found").WithParam("chapterId", req.ChapterID)
	}

	ch := &state.Outline.Chapters[idx]
	chPath, err := chapterFilePath(dir, ch.ID)
	if err != nil {
		return BookReplaceResult{}, err
	}
	raw, err := storage.ReadRegularFileBounded(chPath, maxCleanChapterSize)
	if err != nil {
		return BookReplaceResult{}, apperr.Wrap(apperr.CodeInternal, "read chapter for replace", err)
	}
	lines := splitLinesNormalized(string(raw))

	titleReplaced := 0
	bodyReplaced := 0
	skippedEmptyTitles := 0

	switch req.Scope {
	case ReplaceScopeChapter:
		cnt, skipped := applyChapterTitleReplace(ch, matcher, titleReplacement, -1)
		if skipped {
			skippedEmptyTitles++
		}
		titleReplaced = cnt
		for i, line := range lines {
			if nextLine, c := matcher.replaceAll(line, bodyReplacement); c > 0 {
				lines[i] = nextLine
				bodyReplaced += c
			}
		}

	case ReplaceScopeMatch:
		if req.InTitle {
			cnt, skipped := applyChapterTitleReplace(ch, matcher, titleReplacement, req.MatchCol)
			if skipped {
				skippedEmptyTitles++
			}
			titleReplaced = cnt
		} else if req.Line >= 0 && req.Line < len(lines) {
			if nextLine, ok := matcher.replaceNth(lines[req.Line], req.MatchCol, bodyReplacement); ok {
				lines[req.Line] = nextLine
				bodyReplaced = 1
			}
		}
	}

	totalMatches := titleReplaced + bodyReplaced
	if totalMatches == 0 {
		return BookReplaceResult{
			State:              state,
			SkippedEmptyTitles: skippedEmptyTitles,
		}, nil
	}

	if err := ctx.Err(); err != nil {
		return BookReplaceResult{}, apperr.Wrap(apperr.CodeCanceled, "replace canceled", err)
	}
	nextBody := strings.Join(lines, "\n")
	if bodyReplaced > 0 {
		if err := ensureBaselineLocked(dir, ch); err != nil {
			return BookReplaceResult{}, err
		}
		bodyBytes := []byte(nextBody)
		if err := storage.WritePrivateFile(chPath, bodyBytes); err != nil {
			return BookReplaceResult{}, apperr.Wrap(apperr.CodeInternal, "save replaced chapter", err)
		}
		ch.Lines = countTextLines(nextBody)
		ch.Bytes = int64(len(bodyBytes))
		ch.ContentSHA256 = storage.SHA256Hex(bodyBytes)
		cleanupBaselineIfUnmodified(dir, *ch)
	}
	ch.Edited = isChapterModified(*ch)
	ch.Runes = countChapterRunes(ch.Title, ch.HasTitleLine, nextBody)
	now := m.nowRFC3339()
	ch.UpdatedAt = now

	var bodyChecked map[string]struct{}
	if bodyReplaced > 0 {
		bodyChecked = idSet(ch.ID)
	}
	// 正文文件已原子落盘，收尾刷新诊断与元数据不可中途截断以免正文与元数据失步。
	if err := refreshBookDiagnostics(context.Background(), dir, &state.Book, state.Outline, diagRefreshOptions{
		touchedIDs:     idSet(ch.ID),
		bodyCheckedIDs: bodyChecked,
	}); err != nil {
		return BookReplaceResult{}, err
	}
	state.Book.Stats = recomputeBookStats(state.Outline, state.Book.Stats.CleanAppliedCount, state.Book.Stats.StructureModified)
	state.Book.Revision++
	state.Book.UpdatedAt = now

	if err := writeJSONPrivate(filepath.Join(dir, outlineFileName), state.Outline); err != nil {
		return BookReplaceResult{}, apperr.Wrap(apperr.CodeInternal, "save book outline", err)
	}
	if err := writeJSONPrivate(filepath.Join(dir, manifestFileName), state.Book); err != nil {
		return BookReplaceResult{}, apperr.Wrap(apperr.CodeInternal, "save book manifest", err)
	}
	return BookReplaceResult{
		State:              state,
		ReplacedMatches:    totalMatches,
		ReplacedChapters:   1,
		ReplacedTitles:     titleReplaced,
		SkippedEmptyTitles: skippedEmptyTitles,
		ChangedChapterIDs:  []string{ch.ID},
	}, nil
}

func linkExistingBaselines(ctx context.Context, dir string, stage *bookStage) (bool, error) {
	srcBaseDir := filepath.Join(dir, baselinesDirName)
	entries, err := os.ReadDir(srcBaseDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, apperr.Wrap(apperr.CodeInternal, "read chapter baselines dir", err)
	}
	dstBaseDir := stage.path(baselinesDirName)
	created := false
	for _, entry := range entries {
		if entry.IsDir() || entry.Type()&os.ModeSymlink != 0 {
			continue
		}
		if !created {
			if mkErr := os.MkdirAll(dstBaseDir, 0o700); mkErr != nil {
				return false, apperr.Wrap(apperr.CodeInternal, "prepare replace staging baselines dir", mkErr)
			}
			created = true
		}
		src := filepath.Join(srcBaseDir, entry.Name())
		dst := filepath.Join(dstBaseDir, entry.Name())
		if _, statErr := os.Lstat(dst); statErr == nil {
			continue
		}
		if err := storage.LinkOrCopyStagedContext(ctx, src, dst, 0o600); err != nil {
			return false, mapCopyError(err)
		}
	}
	return created, nil
}

// applyChapterTitleReplace 统一执行章节标题的全量（targetCol < 0）或单处（targetCol >= 0）替换，
// 内置空标题防误删保护，并在标题实际变化时补齐 OriginalDisplay 与同步章节序号。
func applyChapterTitleReplace(ch *ChapterEntry, matcher *lineMatcher, titleReplacement string, targetCol int) (replaced int, skippedEmpty bool) {
	if !ch.HasTitleLine || ch.Title == "" {
		return 0, false
	}
	var next string
	var cnt int
	if targetCol < 0 {
		next, cnt = matcher.replaceAll(ch.Title, titleReplacement)
	} else if updated, ok := matcher.replaceNth(ch.Title, targetCol, titleReplacement); ok {
		next, cnt = updated, 1
	}
	if cnt == 0 {
		return 0, false
	}
	trimmed := strings.TrimSpace(next)
	if trimmed == "" {
		return 0, true
	}
	if trimmed == ch.Title {
		return 0, false
	}
	if ch.OriginalDisplay == "" {
		ch.OriginalDisplay = ch.Title
	}
	ch.Title = trimmed
	refreshChapterOrdinal(ch)
	return cnt, false
}

func flattenTitleReplacement(bodyReplacement string) string {
	if !strings.Contains(bodyReplacement, "\n") {
		return bodyReplacement
	}
	return strings.ReplaceAll(bodyReplacement, "\n", " ")
}

func countLinesInSlice(lines []string) int {
	if len(lines) == 0 {
		return 0
	}
	total := len(lines)
	allEmpty := len(lines) == 1 && lines[0] == ""
	if allEmpty {
		return 0
	}
	for _, line := range lines {
		total += strings.Count(line, "\n")
	}
	return total
}
