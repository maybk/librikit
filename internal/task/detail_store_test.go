package task

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"librikit/internal/apperr"
	"librikit/internal/storage"
	"librikit/libricore"
	"librikit/libricore/pipeline"
)

func seedManagedBookSnapshot(t *testing.T, rootDir, snapID, outDir string) string {
	t.Helper()
	snapDir := filepath.Join(storage.SnapshotsDir(rootDir), snapID)
	if err := os.MkdirAll(snapDir, 0o700); err != nil {
		t.Fatal(err)
	}
	chBodyPath := filepath.Join(snapDir, "ch-1.txt")
	if err := os.WriteFile(chBodyPath, []byte("受管书籍快照正文内容。\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := WriteBookSnapshot(snapDir, pipeline.ChaptersInput{
		Name:   "星海样本",
		Format: libricore.FormatTXT,
		Style:  libricore.StyleFlat,
		Chapters: []pipeline.ChapterInput{{
			ID:           "ch-1",
			Kind:         libricore.NodeHeading,
			Title:        libricore.Title{Display: "第一章 启程", Raw: "第一章 启程"},
			Level:        libricore.LevelChapter,
			HasTitleLine: true,
			HeadingLine:  "第一章 启程",
			BodyPath:     chBodyPath,
		}},
		OutputBaseDir: outDir,
	}); err != nil {
		t.Fatalf("WriteBookSnapshot: %v", err)
	}
	return snapDir
}

func TestCancelQueuedBookTaskClearsSnapshotAndAllowsRetry(t *testing.T) {
	root := t.TempDir()
	outDir := filepath.Join(root, "out")
	initialSnap := seedManagedBookSnapshot(t, root, "snap-initial", outDir)

	var refreshed atomic.Int32
	doneCh := make(chan Summary, 1)
	mgr := NewManager(root, "", 1, Hooks{
		RefreshBookSnapshot: func(_ context.Context, _ string, _ libricore.Recipe) (string, func(), error) {
			refreshed.Add(1)
			return seedManagedBookSnapshot(t, root, "snap-retry", outDir), func() {}, nil
		},
		OnChanged: func(s Summary) {
			if s.Status == StatusCompleted {
				doneCh <- s
			}
		},
	})
	defer func() { _ = mgr.Shutdown(t.Context()) }()

	recipe := libricore.DefaultRecipe()
	recipe.Output.Location = libricore.OutputLocation{Mode: libricore.OutputLocationCustom, Path: outDir}
	const bookID = "01944000-0000-7000-8000-000000000099"

	submitted, err := mgr.Submit(SubmitRequest{
		Kind:      KindSingle,
		BookID:    bookID,
		Name:      "星海样本",
		Recipe:    recipe,
		Execution: &ExecutionSnapshot{BookSnapshotDir: initialSnap},
	})
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}

	// 取消排队中任务：释放初始快照并同步清空 items/<id>.json 中的快照引用。
	cancelled, err := mgr.Cancel(submitted.ID)
	if err != nil || cancelled.Status != StatusCancelled {
		t.Fatalf("Cancel queued task: (%+v, %v)", cancelled, err)
	}
	if _, err := os.Stat(initialSnap); !os.IsNotExist(err) {
		t.Fatalf("expected initial snapshot deleted on cancel, err=%v", err)
	}

	// 重试取消后的任务必须重新调用 RefreshBookSnapshot 并成功完成。
	retried, err := mgr.Retry(submitted.ID)
	if err != nil || retried.Status != StatusQueued || retried.Attempt != 2 {
		t.Fatalf("Retry cancelled book task: (%+v, %v)", retried, err)
	}
	mgr.Start()

	select {
	case finished := <-doneCh:
		if finished.ID != submitted.ID || finished.FileCount != 1 {
			t.Fatalf("unexpected finished summary: %+v", finished)
		}
		if refreshed.Load() != 1 {
			t.Fatalf("expected RefreshBookSnapshot called once, got %d", refreshed.Load())
		}
	case <-time.After(10 * time.Second):
		t.Fatal("retried book task timed out")
	}
}

