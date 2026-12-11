package library

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"unicode/utf8"

	"librikit/internal/apperr"
	"librikit/internal/storage"
	"librikit/libricore/diff"
)

// isChapterModified 根据当前正文与标题是否偏离基线，确定章节是否处于已修改状态。
func isChapterModified(ch ChapterEntry) bool {
	bodyModified := ch.OriginalSHA256 != "" && ch.ContentSHA256 != ch.OriginalSHA256
	titleModified := ch.HasTitleLine && ch.OriginalDisplay != "" && ch.Title != ch.OriginalDisplay
	return bodyModified || titleModified
}

// ensureBaselineLocked 在首次修改章节正文前，按写时复制策略原子保存原始基线文件。
func ensureBaselineLocked(dir string, ch *ChapterEntry) error {
	if ch.OriginalSHA256 == "" {
		ch.OriginalSHA256 = ch.ContentSHA256
	}
	if ch.ContentSHA256 != ch.OriginalSHA256 {
		return nil
	}
	basePath, err := baselineFilePath(dir, ch.ID)
	if err != nil {
		return err
	}
	if info, statErr := os.Lstat(basePath); statErr == nil {
		if !info.Mode().IsRegular() {
			return apperr.New(apperr.CodeInternal, "chapter baseline is not a regular file")
		}
		return nil
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return apperr.Wrap(apperr.CodeInternal, "stat chapter baseline", statErr)
	}
	chPath, err := chapterFilePath(dir, ch.ID)
	if err != nil {
		return err
	}
	return copyRegularFileBoundedPrivate(chPath, basePath, maxCleanChapterSize, ch.ID)
}

func copyRegularFileBoundedPrivate(srcPath, dstPath string, maxBytes int64, chapterID string) error {
	src, info, err := storage.OpenRegularFileNoFollow(srcPath)
	if err != nil {
		return apperr.Wrap(apperr.CodeInternal, "open chapter for baseline", err)
	}
	defer func() { _ = src.Close() }()
	if info.Size() > maxBytes {
		return apperr.New(apperr.CodeChapterTooLargeToEdit, "chapter exceeds baseline size limit").
			WithParam("chapterId", chapterID)
	}
	err = storage.WritePrivateFileFrom(dstPath, func(w io.Writer) error {
		n, copyErr := io.Copy(w, io.LimitReader(src, maxBytes+1))
		if copyErr != nil {
			return copyErr
		}
		if n > maxBytes {
			return storage.ErrFileTooLarge
		}
		return nil
	})
	if err != nil {
		if errors.Is(err, storage.ErrFileTooLarge) {
			return apperr.New(apperr.CodeChapterTooLargeToEdit, "chapter exceeds baseline size limit").
				WithParam("chapterId", chapterID)
		}
		return apperr.Wrap(apperr.CodeInternal, "write chapter baseline", err)
	}
	return nil
}

func cleanupBaselineIfUnmodified(dir string, ch ChapterEntry) {
	if ch.OriginalSHA256 != "" && ch.ContentSHA256 == ch.OriginalSHA256 {
		removeBaselineFile(dir, ch.ID)
	}
}

func removeBaselineFile(dir, chapterID string) {
	if p, err := baselineFilePath(dir, chapterID); err == nil {
		_ = os.Remove(p)
	}
}

// DiffChapter 计算指定章节相对写时复制基线的标题与正文差异。
func (m *Manager) DiffChapter(bookID, chapterID string) (ChapterDiff, error) {
	unlock, err := m.rlockBook(bookID)
	if err != nil {
		return ChapterDiff{}, err
	}
	defer unlock()

	dir, err := m.bookDir(bookID)
	if err != nil {
		return ChapterDiff{}, err
	}
	state, err := m.loadStateLocked(bookID)
	if err != nil {
		return ChapterDiff{}, err
	}
	idx := findChapterIndex(state.Outline.Chapters, chapterID)
	if idx < 0 {
		return ChapterDiff{}, apperr.New(apperr.CodeNotFound, "chapter not found").WithParam("chapterId", chapterID)
	}
	return computeChapterDiffLocked(dir, state, state.Outline.Chapters[idx])
}

