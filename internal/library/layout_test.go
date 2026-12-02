package library

import (
	"os"
	"path/filepath"
	"sync"
	"testing"

	"librikit/internal/storage"
	"librikit/libricore"
	"librikit/libricore/merge"
)

func TestBookLayoutOriginalExtensionsLazyTrashAndPureBooksDir(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	extDir := t.TempDir()
	runID := "run-layout-test"
	mgr := NewManager(root, runID)

	txtSrc := writeSampleBook(t, extDir, "plain.txt", sampleNovelText)
	mdSrc := writeSampleBook(t, extDir, "guide.md", "# 第一章 导言\n正文第一段\n\n# 第二章 结语\n正文第二段\n")

	defaultRec := libricore.DefaultRecipe().Recognition
	txtState, err := mgr.ImportFile(t.Context(), txtSrc, storage.BookMetadataPatch{}, "", defaultRec, nil)
	if err != nil {
		t.Fatalf("ImportFile txt: %v", err)
	}
	mdState, err := mgr.ImportFile(t.Context(), mdSrc, storage.BookMetadataPatch{}, "", defaultRec, nil)
	if err != nil {
		t.Fatalf("ImportFile md: %v", err)
	}

	txtDir := filepath.Join(storage.BooksDir(root), txtState.Book.ID)
	mdDir := filepath.Join(storage.BooksDir(root), mdState.Book.ID)

	// 原件保留格式扩展名，且 trash/ 与 baselines/ 初始按需懒创建（不存在）。
	if _, err := os.Stat(filepath.Join(txtDir, rawDirName, "original.txt")); err != nil {
		t.Fatalf("expected raw/original.txt: %v", err)
	}
	if _, err := os.Stat(filepath.Join(mdDir, rawDirName, "original.md")); err != nil {
		t.Fatalf("expected raw/original.md: %v", err)
	}
	for _, lazyDir := range []string{trashDirName, baselinesDirName} {
		if _, err := os.Stat(filepath.Join(txtDir, lazyDir)); !os.IsNotExist(err) {
			t.Fatalf("expected %s lazily omitted on import, stat err=%v", lazyDir, err)
		}
	}

	// 删章时按需创建 trash/，全部恢复后移除空 trash/ 目录。
	if _, err := mgr.DeleteChapters(txtState.Book.ID, []string{txtState.Outline.Chapters[1].ID}); err != nil {
		t.Fatalf("DeleteChapters: %v", err)
	}
	if _, err := os.Stat(filepath.Join(txtDir, trashDirName)); err != nil {
		t.Fatalf("expected trash dir created after DeleteChapters: %v", err)
	}
	// 带回收站章节执行全书清洗，验证 raw/original.txt 与 trash/ 完整保留且 books/ 无杂物。
	cleanSpec := libricore.CleanSpec{
		Rules: []libricore.CleanRuleSpec{{
			ID:      "strip-line",
			Kind:    "delete-line",
			Enabled: true,
			Pattern: "第一行正文",
		}},
	}
	cleaned, rep, err := mgr.ApplyClean(t.Context(), txtState.Book.ID, cleanSpec)
	if err != nil || !rep.Changed || len(cleaned.Outline.Trash) != 1 {
		t.Fatalf("ApplyClean with trash: rep=%+v trash=%d err=%v", rep, len(cleaned.Outline.Trash), err)
	}
	if _, err := os.Stat(filepath.Join(txtDir, rawDirName, "original.txt")); err != nil {
		t.Fatalf("expected raw/original.txt preserved after ApplyClean: %v", err)
	}

	if _, err := mgr.RestoreChapters(txtState.Book.ID, nil); err != nil {
		t.Fatalf("RestoreChapters: %v", err)
	}
	if _, err := os.Stat(filepath.Join(txtDir, trashDirName)); !os.IsNotExist(err) {
		t.Fatalf("expected empty trash dir removed after restoring all chapters, err=%v", err)
	}

	// Markdown 书籍重识别基于 raw/original.md 成功执行。
	if _, _, err := mgr.ReRecognize(t.Context(), mdState.Book.ID, "", defaultRec, nil, true); err != nil {
		t.Fatalf("ReRecognize markdown book: %v", err)
	}
	if _, err := os.Stat(filepath.Join(mdDir, rawDirName, "original.md")); err != nil {
		t.Fatalf("expected raw/original.md preserved after ReRecognize: %v", err)
	}

	// books/ 下只存在正式 <bookId> 目录，无任何 staging / backup / journal 残留。
	bookEntries, err := os.ReadDir(storage.BooksDir(root))
	if err != nil {
		t.Fatalf("ReadDir books: %v", err)
	}
	if len(bookEntries) != 2 {
		t.Fatalf("expected exactly 2 pure book dirs, got %d", len(bookEntries))
	}
	for _, entry := range bookEntries {
		if entry.Name() != txtState.Book.ID && entry.Name() != mdState.Book.ID {
			t.Fatalf("unexpected non-book entry in books/: %q", entry.Name())
		}
	}
}

