package library

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"librikit/internal/apperr"
	"librikit/internal/storage"
)

// DeleteChapters 将一个或多个章节从目录移出并放入书内回收站，强制保护至少保留 1 章。
func (m *Manager) DeleteChapters(bookID string, chapterIDs []string) (BookState, error) {
	if len(chapterIDs) == 0 {
		return BookState{}, apperr.New(apperr.CodeInvalidConfig, "at least one chapter id is required")
	}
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

	targetSet := make(map[string]struct{}, len(chapterIDs))
	for _, id := range chapterIDs {
		if findChapterIndex(state.Outline.Chapters, id) < 0 {
			return BookState{}, apperr.New(apperr.CodeNotFound, "chapter not found").WithParam("chapterId", id)
		}
		targetSet[id] = struct{}{}
	}
	if len(targetSet) >= len(state.Outline.Chapters) {
		return BookState{}, apperr.New(apperr.CodeLastChapterProtected, "cannot delete the last remaining chapter")
	}

	if err := os.MkdirAll(filepath.Join(dir, trashDirName), 0o700); err != nil {
		return BookState{}, apperr.Wrap(apperr.CodeInternal, "prepare book trash dir", err)
	}

	type movedPair struct {
		src string
		dst string
	}
	moved := make([]movedPair, 0, len(targetSet))
	rollbackMoves := func() {
		for _, pair := range slices.Backward(moved) {
			_ = storage.RenameWithRetry(pair.dst, pair.src)
		}
	}

	now := m.nowRFC3339()
	remaining := make([]ChapterEntry, 0, len(state.Outline.Chapters)-len(targetSet))
	addedTrash := make([]TrashedChapter, 0, len(targetSet))

	for i, ch := range state.Outline.Chapters {
		if _, del := targetSet[ch.ID]; !del {
			remaining = append(remaining, ch)
			continue
		}
		srcPath, err := chapterFilePath(dir, ch.ID)
		if err != nil {
			rollbackMoves()
			return BookState{}, err
		}
		dstPath, err := trashFilePath(dir, ch.ID)
		if err != nil {
			rollbackMoves()
			return BookState{}, err
		}
		if err := storage.RenameWithRetry(srcPath, dstPath); err != nil && !errors.Is(err, os.ErrNotExist) {
			rollbackMoves()
			return BookState{}, apperr.Wrap(apperr.CodeInternal, "move chapter to trash", err)
		}
		moved = append(moved, movedPair{src: srcPath, dst: dstPath})
		addedTrash = append(addedTrash, TrashedChapter{
			ChapterEntry:  ch,
			DeletedAt:     now,
			OriginalIndex: i,
		})
	}

	state.Outline.Chapters = remaining
	state.Outline.Trash = append(addedTrash, state.Outline.Trash...)
	if err := refreshBookDiagnostics(context.Background(), dir, &state.Book, state.Outline, diagRefreshOptions{}); err != nil {
		return BookState{}, err
	}
	state.Book.Stats = recomputeBookStats(state.Outline, state.Book.Stats.CleanAppliedCount, state.Book.Stats.StructureModified)
	state.Book.Revision++
	state.Book.UpdatedAt = now

	if err := writeJSONPrivate(filepath.Join(dir, outlineFileName), state.Outline); err != nil {
		rollbackMoves()
		return BookState{}, apperr.Wrap(apperr.CodeInternal, "save outline after delete", err)
	}
	if err := writeJSONPrivate(filepath.Join(dir, manifestFileName), state.Book); err != nil {
		return BookState{}, apperr.Wrap(apperr.CodeInternal, "save manifest after delete", err)
	}
	return state, nil
}