// RevertChapterHunk 在修订号校验保护下，将指定差异块原子还原为基线内容并返回增量章节状态与剩余差异。
func (m *Manager) RevertChapterHunk(
	bookID, chapterID string,
	hunkIndex int,
	expectedRevision uint64,
) (ChapterMutationResult, ChapterDiff, error) {
	unlock, err := m.lockBook(bookID)
	if err != nil {
		return ChapterMutationResult{}, ChapterDiff{}, err
	}
	defer unlock()

	dir, err := m.bookDir(bookID)
	if err != nil {
		return ChapterMutationResult{}, ChapterDiff{}, err
	}
	state, err := m.loadStateLocked(bookID)
	if err != nil {
		return ChapterMutationResult{}, ChapterDiff{}, err
	}
	if expectedRevision != 0 && state.Book.Revision != expectedRevision {
		return ChapterMutationResult{}, ChapterDiff{}, apperr.New(apperr.CodeBookRevisionConflict, "book revision mismatch")
	}
	idx := findChapterIndex(state.Outline.Chapters, chapterID)
	if idx < 0 {
		return ChapterMutationResult{}, ChapterDiff{}, apperr.New(apperr.CodeNotFound, "chapter not found").WithParam("chapterId", chapterID)
	}
	ch := &state.Outline.Chapters[idx]

	baseText, curText, err := readBaselineAndCurrent(dir, chapterID)
	if err != nil {
		return ChapterMutationResult{}, ChapterDiff{}, err
	}
	nextBody, err := diff.RevertHunk(baseText, curText, hunkIndex, diff.Options{})
	if err != nil {
		if errors.Is(err, diff.ErrInvalidHunkIndex) {
			return ChapterMutationResult{}, ChapterDiff{}, apperr.New(apperr.CodeInvalidConfig, "invalid diff hunk index")
		}
		return ChapterMutationResult{}, ChapterDiff{}, apperr.Wrap(apperr.CodeInternal, "revert diff hunk", err)
	}

	if err := commitChapterBodyLocked(dir, &state, ch, nextBody, m.nowRFC3339()); err != nil {
		return ChapterMutationResult{}, ChapterDiff{}, err
	}
	updatedDiff, err := computeChapterDiffLocked(dir, state, *ch)
	if err != nil {
		return ChapterMutationResult{}, ChapterDiff{}, err
	}
	return ChapterMutationResult{Book: state.Book, Chapter: *ch}, updatedDiff, nil
}

// RevertChapter 将单章标题与正文完整还原回基线，并清除基线文件与编辑蓝点。
func (m *Manager) RevertChapter(bookID, chapterID string) (ChapterMutationResult, error) {
	unlock, err := m.lockBook(bookID)
	if err != nil {
		return ChapterMutationResult{}, err
	}
	defer unlock()

	dir, err := m.bookDir(bookID)
	if err != nil {
		return ChapterMutationResult{}, err
	}
	state, err := m.loadStateLocked(bookID)
	if err != nil {
		return ChapterMutationResult{}, err
	}
	idx := findChapterIndex(state.Outline.Chapters, chapterID)
	if idx < 0 {
		return ChapterMutationResult{}, apperr.New(apperr.CodeNotFound, "chapter not found").WithParam("chapterId", chapterID)
	}
	ch := &state.Outline.Chapters[idx]

	bodyChanged := ch.OriginalSHA256 != "" && ch.ContentSHA256 != ch.OriginalSHA256
	titleChanged := ch.HasTitleLine && ch.OriginalDisplay != "" && ch.Title != ch.OriginalDisplay
	if !bodyChanged && !titleChanged {
		return ChapterMutationResult{Book: state.Book, Chapter: *ch}, nil
	}

	now := m.nowRFC3339()
	prevTitle := ch.Title
	if titleChanged {
		ch.Title = ch.OriginalDisplay
		refreshChapterOrdinal(ch)
	}
	if bodyChanged {
		baseText, err := readBaselineFile(dir, chapterID, maxCleanChapterSize)
		if err != nil {
			return ChapterMutationResult{}, err
		}
		if err := commitChapterBodyLocked(dir, &state, ch, baseText, now); err != nil {
			return ChapterMutationResult{}, err
		}
		return ChapterMutationResult{Book: state.Book, Chapter: *ch}, nil
	}

	// 仅标题变动时无需重写正文文件，直接更新标题字数差与元数据即可。
	ch.Runes = max(0, ch.Runes-utf8.RuneCountInString(prevTitle)+utf8.RuneCountInString(ch.Title))
	ch.Edited = isChapterModified(*ch)
	ch.UpdatedAt = now
	if err := persistBookMetadataLocked(dir, &state, ch.ID, now); err != nil {
		return ChapterMutationResult{}, err
	}
	return ChapterMutationResult{Book: state.Book, Chapter: *ch}, nil
}

