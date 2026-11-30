package service

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"librikit/internal/apperr"
	"librikit/internal/settings"
	"librikit/internal/storage"
	"librikit/internal/task"
	"librikit/libricore"
	"librikit/libricore/merge"
)

func TestServiceBootstrapAndSettingsSync(t *testing.T) {
	root := t.TempDir()
	cacheDir := storage.CacheDir(root)
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		t.Fatal(err)
	}
	staleFile := filepath.Join(cacheDir, "stale.txt")
	freshFile := filepath.Join(cacheDir, "fresh.txt")
	if err := os.WriteFile(staleFile, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(freshFile, []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}
	oldTime := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(staleFile, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}

	level := &slog.LevelVar{}
	svc := New(root, "0.1.0", settings.NewStore(root))
	svc.SetLogger(slog.Default(), level)
	svc.Bootstrap(context.Background())
	defer func() { _ = svc.Shutdown(context.Background()) }()

	if _, err := os.Stat(staleFile); !os.IsNotExist(err) {
		t.Fatalf("expected stale cache file removed, err=%v", err)
	}
	if _, err := os.Stat(freshFile); err != nil {
		t.Fatalf("expected fresh cache file preserved, err=%v", err)
	}

	debug := true
	updated, err := svc.UpdateSettings(settings.Patch{DebugLogging: &debug})
	if err != nil {
		t.Fatalf("UpdateSettings: %v", err)
	}
	if !updated.DebugLogging || level.Level() != slog.LevelDebug {
		t.Fatalf("expected debug log level enabled, got %v", level.Level())
	}

	var openedDir string
	svc.openDirFn = func(dir string) error {
		openedDir = dir
		return nil
	}
	if err := svc.OpenLogsDir(); err != nil {
		t.Fatalf("OpenLogsDir: %v", err)
	}
	if openedDir != storage.LogsDir(root) {
		t.Fatalf("opened %q, want %q", openedDir, storage.LogsDir(root))
	}
}