func TestPausePreservesRefreshedBookSnapshotAcrossRestart(t *testing.T) {
	root := t.TempDir()
	outDir := filepath.Join(root, "out")
	entered := make(chan struct{})
	release := make(chan struct{})
	const bookID = "01944000-0000-7000-8000-000000000088"

	mgr := NewManager(root, "", 1, Hooks{
		RefreshBookSnapshot: func(_ context.Context, _ string, _ libricore.Recipe) (string, func(), error) {
			snap := seedManagedBookSnapshot(t, root, "snap-pause-keep", outDir)
			close(entered)
			<-release
			return snap, func() {}, nil
		},
	})
	recipe := libricore.DefaultRecipe()
	recipe.Output.Location = libricore.OutputLocation{Mode: libricore.OutputLocationCustom, Path: outDir}
	submitted, err := mgr.Submit(SubmitRequest{
		Kind:   KindSingle,
		BookID: bookID,
		Name:   "星海暂停样本",
		Recipe: recipe,
	})
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	mgr.Start()
	<-entered

	pauseDone := make(chan error, 1)
	go func() {
		pauseDone <- mgr.Pause(t.Context())
	}()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		mgr.mu.Lock()
		isPaused := mgr.paused
		mgr.mu.Unlock()
		if isPaused {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	close(release)
	if err := <-pauseDone; err != nil {
		t.Fatalf("Pause: %v", err)
	}
	if err := mgr.Shutdown(t.Context()); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}

	// 模拟重启恢复：活跃快照集合必须包含被暂停任务的快照，且无需再次 Refresh 即可续跑完成。
	doneCh := make(chan Summary, 1)
	restarted := NewManager(root, "", 1, Hooks{
		RefreshBookSnapshot: func(_ context.Context, _ string, _ libricore.Recipe) (string, func(), error) {
			return "", nil, apperr.New(apperr.CodeInternal, "should reuse persisted snapshot")
		},
		OnChanged: func(s Summary) {
			if s.ID == submitted.ID && s.Status == StatusCompleted {
				doneCh <- s
			}
		},
	})
	defer func() { _ = restarted.Shutdown(t.Context()) }()

	expectedSnap := filepath.Clean(filepath.Join(storage.SnapshotsDir(root), "snap-pause-keep"))
	active := restarted.ActiveBookSnapshotDirs()
	if _, ok := active[expectedSnap]; !ok {
		t.Fatalf("expected paused snapshot %q in ActiveBookSnapshotDirs, got %v", expectedSnap, active)
	}

	restarted.Start()
	select {
	case finished := <-doneCh:
		if finished.FileCount != 1 {
			t.Fatalf("expected 1 output file after restart resume, got %+v", finished)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("restarted paused book task did not complete")
	}
}

func TestOrphanDetailCleanupMissingDetailDegradationAndSecurityBounds(t *testing.T) {
	root := t.TempDir()
	orphanPath, err := storage.TaskItemPath(root, "orphan-task-1")
	if err != nil {
		t.Fatal(err)
	}
	if err := storage.WritePrivateFile(orphanPath, []byte(`{}`+"\n")); err != nil {
		t.Fatal(err)
	}

	// 1) 正常加载应清扫孤儿详情，且拒绝路径穿越 ID。
	m := NewManager(root, "", 1, Hooks{})
	if _, err := os.Stat(orphanPath); !os.IsNotExist(err) {
		t.Fatalf("expected orphan detail cleaned up on startup, err=%v", err)
	}
	for _, badID := range []string{"../escape", "a/b", ".hidden", ""} {
		if _, err := m.Get(badID); apperr.CodeOf(err) != apperr.CodeInvalidConfig {
			t.Fatalf("Get(%q) err = %v, want invalid_config", badID, err)
		}
		if err := m.Delete(badID); apperr.CodeOf(err) != apperr.CodeInvalidConfig {
			t.Fatalf("Delete(%q) err = %v, want invalid_config", badID, err)
		}
	}

	// 2) 篡改的越界 SnapshotDir 绝不能被崩溃恢复删除。
	outsideDir := filepath.Join(t.TempDir(), "keep-outside")
	if err := os.MkdirAll(outsideDir, 0o700); err != nil {
		t.Fatal(err)
	}
	tamperedSummary := Summary{
		ID:     "tampered-1",
		Kind:   KindSingle,
		Name:   "tampered",
		Status: StatusRunning,
	}
	tamperedIndex := []indexEntry{{
		Summary:     tamperedSummary,
		SnapshotDir: outsideDir,
	}}
	raw, err := json.Marshal(tamperedIndex)
	if err != nil {
		t.Fatal(err)
	}
	if err := storage.WritePrivateFile(storage.TasksIndexPath(root), raw); err != nil {
		t.Fatal(err)
	}
	recovered := NewManager(root, "", 1, Hooks{})
	if _, err := os.Stat(outsideDir); err != nil {
		t.Fatalf("outside directory must never be deleted by tampered snapshotDir: %v", err)
	}

	// 3) 单个详情文件缺失时：List 正常返回摘要，Get 与 Retry 返回明确存储错误。
	list := recovered.List()
	if len(list) != 1 || list[0].ID != "tampered-1" || list[0].Status != StatusFailed {
		t.Fatalf("expected tampered-1 visible in List as failed: %+v", list)
	}
	if _, err := recovered.Get("tampered-1"); apperr.CodeOf(err) != apperr.CodeTaskStorage {
		t.Fatalf("Get with missing detail err = %v, want CodeTaskStorage", err)
	}
	if _, err := recovered.Retry("tampered-1"); apperr.CodeOf(err) != apperr.CodeTaskStorage {
		t.Fatalf("Retry with missing detail err = %v, want CodeTaskStorage", err)
	}
}

func TestTrimFinishedHistoryDeletesDroppedDetailsAndConcurrentAccess(t *testing.T) {
	root := t.TempDir()
	// 构造 505 条已结束历史记录与对应详情文件，验证加载裁剪至 500 条并清理被裁掉的 5 个详情。
	entries := make([]indexEntry, 0, MaxFinishedHistory+5)
	for i := range MaxFinishedHistory + 5 {
		id := fmt.Sprintf("hist-%04d", i)
		item := Summary{
			ID:        id,
			Kind:      KindSingle,
			Name:      id,
			Status:    StatusCompleted,
			CreatedAt: "2026-01-01T00:00:00Z",
			UpdatedAt: "2026-01-01T00:00:00Z",
		}
		entries = append(entries, indexEntry{Summary: item})
		if err := writeTaskDetail(root, id, storedDetail{Recipe: libricore.DefaultRecipe()}); err != nil {
			t.Fatal(err)
		}
	}
	raw, err := json.Marshal(entries)
	if err != nil {
		t.Fatal(err)
	}
	if err := storage.WritePrivateFile(storage.TasksIndexPath(root), raw); err != nil {
		t.Fatal(err)
	}

	mgr := NewManager(root, "", 2, Hooks{})
	if got := len(mgr.List()); got != MaxFinishedHistory {
		t.Fatalf("expected trimmed history length %d, got %d", MaxFinishedHistory, got)
	}
	droppedPath, _ := storage.TaskItemPath(root, "hist-0000")
	if _, err := os.Stat(droppedPath); !os.IsNotExist(err) {
		t.Fatalf("expected trimmed task detail deleted, stat err=%v", err)
	}
	keptPath, _ := storage.TaskItemPath(root, fmt.Sprintf("hist-%04d", MaxFinishedHistory+4))
	if _, err := os.Stat(keptPath); err != nil {
		t.Fatalf("expected newest task detail preserved, stat err=%v", err)
	}

	// 并发 SubmitMany + List + Get + Cancel 竞态验证。
	var wg sync.WaitGroup
	errCh := make(chan error, 32)
	wg.Go(func() {
		reqs := make([]SubmitRequest, 12)
		for i := range reqs {
			reqs[i] = SubmitRequest{Kind: KindBatch, Name: fmt.Sprintf("batch-%d", i), Recipe: libricore.DefaultRecipe()}
		}
		created, subErr := mgr.SubmitMany(reqs)
		if subErr != nil {
			errCh <- subErr
			return
		}
		for _, item := range created {
			if _, cErr := mgr.Cancel(item.ID); cErr != nil {
				errCh <- cErr
				return
			}
		}
	})
	wg.Go(func() {
		for range 20 {
			items := mgr.List()
			if len(items) > 0 {
				_, _ = mgr.Get(items[0].ID)
			}
		}
	})
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatalf("concurrent task queue operation failed: %v", err)
	}
}