func computeChapterDiffLocked(dir string, state BookState, ch ChapterEntry) (ChapterDiff, error) {
	titleChanged := ch.HasTitleLine && ch.OriginalDisplay != "" && ch.Title != ch.OriginalDisplay
	bodyChanged := ch.OriginalSHA256 != "" && ch.ContentSHA256 != ch.OriginalSHA256

	out := ChapterDiff{
		BookID:        state.Book.ID,
		BookRevision:  state.Book.Revision,
		ChapterID:     ch.ID,
		CanRevert:     titleChanged,
		TitleChanged:  titleChanged,
		OriginalTitle: ch.OriginalDisplay,
		CurrentTitle:  ch.Title,
		BodyChanged:   bodyChanged,
		Hunks:         []diff.Hunk{},
	}
	if !bodyChanged {
		return out, nil
	}

	baseText, curText, err := readBaselineAndCurrent(dir, ch.ID)
	if err != nil {
		switch apperr.CodeOf(err) {
		case apperr.CodeNotFound:
			return out, nil
		case apperr.CodeChapterTooLargeToEdit:
			if hasRevertableBaseline(dir, ch.ID, maxCleanChapterSize) {
				out.CanRevert = true
				out.Truncated = true
			}
			return out, nil
		default:
			return ChapterDiff{}, err
		}
	}
	res := diff.Compare(baseText, curText, diff.Options{})
	out.CanRevert = true
	out.BodyChanged = res.Changed
	out.AddedLines = res.AddedLines
	out.DeletedLines = res.DeletedLines
	out.Truncated = res.Truncated
	out.Hunks = res.Hunks
	return out, nil
}

func hasRevertableBaseline(dir, chapterID string, maxBytes int64) bool {
	basePath, err := baselineFilePath(dir, chapterID)
	if err != nil {
		return false
	}
	info, err := os.Lstat(basePath)
	return err == nil && info.Mode().IsRegular() && info.Size() <= maxBytes
}

func readBaselineFile(dir, chapterID string, maxBytes int64) (string, error) {
	basePath, err := baselineFilePath(dir, chapterID)
	if err != nil {
		return "", err
	}
	baseRaw, err := storage.ReadRegularFileBounded(basePath, maxBytes)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", apperr.New(apperr.CodeNotFound, "chapter baseline not found").WithParam("chapterId", chapterID)
		}
		if errors.Is(err, storage.ErrFileTooLarge) {
			return "", apperr.New(apperr.CodeChapterTooLargeToEdit, "chapter baseline exceeds size limit").
				WithParam("chapterId", chapterID)
		}
		return "", apperr.Wrap(apperr.CodeInternal, "read chapter baseline", err)
	}
	return normalizeLF(string(baseRaw)), nil
}

func readBaselineAndCurrent(dir, chapterID string) (string, string, error) {
	baseText, err := readBaselineFile(dir, chapterID, MaxSaveChapterBytes)
	if err != nil {
		return "", "", err
	}
	chPath, err := chapterFilePath(dir, chapterID)
	if err != nil {
		return "", "", err
	}
	curRaw, err := storage.ReadRegularFileBounded(chPath, MaxSaveChapterBytes)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", "", apperr.New(apperr.CodeNotFound, "chapter body not found").WithParam("chapterId", chapterID)
		}
		if errors.Is(err, storage.ErrFileTooLarge) {
			return "", "", apperr.New(apperr.CodeChapterTooLargeToEdit, "chapter body exceeds diff limit").
				WithParam("chapterId", chapterID)
		}
		return "", "", apperr.Wrap(apperr.CodeInternal, "read chapter body", err)
	}
	return baseText, normalizeLF(string(curRaw)), nil
}

func commitChapterBodyLocked(dir string, state *BookState, ch *ChapterEntry, body string, now string) error {
	normBody := normalizeLF(body)
	bodyBytes := []byte(normBody)
	chPath, err := chapterFilePath(dir, ch.ID)
	if err != nil {
		return err
	}
	if err := storage.WritePrivateFile(chPath, bodyBytes); err != nil {
		return apperr.Wrap(apperr.CodeInternal, "save reverted chapter body", err)
	}
	ch.Lines = countTextLines(normBody)
	ch.Bytes = int64(len(bodyBytes))
	ch.ContentSHA256 = storage.SHA256Hex(bodyBytes)
	ch.Runes = countChapterRunes(ch.Title, ch.HasTitleLine, normBody)
	ch.Edited = isChapterModified(*ch)
	ch.UpdatedAt = now
	cleanupBaselineIfUnmodified(dir, *ch)
	return persistBookMetadataLocked(dir, state, ch.ID, now)
}

func persistBookMetadataLocked(dir string, state *BookState, chapterID string, now string) error {
	if err := refreshBookDiagnostics(context.Background(), dir, &state.Book, state.Outline, diagRefreshOptions{
		bodyCheckedIDs: idSet(chapterID),
	}); err != nil {
		return err
	}
	state.Book.Stats = recomputeBookStats(state.Outline, state.Book.Stats.CleanAppliedCount, state.Book.Stats.StructureModified)
	state.Book.Revision++
	state.Book.UpdatedAt = now

	if err := writeJSONPrivate(filepath.Join(dir, outlineFileName), state.Outline); err != nil {
		return apperr.Wrap(apperr.CodeInternal, "save book outline", err)
	}
	if err := writeJSONPrivate(filepath.Join(dir, manifestFileName), state.Book); err != nil {
		return apperr.Wrap(apperr.CodeInternal, "save book manifest", err)
	}
	return nil
}
