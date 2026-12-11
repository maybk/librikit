package service

import (
	"context"
	"encoding/json/v2"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"librikit/internal/apperr"
	"librikit/internal/i18n"
	"librikit/internal/settings"
	"librikit/internal/storage"
	"librikit/internal/task"
	"librikit/libricore"
	"librikit/libricore/libritest"
	"librikit/libricore/merge"
	"librikit/libricore/outline/builtin"
)

func TestServiceBootstrapFiveDomainLayoutLegacyMarkersAndShutdown(t *testing.T) {
	root := t.TempDir()

	// 预置旧 run 沙箱、杂物文件与遗留 .metadata_never_index 标记。
	oldRunDir := storage.RunTmpDir(root, "old-crashed-run")
	if err := os.MkdirAll(filepath.Join(oldRunDir, "scratch"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(oldRunDir, "scratch", "leftover.transcode.txt"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	strayTmpFile := filepath.Join(storage.TmpDir(root), "stray.tmp")
	if err := os.WriteFile(strayTmpFile, []byte("junk"), 0o600); err != nil {
		t.Fatal(err)
	}
	rootMarker := filepath.Join(root, legacyNoIndexMarkerName)
	if err := os.WriteFile(rootMarker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	logsDir := storage.LogsDir(root)
	if err := os.MkdirAll(logsDir, 0o700); err != nil {
		t.Fatal(err)
	}
	logsMarker := filepath.Join(logsDir, legacyNoIndexMarkerName)
	if err := os.WriteFile(logsMarker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	// 符号链接形式的标记文件绝不能被清理误删。
	outsideTarget := filepath.Join(t.TempDir(), "keep.txt")
	if err := os.WriteFile(outsideTarget, []byte("safe"), 0o600); err != nil {
		t.Fatal(err)
	}
	stateDir := storage.StateDir(root)
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		t.Fatal(err)
	}
	symlinkMarker := filepath.Join(stateDir, legacyNoIndexMarkerName)
	createdSymlink := false
	if runtime.GOOS != "windows" {
		if err := os.Symlink(outsideTarget, symlinkMarker); err == nil {
			createdSymlink = true
		}
	}

	level := &slog.LevelVar{}
	svc := New(root, "0.1.0", settings.NewStore(root))
	svc.SetLogger(slog.Default(), level)
	svc.Bootstrap(context.Background())

	// 旧 run 目录、杂物与常规 .metadata_never_index 应被立即清扫；当前进程 run 目录必须保留。
	if _, err := os.Stat(oldRunDir); !os.IsNotExist(err) {
		t.Fatalf("expected old run dir removed, err=%v", err)
	}
	if _, err := os.Stat(strayTmpFile); !os.IsNotExist(err) {
		t.Fatalf("expected stray tmp file removed, err=%v", err)
	}
	if _, err := os.Stat(rootMarker); !os.IsNotExist(err) {
		t.Fatalf("expected legacy root .metadata_never_index removed, err=%v", err)
	}
	if _, err := os.Stat(logsMarker); !os.IsNotExist(err) {
		t.Fatalf("expected legacy logs .metadata_never_index removed, err=%v", err)
	}
	if createdSymlink {
		if _, err := os.Lstat(symlinkMarker); err != nil {
			t.Fatalf("symlink marker should not be removed: %v", err)
		}
	}
	// Bootstrap 不应预建空书库与空 run 目录，且已有 tmp/ 下的 CACHEDIR.TAG 应自动补齐。
	if _, err := os.Stat(storage.BooksDir(root)); !os.IsNotExist(err) {
		t.Fatalf("Bootstrap must not pre-create empty books dir, err=%v", err)
	}
	if _, err := os.Stat(svc.runTmpDir); !os.IsNotExist(err) {
		t.Fatalf("Bootstrap must not pre-create empty runTmpDir, err=%v", err)
	}
	cacheTagPath := filepath.Join(storage.TmpDir(root), storage.CacheDirTagFileName)
	tagRaw, err := os.ReadFile(cacheTagPath)
	if err != nil || !strings.HasPrefix(string(tagRaw), "Signature: 8a477f597d28d172789f06886806bc55") {
		t.Fatalf("expected valid tmp/CACHEDIR.TAG preserved after Bootstrap, got (%q, %v)", string(tagRaw), err)
	}

	// 运行期按需使用当前 run 临时目录后，正常退出必须清零当前 run-<runId> 并保留 CACHEDIR.TAG。
	if err := storage.EnsureTmpDir(root, storage.RunScratchDir(root, svc.runID)); err != nil {
		t.Fatalf("EnsureTmpDir: %v", err)
	}
	if _, err := os.Stat(svc.runTmpDir); err != nil {
		t.Fatalf("expected current runTmpDir created on demand: %v", err)
	}

	debug := true
	updated, err := svc.UpdateSettings(settings.Patch{DebugLogging: &debug})
	if err != nil {
		t.Fatalf("UpdateSettings: %v", err)
	}
	if !updated.DebugLogging || level.Level() != slog.LevelDebug {
		t.Fatalf("expected debug log level enabled, got %v", level.Level())
	}
	if _, err := os.Stat(storage.SettingsPath(root)); err != nil {
		t.Fatalf("expected settings persisted under config/settings.json: %v", err)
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

	// 正常退出后当前 run-<runId> 目录必须清零。
	if err := svc.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	if _, err := os.Stat(svc.runTmpDir); !os.IsNotExist(err) {
		t.Fatalf("expected current runTmpDir removed after clean Shutdown, err=%v", err)
	}
	if _, err := os.Stat(cacheTagPath); err != nil {
		t.Fatalf("expected tmp/CACHEDIR.TAG preserved after Shutdown: %v", err)
	}
}

func TestServiceBootstrapRespectsCanceledContext(t *testing.T) {
	root := t.TempDir()
	oldRunDir := storage.RunTmpDir(root, "old-run")
	if err := os.MkdirAll(oldRunDir, 0o700); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	svc := New(root, "0.1.0", settings.NewStore(root))
	svc.Bootstrap(ctx)

	if _, err := os.Stat(oldRunDir); err != nil {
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

	imported, err := svc.ImportBook(context.Background(), bookPath, storage.BookMetadataPatch{}, "")
	if err != nil {
		t.Fatalf("ImportBook: %v", err)
	}
	if imported.Book.Name != "星港图书管理员" || imported.Book.Author != "林晚舟" || len(imported.Outline.Chapters) != 2 {
		t.Fatalf("unexpected imported book: %+v chapters=%d", imported.Book, len(imported.Outline.Chapters))
	}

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

	snap, err := svc.OpenBook(context.Background(), imported.Book.ID)
	if err != nil || len(snap.Outline.Chapters) != 2 {
		t.Fatalf("OpenBook failed: %+v err=%v", snap, err)
	}
	edited, err := svc.SaveChapterContent(imported.Book.ID, snap.Outline.Chapters[0].ID, nil, "修订后的星港序章内容")
	if err != nil || !edited.Chapter.Edited {
		t.Fatalf("SaveChapterContent failed: %+v err=%v", edited, err)
	}

	recipe := libricore.DefaultRecipe()
	recipe.Output.Location = libricore.OutputLocation{Mode: libricore.OutputLocationCustom, Path: outDir}
	summary, err := svc.ExecuteBookExport(context.Background(), imported.Book.ID, recipe)
	if err != nil {
		t.Fatalf("ExecuteBookExport: %v", err)
	}
	if summary.BookID != imported.Book.ID || summary.OutputFormat != string(recipe.Output.Format) {
		t.Fatalf("unexpected task summary: %+v", summary)
	}

	deadline := time.Now().Add(5 * time.Second)
	var finalRec task.Record
	for time.Now().Before(deadline) {
		cur, gErr := svc.GetTask(summary.ID)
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

	merged, err := svc.ImportMergedBook(context.Background(), MergeOpenRequest{
		Name:    "合集测试",
		Files:   []merge.InputFile{{Path: bookPath}},
		Options: merge.Options{Name: "合集测试"},
	})
	if err != nil || !merged.Book.Source.IsMerged {
		t.Fatalf("ImportMergedBook failed: %+v err=%v", merged, err)
	}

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

	if _, err := svc.PreviewBookPlan(context.Background(), imported.Book.ID, recipe); apperr.ReasonOf(err) != apperr.ReasonPathInsideDataDir {
		t.Fatalf("PreviewBookPlan expected %s, got %v", apperr.ReasonPathInsideDataDir, err)
	}
	if _, err := svc.PreviewBookOutput(context.Background(), imported.Book.ID, recipe, 1, false, 4096); apperr.ReasonOf(err) != apperr.ReasonPathInsideDataDir {
		t.Fatalf("PreviewBookOutput expected %s, got %v", apperr.ReasonPathInsideDataDir, err)
	}
	if _, err := svc.ExecuteBookExport(context.Background(), imported.Book.ID, recipe); apperr.ReasonOf(err) != apperr.ReasonPathInsideDataDir {
		t.Fatalf("ExecuteBookExport expected %s, got %v", apperr.ReasonPathInsideDataDir, err)
	}
	if _, err := svc.SubmitBatchTasks(context.Background(), BatchSubmitRequest{
		Paths:          []string{bookPath},
		RecipeID:       "builtin:default",
		OutputOverride: &recipe.Output.Location,
	}); apperr.ReasonOf(err) != apperr.ReasonPathInsideDataDir {
		t.Fatalf("SubmitBatchTasks expected %s, got %v", apperr.ReasonPathInsideDataDir, err)
	}
}

func TestServiceImmediateOrphanSnapshotCleanupInFlightGuardAndRecoveryOrder(t *testing.T) {
	root := t.TempDir()
	snapshotsRoot := storage.SnapshotsDir(root)
	orphanSnap := filepath.Join(snapshotsRoot, "fresh-orphan")
	activeSnap := filepath.Join(snapshotsRoot, "active-queued")
	crashedSnap := filepath.Join(snapshotsRoot, "crashed-running")
	inFlightSnap := filepath.Join(snapshotsRoot, "in-flight-creating")

	for _, dir := range []string{orphanSnap, activeSnap, crashedSnap, inFlightSnap} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "snapshot.json"), []byte("{}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	// 同时构造一条处于 backed_up 的书库替换事务，验证 Bootstrap 会先恢复 journals 再清扫旧 tmp/run-*。
	bookID := uuid.NewV7().String()
	journalsDir := storage.JournalsDir(root)
	backupDir := filepath.Join(journalsDir, bookID+".backup-"+uuid.NewV7().String())
	if err := os.MkdirAll(backupDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(backupDir, "restored.txt"), []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}
	oldStaged := filepath.Join(storage.RunStagingDir(root, "old-run-tx"), "."+bookID+".staged-1")
	if err := os.MkdirAll(oldStaged, 0o700); err != nil {
		t.Fatal(err)
	}
	journalPayload, _ := json.Marshal(map[string]any{
		"version": 1,
		"stage":   "backed_up",
		"target":  filepath.Join(storage.BooksDir(root), bookID),
		"staged":  oldStaged,
		"backup":  backupDir,
	})
	if err := storage.WritePrivateFile(filepath.Join(journalsDir, bookID+".replace.json"), append(journalPayload, '\n')); err != nil {
		t.Fatal(err)
	}

	// 写入 state/tasks/index.json（1 条 queued 引用 activeSnap + 1 条崩溃残留 running 引用 crashedSnap）。
	indexJSON := `[
		{"id":"t-queued","bookId":"b1","kind":"single","name":"queued","status":"queued","revision":1,"attempt":1,"createdAt":"2026-01-01T00:00:00Z","updatedAt":"2026-01-01T00:00:00Z","snapshotDir":` + strconv.Quote(activeSnap) + `},
		{"id":"t-crashed","bookId":"b2","kind":"single","name":"crashed","status":"running","revision":1,"attempt":1,"createdAt":"2026-01-01T00:00:00Z","updatedAt":"2026-01-01T00:00:00Z","snapshotDir":` + strconv.Quote(crashedSnap) + `}
	]`
	if err := storage.WritePrivateFile(storage.TasksIndexPath(root), []byte(indexJSON)); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"t-queued", "t-crashed"} {
		itemPath, err := storage.TaskItemPath(root, id)
		if err != nil {
			t.Fatal(err)
		}
		if err := storage.WritePrivateFile(itemPath, []byte(`{"recipe":{}}`+"\n")); err != nil {
			t.Fatal(err)
		}
	}

	svc := New(root, "0.1.0", settings.NewStore(root))
	defer func() { _ = svc.Shutdown(context.Background()) }()

	// 启动恢复阶段应将崩溃的 running 任务标为 failed 并立即清理其快照目录。
	crashedRec, err := svc.GetTask("t-crashed")
	if err != nil || crashedRec.Status != task.StatusFailed || crashedRec.ErrorCode != string(apperr.CodeTaskInterrupted) {
		t.Fatalf("expected crashed task marked interrupted failed, got %+v err=%v", crashedRec, err)
	}
	if _, err := os.Stat(crashedSnap); !os.IsNotExist(err) {
		t.Fatalf("expected crashed task snapshot removed on recovery, err=%v", err)
	}

	// 登记正在冻结中的快照，验证立即清扫孤儿快照时（即便 fresh）会清 orphanSnap、保留 activeSnap 与 inFlightSnap。
	release := svc.trackInFlightSnapshot(inFlightSnap)
	svc.cleanupOrphanSnapshots(context.Background())
	release()

	if _, err := os.Stat(orphanSnap); !os.IsNotExist(err) {
		t.Fatalf("expected fresh orphan snapshot removed immediately without 24h TTL, err=%v", err)
	}
	if _, err := os.Stat(activeSnap); err != nil {
		t.Fatalf("expected active queued task snapshot preserved, err=%v", err)
	}
	if _, err := os.Stat(inFlightSnap); err != nil {
		t.Fatalf("expected in-flight snapshot preserved during creation window, err=%v", err)
	}

	// 完整执行 Bootstrap 顺序：先恢复 journals -> 清旧 tmp/run-*。
	if err := svc.libraryMgr.BootstrapRecover(context.Background()); err != nil {
		t.Fatalf("BootstrapRecover: %v", err)
	}
	svc.cleanupStaleRunDirs(context.Background())

	if raw, err := os.ReadFile(filepath.Join(storage.BooksDir(root), bookID, "restored.txt")); err != nil || string(raw) != "ok" {
		t.Fatalf("expected journal rollback restored book dir, got (%q, %v)", string(raw), err)
	}
	if _, err := os.Stat(storage.RunTmpDir(root, "old-run-tx")); !os.IsNotExist(err) {
		t.Fatalf("expected old run dir cleaned up after recovery, err=%v", err)
	}

	// 若 state/tasks/index.json 损坏被备份，cleanupOrphanSnapshots 应保留 snapshots/ 现场不误清。
	corruptRoot := t.TempDir()
	preservedSnap := filepath.Join(storage.SnapshotsDir(corruptRoot), "preserve-on-corrupt")
	if err := os.MkdirAll(preservedSnap, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := storage.WritePrivateFile(storage.TasksIndexPath(corruptRoot), []byte("{corrupt")); err != nil {
		t.Fatal(err)
	}
	corruptSvc := New(corruptRoot, "0.1.0", settings.NewStore(corruptRoot))
	defer func() { _ = corruptSvc.Shutdown(context.Background()) }()
	corruptSvc.cleanupOrphanSnapshots(context.Background())
	if _, err := os.Stat(preservedSnap); err != nil {
		t.Fatalf("expected snapshots preserved when task index was corrupt: %v", err)
	}
}

func TestServiceBootstrapConcurrentWithExportAndShutdownTimeoutPreservesRunDir(t *testing.T) {
	root := t.TempDir()
	extDir := t.TempDir()
	outDir := filepath.Join(t.TempDir(), "exports")
	svc := New(root, "0.1.0", settings.NewStore(root))

	bookPath := filepath.Join(extDir, "concurrent.txt")
	if err := os.WriteFile(bookPath, []byte("第一章 并发\n并发导出正文内容。\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	imported, err := svc.ImportBook(context.Background(), bookPath, storage.BookMetadataPatch{}, "")
	if err != nil {
		t.Fatalf("ImportBook: %v", err)
	}

	recipe := libricore.DefaultRecipe()
	recipe.Output.Location = libricore.OutputLocation{Mode: libricore.OutputLocationCustom, Path: outDir}

	// 并发触发 Bootstrap 与多次 ExecuteBookExport，验证无 data race 且导出均成功完成。
	var wg sync.WaitGroup
	taskIDs := make(chan string, 4)
	errCh := make(chan error, 8)
	wg.Go(func() {
		svc.Bootstrap(context.Background())
	})
	for range 3 {
		wg.Go(func() {
			sum, expErr := svc.ExecuteBookExport(context.Background(), imported.Book.ID, recipe)
			if expErr != nil {
				errCh <- expErr
				return
			}
			taskIDs <- sum.ID
		})
	}
	wg.Wait()
	close(taskIDs)
	close(errCh)
	for e := range errCh {
		t.Fatalf("concurrent ExecuteBookExport failed: %v", e)
	}
	for id := range taskIDs {
		deadline := time.Now().Add(5 * time.Second)
		completed := false
		for time.Now().Before(deadline) {
			rec, gErr := svc.GetTask(id)
			if gErr == nil && rec.Status == task.StatusCompleted {
				completed = true
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		if !completed {
			t.Fatalf("concurrent export task %s did not complete", id)
		}
	}

	if err := svc.Shutdown(context.Background()); err != nil {
		t.Fatalf("svc.Shutdown: %v", err)
	}

	// 验证 Shutdown 在 worker 超时未退出时不误删 runTmpDir，待 worker 退出后二次 Shutdown 成功才删除。
	root2 := t.TempDir()
	svc2 := New(root2, "0.1.0", settings.NewStore(root2))
	svc2.Bootstrap(context.Background())
	if err := storage.EnsureTmpDir(root2, storage.RunScratchDir(root2, svc2.runID)); err != nil {
		t.Fatalf("EnsureTmpDir svc2: %v", err)
	}
	if err := svc2.taskMgr.Shutdown(context.Background()); err != nil {
		t.Fatalf("drain initial taskMgr: %v", err)
	}
	entered := make(chan struct{})
	release := make(chan struct{})
	svc2.taskMgr = task.NewManager(root2, storage.RunScratchDir(root2, svc2.runID), 1, task.Hooks{
		ResolveRecipe: func(r libricore.Recipe) (libricore.Recipe, []builtin.RuleDef, error) {
			close(entered)
			<-release
			return r, nil, nil
		},
	})
	svc2.taskMgr.Start()
	if _, err := svc2.taskMgr.Submit(task.SubmitRequest{
		Kind:       task.KindSingle,
		Name:       "slow-worker",
		SourcePath: bookPath,
		Recipe:     recipe,
	}); err != nil {
		t.Fatalf("Submit slow-worker: %v", err)
	}
	<-entered

	timeoutCtx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if err := svc2.Shutdown(timeoutCtx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected DeadlineExceeded on blocked worker shutdown, got %v", err)
	}
	if _, err := os.Stat(svc2.runTmpDir); err != nil {
		t.Fatalf("timed-out Shutdown must preserve runTmpDir while worker is still running: %v", err)
	}

	close(release)
	if err := svc2.Shutdown(context.Background()); err != nil {
		t.Fatalf("second Shutdown after worker exits failed: %v", err)
	}
	if _, err := os.Stat(svc2.runTmpDir); !os.IsNotExist(err) {
		t.Fatalf("expected runTmpDir removed after clean Shutdown, err=%v", err)
	}
	libritest.AssertNoGoroutineLeak(t)
}

func TestServiceOutboundLocalizationForTasksImportAndPresets(t *testing.T) {
	root := t.TempDir()
	extDir := t.TempDir()
	emptyPath := filepath.Join(extDir, "blank.txt")
	if err := os.WriteFile(emptyPath, []byte("   \n\n  "), 0o600); err != nil {
		t.Fatal(err)
	}

	// 预置一条中断的任务记录（磁盘只存语言无关的 ErrorCode 与原始英文 ErrorDetail）。
	crashedID := uuid.NewV7().String()
	now := time.Now().UTC().Format(time.RFC3339)
	indexRaw, err := json.Marshal([]task.Summary{{
		ID:           crashedID,
		Kind:         task.KindSingle,
		Name:         "interrupted-book",
		Status:       task.StatusRunning,
		OutputFormat: string(libricore.FormatTXT),
		SplitMode:    string(libricore.SplitModePerChapter),
		Revision:     1,
		Attempt:      1,
		CreatedAt:    now,
		UpdatedAt:    now,
	}})
	if err != nil {
		t.Fatal(err)
	}
	if err := storage.WritePrivateFile(storage.TasksIndexPath(root), append(indexRaw, '\n')); err != nil {
		t.Fatal(err)
	}
	detailRaw, err := json.Marshal(struct {
		Recipe libricore.Recipe `json:"recipe"`
	}{
		Recipe: libricore.DefaultRecipe(),
	})
	if err != nil {
		t.Fatal(err)
	}
	itemPath, err := storage.TaskItemPath(root, crashedID)
	if err != nil {
		t.Fatal(err)
	}
	if err := storage.WritePrivateFile(itemPath, append(detailRaw, '\n')); err != nil {
		t.Fatal(err)
	}

	st := settings.NewStore(root)
	zhLang := "zh-CN"
	if _, err := st.Update(settings.Patch{Language: &zhLang}); err != nil {
		t.Fatal(err)
	}
	svc := New(root, "0.1.0", st)
	svc.Bootstrap(context.Background())
	defer func() { _ = svc.Shutdown(context.Background()) }()

	// 1. 中文下任务摘要、详情、批量导入失败与预设导入校验错误均输出中文，且不污染 Legado WarningCode。
	wantInterruptedZh := i18n.FormatInlineError(apperr.New(apperr.CodeTaskInterrupted, ""), "zh-CN")
	tasksZh, err := svc.ListTasks()
	if err != nil || len(tasksZh) != 1 || tasksZh[0].ErrorDetail != wantInterruptedZh {
		t.Fatalf("ListTasks zh = %+v err=%v, want ErrorDetail=%q", tasksZh, err, wantInterruptedZh)
	}
	recZh, err := svc.GetTask(crashedID)
	if err != nil || recZh.ErrorDetail != wantInterruptedZh {
		t.Fatalf("GetTask zh = %+v err=%v, want ErrorDetail=%q", recZh, err, wantInterruptedZh)
	}

	impZh, err := svc.ImportBookPaths(context.Background(), []string{emptyPath})
	wantEmptyZh := i18n.FormatInlineError(apperr.New(apperr.CodeInputEmpty, ""), "zh-CN")
	if err != nil || len(impZh.Failed) != 1 || impZh.Failed[0].Error != wantEmptyZh {
		t.Fatalf("ImportBookPaths zh = %+v err=%v, want %q", impZh, err, wantEmptyZh)
	}

	legadoJSON := `[
		{"name":"InvalidRegex","rule":"[unclosed","example":"","enable":true},
		{"name":"Mismatch","rule":"^Chapter [0-9]+$","example":"不匹配","enable":true}
	]`
	prevZh, err := svc.PreviewImportPresets(legadoJSON)
	wantRegexZh := i18n.FormatInlineError(apperr.New(apperr.Code(libricore.CodeRuleInvalidRegex), ""), "zh-CN")
	wantMismatchZh := i18n.ReasonText(apperr.ReasonPresetExampleMismatch, "zh-CN")
	if err != nil || len(prevZh) != 2 {
		t.Fatalf("PreviewImportPresets zh = %+v err=%v", prevZh, err)
	}
	if prevZh[0].Status != "invalid" || prevZh[0].Warning != wantRegexZh {
		t.Fatalf("invalid preset entry zh = %+v, want Warning=%q", prevZh[0], wantRegexZh)
	}
	if prevZh[1].Warning != wantMismatchZh {
		t.Fatalf("mismatch preset entry zh = %+v, want Warning=%q", prevZh[1], wantMismatchZh)
	}

	// 2. 切换至英文后，同一条磁盘历史任务立即可返回英文文案，验证未把旧语言写死在持久化文件中。
	enLang := "en-US"
	if _, err := svc.UpdateSettings(settings.Patch{Language: &enLang}); err != nil {
		t.Fatal(err)
	}
	wantInterruptedEn := i18n.FormatInlineError(apperr.New(apperr.CodeTaskInterrupted, ""), "en-US")
	tasksEn, err := svc.ListTasks()
	if err != nil || len(tasksEn) != 1 || tasksEn[0].ErrorDetail != wantInterruptedEn {
		t.Fatalf("ListTasks en = %+v err=%v, want ErrorDetail=%q", tasksEn, err, wantInterruptedEn)
	}
	impEn, err := svc.ImportBookPaths(context.Background(), []string{emptyPath})
	wantEmptyEn := i18n.FormatInlineError(apperr.New(apperr.CodeInputEmpty, ""), "en-US")
	if err != nil || len(impEn.Failed) != 1 || impEn.Failed[0].Error != wantEmptyEn {
		t.Fatalf("ImportBookPaths en = %+v err=%v, want %q", impEn, err, wantEmptyEn)
	}
	prevEn, err := svc.PreviewImportPresets(legadoJSON)
	wantMismatchEn := i18n.ReasonText(apperr.ReasonPresetExampleMismatch, "en-US")
	if err != nil || len(prevEn) != 2 || prevEn[1].Warning != wantMismatchEn {
		t.Fatalf("PreviewImportPresets en = %+v err=%v, want mismatch=%q", prevEn, err, wantMismatchEn)
	}
}