func TestImportMergedMovesDirectlyFromScratch(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	extDir := t.TempDir()
	runID := "run-merge-move"
	mgr := NewManager(root, runID)

	p1 := writeSampleBook(t, extDir, "01.md", "# 第一章 甲\n内容甲\n")
	p2 := writeSampleBook(t, extDir, "02.md", "# 第二章 乙\n内容乙\n")

	state, err := mgr.ImportMerged(
		t.Context(),
		"合并手记",
		[]merge.InputFile{{Path: p1}, {Path: p2}},
		merge.Options{Name: "合并手记", HeadingMode: merge.HeadingNone, BlankLinesBetween: 1},
		libricore.DefaultRecipe().Recognition,
		nil,
	)
	if err != nil {
		t.Fatalf("ImportMerged: %v", err)
	}
	origPath := filepath.Join(storage.BooksDir(root), state.Book.ID, rawDirName, "original.md")
	sha, size, err := storage.FileSHA256AndSize(origPath)
	if err != nil {
		t.Fatalf("archived merged original missing: %v", err)
	}
	if sha != state.Book.Source.OriginalSHA256 || size != state.Book.Source.OriginalSize {
		t.Fatalf("merged original checksum mismatch: got (%q,%d), want (%q,%d)", sha, size, state.Book.Source.OriginalSHA256, state.Book.Source.OriginalSize)
	}
	// scratch/ 内不应残留 .merge.txt 临时文件（已被直接移入 staging/raw/）。
	scratchEntries, err := os.ReadDir(storage.RunScratchDir(root, runID))
	if err != nil && !os.IsNotExist(err) {
		t.Fatalf("ReadDir scratch: %v", err)
	}
	if len(scratchEntries) != 0 {
		t.Fatalf("expected scratch dir empty after direct move, got %d entries", len(scratchEntries))
	}
}

func TestBootstrapRecoverConcurrentWithReRecognizeAndClean(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	mgr := NewManager(root, "run-concurrent-recover")
	src := writeSampleBook(t, t.TempDir(), "race.txt", sampleNovelText)
	rec := libricore.DefaultRecipe().Recognition
	state, err := mgr.ImportFile(t.Context(), src, storage.BookMetadataPatch{}, "", rec, nil)
	if err != nil {
		t.Fatalf("ImportFile: %v", err)
	}

	cleanSpec := libricore.CleanSpec{
		Rules: []libricore.CleanRuleSpec{{
			ID:      "ad",
			Kind:    "delete-line",
			Enabled: true,
			Pattern: "广告：.*",
			Regex:   true,
		}},
	}

	var wg sync.WaitGroup
	errCh := make(chan error, 32)
	wg.Go(func() {
		for range 12 {
			if err := mgr.BootstrapRecover(t.Context()); err != nil {
				errCh <- err
				return
			}
		}
	})
	wg.Go(func() {
		for range 6 {
			if _, _, err := mgr.ReRecognize(t.Context(), state.Book.ID, "", rec, nil, true); err != nil {
				errCh <- err
				return
			}
			if _, _, err := mgr.ApplyClean(t.Context(), state.Book.ID, cleanSpec); err != nil {
				errCh <- err
				return
			}
		}
	})
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatalf("concurrent BootstrapRecover + transform failed: %v", err)
	}

	finalState, err := mgr.GetBookState(state.Book.ID)
	if err != nil || len(finalState.Outline.Chapters) != 3 {
		t.Fatalf("book corrupted after concurrent recovery: state=%+v err=%v", finalState, err)
	}
}
