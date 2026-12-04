package library

import (
	"os"
	"path/filepath"
	"testing"

	"librikit/internal/apperr"
	"librikit/internal/storage"
	"librikit/libricore"
)

func TestReadingPositionLifecycleAndTransforms(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	extDir := t.TempDir()
	srcPath := writeSampleBook(t, extDir, "《行路》.txt", sampleNovelText)

	mgr := NewManager(root, "")
	if err := mgr.BootstrapRecover(t.Context()); err != nil {
		t.Fatalf("BootstrapRecover: %v", err)
	}

	defaultRec := libricore.DefaultRecipe().Recognition
	state, err := mgr.ImportFile(t.Context(), srcPath, storage.BookMetadataPatch{}, "", defaultRec, nil)
	if err != nil {
		t.Fatalf("ImportFile: %v", err)
	}
	bookID := state.Book.ID
	initialRev := state.Book.Revision
	targetCh := state.Outline.Chapters[1]

	// 初始无 reading.json 时返回 nil 且无报错。
	if pos, err := mgr.LoadReadingPosition(bookID); err != nil || pos != nil {
		t.Fatalf("initial LoadReadingPosition = (%+v, %v), want (nil, nil)", pos, err)
	}

	// 保存续读位置不递增书籍 Revision。
	saved, err := mgr.SaveReadingPosition(bookID, targetCh.ID, 2)
	if err != nil {
		t.Fatalf("SaveReadingPosition: %v", err)
	}
	if saved.ChapterID != targetCh.ID || saved.Line != 2 || saved.UpdatedAt == "" {
		t.Fatalf("unexpected saved position: %+v", saved)
	}

	afterState, err := mgr.GetBookState(bookID)
	if err != nil {
		t.Fatalf("GetBookState: %v", err)
	}
	if afterState.Book.Revision != initialRev {
		t.Fatalf("SaveReadingPosition mutated revision: got %d, want %d", afterState.Book.Revision, initialRev)
	}

	loaded, err := mgr.LoadReadingPosition(bookID)
	if err != nil || loaded == nil || loaded.ChapterID != targetCh.ID || loaded.Line != 2 {
		t.Fatalf("LoadReadingPosition = (%+v, %v), want chapter=%s line=2", loaded, err, targetCh.ID)
	}

	// 非法参数拦截。
	if _, err := mgr.SaveReadingPosition(bookID, "not-a-uuid", 0); apperr.CodeOf(err) != apperr.CodeInvalidConfig {
		t.Fatalf("expected invalid config for bad chapterId, got %v", err)
	}
	if _, err := mgr.SaveReadingPosition(bookID, targetCh.ID, -3); apperr.CodeOf(err) != apperr.CodeInvalidConfig {
		t.Fatalf("expected invalid config for negative line, got %v", err)
	}

	// ApplyClean 保留既有 chapterId，应同步保留 reading.json。
	cleanSpec := libricore.CleanSpec{
		Rules: []libricore.CleanRuleSpec{
			{ID: "rm-ad", Kind: "delete-line", Enabled: true, Pattern: "广告：.*", Regex: true},
		},
	}
	if _, _, err := mgr.ApplyClean(t.Context(), bookID, cleanSpec); err != nil {
		t.Fatalf("ApplyClean: %v", err)
	}
	afterCleanPos, err := mgr.LoadReadingPosition(bookID)
	if err != nil || afterCleanPos == nil || afterCleanPos.ChapterID != targetCh.ID || afterCleanPos.Line != 2 {
		t.Fatalf("ApplyClean should preserve reading position, got (%+v, %v)", afterCleanPos, err)
	}

	// ReRecognize 重建章节 ID，应自然清空旧 reading.json，不保留失效章节锚点。
	if _, _, err := mgr.ReRecognize(t.Context(), bookID, "UTF-8", defaultRec, nil, true); err != nil {
		t.Fatalf("ReRecognize: %v", err)
	}
	if afterReRecPos, err := mgr.LoadReadingPosition(bookID); err != nil || afterReRecPos != nil {
		t.Fatalf("ReRecognize should clear reading position, got (%+v, %v)", afterReRecPos, err)
	}

	// 损坏的 reading.json 静默返回 nil，不阻塞打开书籍。
	bookDir, err := mgr.bookDir(bookID)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(bookDir, readingFileName), []byte("{broken"), 0o600); err != nil {
		t.Fatal(err)
	}
	if corruptPos, err := mgr.LoadReadingPosition(bookID); err != nil || corruptPos != nil {
		t.Fatalf("corrupt reading.json should return (nil, nil), got (%+v, %v)", corruptPos, err)
	}

	// 删书后拒绝继续写入幽灵目录。
	if err := mgr.DeleteBook(bookID); err != nil {
		t.Fatalf("DeleteBook: %v", err)
	}
	if _, err := mgr.SaveReadingPosition(bookID, targetCh.ID, 1); apperr.CodeOf(err) != apperr.CodeNotFound {
		t.Fatalf("expected not found after DeleteBook, got %v", err)
	}
}