// RestoreChapters 从书内回收站恢复指定章节（为空则恢复全部），尽量放回删除前原始位置。
func (m *Manager) RestoreChapters(bookID string, chapterIDs []string) (BookState, error) {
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
	if len(state.Outline.Trash) == 0 {
		return state, nil
	}

	restoreAll := len(chapterIDs) == 0
	wanted := make(map[string]struct{}, len(chapterIDs))
	for _, id := range chapterIDs {
		wanted[id] = struct{}{}
	}

	toRestore := make([]TrashedChapter, 0, len(state.Outline.Trash))
	keptTrash := make([]TrashedChapter, 0, len(state.Outline.Trash))
	for _, item := range state.Outline.Trash {
		_, match := wanted[item.ID]
		if restoreAll || match {
			toRestore = append(toRestore, item)
		} else {
			keptTrash = append(keptTrash, item)
		}
	}
	if len(toRestore) == 0 {
		return BookState{}, apperr.New(apperr.CodeNotFound, "trashed chapter not found")
	}

	slices.SortFunc(toRestore, func(a, b TrashedChapter) int {
		if a.OriginalIndex != b.OriginalIndex {
			return a.OriginalIndex - b.OriginalIndex
		}
		return strings.Compare(a.ID, b.ID)
	})

	type movedPair struct {
		src string
		dst string
	}
	moved := make([]movedPair, 0, len(toRestore))
	rollbackMoves := func() {
		for _, pair := range slices.Backward(moved) {
			_ = storage.RenameWithRetry(pair.dst, pair.src)
		}
	}

	chapters := slices.Clone(state.Outline.Chapters)
	for _, item := range toRestore {
		srcPath, err := trashFilePath(dir, item.ID)
		if err != nil {
			rollbackMoves()
			return BookState{}, err
		}
		dstPath, err := chapterFilePath(dir, item.ID)
		if err != nil {
			rollbackMoves()
			return BookState{}, err
		}
		if err := storage.RenameWithRetry(srcPath, dstPath); err != nil {
			rollbackMoves()
			return BookState{}, apperr.Wrap(apperr.CodeInternal, "restore chapter from trash", err)
		}
		moved = append(moved, movedPair{src: srcPath, dst: dstPath})

		insertAt := max(0, min(item.OriginalIndex, len(chapters)))
		chapters = slices.Insert(chapters, insertAt, item.ChapterEntry)
	}

	restoredIDs := make(map[string]struct{}, len(toRestore))
	for _, item := range toRestore {
		restoredIDs[item.ID] = struct{}{}
	}
	now := m.nowRFC3339()
	state.Outline.Chapters = chapters
	state.Outline.Trash = keptTrash
	if err := refreshBookDiagnostics(context.Background(), dir, &state.Book, state.Outline, diagRefreshOptions{
		bodyCheckedIDs: restoredIDs,
	}); err != nil {
		return BookState{}, err
	}
	state.Book.Stats = recomputeBookStats(state.Outline, state.Book.Stats.CleanAppliedCount, state.Book.Stats.StructureModified)
	state.Book.Revision++
	state.Book.UpdatedAt = now

	if err := writeJSONPrivate(filepath.Join(dir, outlineFileName), state.Outline); err != nil {
		rollbackMoves()
		return BookState{}, apperr.Wrap(apperr.CodeInternal, "save outline after restore", err)
	}
	if err := writeJSONPrivate(filepath.Join(dir, manifestFileName), state.Book); err != nil {
		return BookState{}, apperr.Wrap(apperr.CodeInternal, "save manifest after restore", err)
	}
	if len(keptTrash) == 0 {
		_ = os.Remove(filepath.Join(dir, trashDirName))
	}
	return state, nil
}

// EmptyTrash 永久清空指定书籍回收站中的所有已删除章节。
func (m *Manager) EmptyTrash(bookID string) (BookState, error) {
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
	if len(state.Outline.Trash) == 0 {
		return state, nil
	}
	for _, item := range state.Outline.Trash {
		if p, pathErr := trashFilePath(dir, item.ID); pathErr == nil {
			_ = os.Remove(p)
		}
		removeBaselineFile(dir, item.ID)
	}
	_ = os.Remove(filepath.Join(dir, trashDirName))
	now := m.nowRFC3339()
	state.Outline.Trash = []TrashedChapter{}
	state.Book.Stats = recomputeBookStats(state.Outline, state.Book.Stats.CleanAppliedCount, true)
	state.Book.Revision++
	state.Book.UpdatedAt = now

	if err := writeJSONPrivate(filepath.Join(dir, outlineFileName), state.Outline); err != nil {
		return BookState{}, apperr.Wrap(apperr.CodeInternal, "save outline after empty trash", err)
	}
	if err := writeJSONPrivate(filepath.Join(dir, manifestFileName), state.Book); err != nil {
		return BookState{}, apperr.Wrap(apperr.CodeInternal, "save manifest after empty trash", err)
	}
	return state, nil
}