func TestPendingDetailFlushRecoversTransientDetailWriteFailure(t *testing.T) {
	root := t.TempDir()
	mgr := NewManager(root, "", 1, Hooks{})
	sub, err := mgr.Submit(SubmitRequest{Kind: KindSingle, Name: "transient", Recipe: libricore.DefaultRecipe()})
	if err != nil {
		t.Fatal(err)
	}

	// 模拟写详情瞬时失败后暂存 pendingDetails：Get 应优先返回待写详情，待目录恢复后 flushPendingDetails 补写落盘。
	itemPath, err := storage.TaskItemPath(root, sub.ID)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(itemPath); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(itemPath, 0o700); err != nil {
		t.Fatal(err)
	}
	pending := storedDetail{
		SourcePath: "/tmp/recovered-source.txt",
		Recipe:     libricore.DefaultRecipe(),
	}
	mgr.mu.Lock()
	mgr.pendingDetails[sub.ID] = &pending
	mgr.pendingPersist = true
	mgr.mu.Unlock()

	rec, err := mgr.Get(sub.ID)
	if err != nil || rec.SourcePath != "/tmp/recovered-source.txt" {
		t.Fatalf("Get should serve pending detail while write is blocked: rec=%+v err=%v", rec, err)
	}
	if err := mgr.flushPendingDetails(); err == nil {
		t.Fatal("expected flushPendingDetails to fail while path is blocked by directory")
	}

	// 解除目录阻断后 flushPendingDetails 成功补写并清空 pendingDetails。
	if err := os.Remove(itemPath); err != nil {
		t.Fatal(err)
	}
	if err := mgr.flushPendingDetails(); err != nil {
		t.Fatalf("flushPendingDetails after unblock: %v", err)
	}
	mgr.mu.Lock()
	remaining := len(mgr.pendingDetails)
	mgr.mu.Unlock()
	if remaining != 0 {
		t.Fatalf("expected pendingDetails drained, remaining=%d", remaining)
	}
	reloaded, err := readTaskDetail(root, sub.ID)
	if err != nil || reloaded.SourcePath != "/tmp/recovered-source.txt" {
		t.Fatalf("expected flushed detail readable from disk: reloaded=%+v err=%v", reloaded, err)
	}

	// 若待写详情对应的任务已不在记录中，flushPendingDetails 应直接丢弃且不产生孤儿详情文件。
	ghostID := "ghost-deleted-task"
	ghostDetail := storedDetail{SourcePath: "/tmp/ghost.txt", Recipe: libricore.DefaultRecipe()}
	mgr.mu.Lock()
	mgr.pendingDetails[ghostID] = &ghostDetail
	mgr.mu.Unlock()
	if err := mgr.flushPendingDetails(); err != nil {
		t.Fatalf("flushPendingDetails ghost: %v", err)
	}
	ghostPath, _ := storage.TaskItemPath(root, ghostID)
	if _, err := os.Stat(ghostPath); !os.IsNotExist(err) {
		t.Fatalf("expected deleted task pending detail not written to disk, err=%v", err)
	}

	// cleanupOrphanDetails 严禁跟随符号链接的 state/tasks/items 删除外部 JSON 文件。
	symRoot := t.TempDir()
	outsideDir := t.TempDir()
	outsideJSON := filepath.Join(outsideDir, "keep-me.json")
	if err := os.WriteFile(outsideJSON, []byte(`{"keep":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(storage.TasksDir(symRoot), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outsideDir, storage.TaskItemsDir(symRoot)); err == nil {
		cleanupOrphanDetails(symRoot, nil)
		if _, err := os.Stat(outsideJSON); err != nil {
			t.Fatalf("cleanupOrphanDetails must not follow symlinked items dir: %v", err)
		}
	}
}