func TestServiceBootstrapRespectsCanceledContext(t *testing.T) {
	root := t.TempDir()
	cacheDir := storage.CacheDir(root)
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		t.Fatal(err)
	}
	staleFile := filepath.Join(cacheDir, "stale.txt")
	if err := os.WriteFile(staleFile, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	oldTime := time.Now().Add(-48 * time.Hour)
	if err := os.Chtimes(staleFile, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	svc := New(root, "0.1.0", settings.NewStore(root))
	svc.Bootstrap(ctx)

	if _, err := os.Stat(staleFile); err != nil {
		t.Fatalf("canceled Bootstrap should not clean files, stat err=%v", err)
	}
}

func TestManagedLibraryImportEditExportAndDelete(t *testing.T) {
	root := t.TempDir()
	extDir := t.TempDir()
	outDir := filepath.Join(t.TempDir(), "exports")
	svc := New(root, "0.1.0", settings.NewStore(root))
	svc.Bootstrap(context.Background())
	defer func() { _ = svc.Shutdown(context.Background()) }()

	bookPath := filepath.Join(extDir, "星港图书管理员 作者：林晚舟（精校版）.txt")
	content := "第一章 开始\n这是第一段内容。\n\n第二章 继续\n这是第二段内容。\n"
	if err := os.WriteFile(bookPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	// 导入单书，自动解析书名与作者。
	imported, err := svc.ImportBook(context.Background(), bookPath, storage.BookMetadataPatch{}, "")
	if err != nil {
		t.Fatalf("ImportBook: %v", err)
	}
	if imported.Book.Name != "星港图书管理员" || imported.Book.Author != "林晚舟" || len(imported.Outline.Chapters) != 2 {
		t.Fatalf("unexpected imported book: %+v chapters=%d", imported.Book, len(imported.Outline.Chapters))
	}

	// 编辑元数据并校验空书名拦截。
	updatedMeta, err := svc.UpdateBookMeta(imported.Book.ID, storage.BookMetadataPatch{
		Name:   "星港夜行笔记",
		Author: "晚舟",
		Genre:  "qingxiaoshuo",
	})
	if err != nil || updatedMeta.Name != "星港夜行笔记" {
		t.Fatalf("UpdateBookMeta failed: %+v err=%v", updatedMeta, err)
	}
	if _, err := svc.UpdateBookMeta(imported.Book.ID, storage.BookMetadataPatch{Name: "   "}); err == nil {
		t.Fatal("expected error for blank book title")
	}

	// 打开书籍并修改第一章正文与删除第二章后恢复。
	snap, err := svc.OpenBook(context.Background(), imported.Book.ID)
	if err != nil || len(snap.Outline.Chapters) != 2 {
		t.Fatalf("OpenBook failed: %+v err=%v", snap, err)
	}
	edited, err := svc.SaveChapterContent(imported.Book.ID, snap.Outline.Chapters[0].ID, nil, "修订后的星港序章内容")
	if err != nil || !edited.Chapter.Edited {
		t.Fatalf("SaveChapterContent failed: %+v err=%v", edited, err)
	}

	// 导出受管书籍并等待后台任务完成，确认导出文本包含最新编辑内容。
	recipe := libricore.DefaultRecipe()
	recipe.Output.Location = libricore.OutputLocation{Mode: libricore.OutputLocationCustom, Path: outDir}
	rec, err := svc.ExecuteBookExport(context.Background(), imported.Book.ID, recipe)
	if err != nil {
		t.Fatalf("ExecuteBookExport: %v", err)
	}
	if rec.BookID != imported.Book.ID {
		t.Fatalf("expected task.BookID=%q, got %q", imported.Book.ID, rec.BookID)
	}

	deadline := time.Now().Add(5 * time.Second)
	var finalRec task.Record
	for time.Now().Before(deadline) {
		cur, gErr := svc.GetTask(rec.ID)
		if gErr == nil && cur.Status.IsTerminal() {
			finalRec = cur
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	if finalRec.Status != task.StatusCompleted || len(finalRec.Files) != 1 {
		t.Fatalf("export task did not complete: %+v", finalRec)
	}
	exportedRaw, err := os.ReadFile(filepath.Join(finalRec.OutputDir, finalRec.Files[0].FileName))
	if err != nil || !strings.Contains(string(exportedRaw), "修订后的星港序章内容") {
		t.Fatalf("exported content mismatch: text=%q err=%v", string(exportedRaw), err)
	}

	// 合并导入生成受管书籍。
	merged, err := svc.ImportMergedBook(context.Background(), MergeOpenRequest{
		Name:    "合集测试",
		Files:   []merge.InputFile{{Path: bookPath}},
		Options: merge.Options{Name: "合集测试"},
	})
	if err != nil || !merged.Book.Source.IsMerged {
		t.Fatalf("ImportMergedBook failed: %+v err=%v", merged, err)
	}

	// 书库列表应有 2 本书；删除原导入书籍后外部原件完好。
	books, err := svc.ListBooks()
	if err != nil || len(books) != 2 {
		t.Fatalf("expected 2 books, got %d err=%v", len(books), err)
	}
	if err := svc.DeleteBook(imported.Book.ID); err != nil {
		t.Fatalf("DeleteBook: %v", err)
	}
	if _, err := os.Stat(bookPath); err != nil {
		t.Fatalf("external original file must not be deleted: %v", err)
	}
	if _, err := svc.OpenBook(context.Background(), imported.Book.ID); apperr.CodeOf(err) != apperr.CodeNotFound {
		t.Fatalf("expected CodeNotFound for deleted book, got %v", err)
	}
}

func TestOutputInsideManagedLibraryBlocked(t *testing.T) {
	root := t.TempDir()
	extDir := t.TempDir()
	svc := New(root, "0.1.0", settings.NewStore(root))
	svc.Bootstrap(context.Background())
	defer func() { _ = svc.Shutdown(context.Background()) }()

	bookPath := filepath.Join(extDir, "guard.txt")
	if err := os.WriteFile(bookPath, []byte("第一章 边界\n正文内容。\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	imported, err := svc.ImportBook(context.Background(), bookPath, storage.BookMetadataPatch{}, "")
	if err != nil {
		t.Fatalf("ImportBook: %v", err)
	}

	blockedDir := filepath.Join(storage.BooksDir(root), "nested-out")
	recipe := libricore.DefaultRecipe()
	recipe.Output.Location = libricore.OutputLocation{
		Mode: libricore.OutputLocationCustom,
		Path: blockedDir,
	}

	if _, err := svc.PreviewBookPlan(context.Background(), imported.Book.ID, recipe); apperr.CodeOf(err) != apperr.CodeOutputSameAsInput {
		t.Fatalf("PreviewBookPlan expected %s, got %v", apperr.CodeOutputSameAsInput, err)
	}
	if _, err := svc.PreviewBookOutput(context.Background(), imported.Book.ID, recipe, 1, false, 4096); apperr.CodeOf(err) != apperr.CodeOutputSameAsInput {
		t.Fatalf("PreviewBookOutput expected %s, got %v", apperr.CodeOutputSameAsInput, err)
	}
	if _, err := svc.ExecuteBookExport(context.Background(), imported.Book.ID, recipe); apperr.CodeOf(err) != apperr.CodeOutputSameAsInput {
		t.Fatalf("ExecuteBookExport expected %s, got %v", apperr.CodeOutputSameAsInput, err)
	}
	if _, err := svc.SubmitBatchTasks(context.Background(), BatchSubmitRequest{
		Paths:          []string{bookPath},
		RecipeID:       "builtin:default",
		OutputOverride: &recipe.Output.Location,
	}); apperr.CodeOf(err) != apperr.CodeOutputSameAsInput {
		t.Fatalf("SubmitBatchTasks expected %s, got %v", apperr.CodeOutputSameAsInput, err)
	}
}

func TestServiceCleanupStaleTaskSnapshotsAndCrashRecovery(t *testing.T) {
	root := t.TempDir()
	snapshotsRoot := filepath.Join(storage.CacheDir(root), taskSnapshotsDirName)
	staleOrphan := filepath.Join(snapshotsRoot, "stale-orphan")
	freshOrphan := filepath.Join(snapshotsRoot, "fresh-orphan")
	activeStale := filepath.Join(snapshotsRoot, "active-stale")
	crashedDir := filepath.Join(snapshotsRoot, "crashed-running")
	for _, dir := range []string{staleOrphan, freshOrphan, activeStale, crashedDir} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "snapshot.json"), []byte("{}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	oldTime := time.Now().Add(-48 * time.Hour)
	for _, dir := range []string{staleOrphan, activeStale} {
		if err := os.Chtimes(dir, oldTime, oldTime); err != nil {
			t.Fatal(err)
		}
	}
	// 故意刷新 task-snapshots 父目录时间为最新，验证逐子目录清理不会受父目录 ModTime 掩盖。
	now := time.Now()
	if err := os.Chtimes(snapshotsRoot, now, now); err != nil {
		t.Fatal(err)
	}

	// 写入包含 1 条 queued（引用 activeStale）与 1 条崩溃残留 running（引用 crashedDir）的 tasks.json。
	tasksJSON := `[
		{"id":"t-queued","bookId":"b1","kind":"single","name":"queued","status":"queued","revision":1,"attempt":1,"createdAt":"2026-01-01T00:00:00Z","updatedAt":"2026-01-01T00:00:00Z","execution":{"bookSnapshotDir":` + strconv.Quote(activeStale) + `}},
		{"id":"t-crashed","bookId":"b2","kind":"single","name":"crashed","status":"running","revision":1,"attempt":1,"createdAt":"2026-01-01T00:00:00Z","updatedAt":"2026-01-01T00:00:00Z","execution":{"bookSnapshotDir":` + strconv.Quote(crashedDir) + `}}
	]`
	if err := storage.WritePrivateFile(storage.TasksPath(root), []byte(tasksJSON)); err != nil {
		t.Fatal(err)
	}

	svc := New(root, "0.1.0", settings.NewStore(root))
	defer func() { _ = svc.Shutdown(context.Background()) }()

	// 启动恢复阶段应将崩溃的 running 任务标为 failed 并立即清理其孤儿快照目录。
	crashedRec, err := svc.GetTask("t-crashed")
	if err != nil || crashedRec.Status != task.StatusFailed || crashedRec.ErrorCode != string(apperr.CodeTaskInterrupted) {
		t.Fatalf("expected crashed task marked interrupted failed, got %+v err=%v", crashedRec, err)
	}
	if _, err := os.Stat(crashedDir); !os.IsNotExist(err) {
		t.Fatalf("expected crashed task snapshot removed on recovery, err=%v", err)
	}

	// 执行缓存清理：删除 staleOrphan，保留 freshOrphan、活跃任务引用的 activeStale 与父容器目录。
	svc.cleanupStaleCache(context.Background(), now)

	if _, err := os.Stat(staleOrphan); !os.IsNotExist(err) {
		t.Fatalf("expected stale orphan snapshot removed, err=%v", err)
	}
	if _, err := os.Stat(freshOrphan); err != nil {
		t.Fatalf("expected fresh orphan snapshot preserved, err=%v", err)
	}
	if _, err := os.Stat(activeStale); err != nil {
		t.Fatalf("expected active queued task snapshot preserved even when old, err=%v", err)
	}
	if _, err := os.Stat(snapshotsRoot); err != nil {
		t.Fatalf("expected task-snapshots container directory preserved, err=%v", err)
	}
}
