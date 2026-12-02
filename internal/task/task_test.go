package task_test

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"librikit/internal/apperr"
	"librikit/internal/storage"
	"librikit/internal/task"
	"librikit/libricore"
	"librikit/libricore/pipeline"
)

func TestTaskBatch50FilesFaultIsolationAndRetry(t *testing.T) {
	rootDir := t.TempDir()
	srcDir := filepath.Join(rootDir, "src")
	outDir := filepath.Join(rootDir, "out")
	if err := os.MkdirAll(srcDir, 0o700); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	terminal := make(map[string]task.Status)
	doneCh := make(chan struct{}, 1)

	mgr := task.NewManager(rootDir, "", 3, task.Hooks{
		OnChanged: func(rec task.Summary) {
			if rec.Status.IsTerminal() {
				mu.Lock()
				terminal[rec.ID] = rec.Status
				count := len(terminal)
				mu.Unlock()
				if count == 50 {
					select {
					case doneCh <- struct{}{}:
					default:
					}
				}
			}
		},
	})
	mgr.Start()
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = mgr.Shutdown(ctx)
	}()

	reqs := make([]task.SubmitRequest, 0, 50)
	for i := range 50 {
		p := filepath.Join(srcDir, fmt.Sprintf("book_%02d.txt", i+1))
		if i != 10 {
			content := fmt.Sprintf("第一章 启程\n　　第 %d 本测试书正文内容。\n", i+1)
			if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		// 第 11 个故意不创建文件，验证单文件失败不影响其他 49 个。
		rec := libricore.DefaultRecipe()
		rec.Output.Location = libricore.OutputLocation{Mode: libricore.OutputLocationCustom, Path: outDir}
		reqs = append(reqs, task.SubmitRequest{
			Kind:       task.KindBatch,
			BatchID:    "batch-50",
			Name:       fmt.Sprintf("book_%02d", i+1),
			SourcePath: p,
			Recipe:     rec,
		})
	}

	submitted, err := mgr.SubmitMany(reqs)
	if err != nil || len(submitted) != 50 {
		t.Fatalf("SubmitMany failed: len=%d err=%v", len(submitted), err)
	}

	select {
	case <-doneCh:
	case <-time.After(15 * time.Second):
		t.Fatalf("batch 50 files timed out; completed=%d", len(terminal))
	}

	var okCnt, failCnt int
	var failedID string
	for _, item := range mgr.List() {
		switch item.Status {
		case task.StatusCompleted:
			okCnt++
		case task.StatusFailed:
			failCnt++
			failedID = item.ID
		}
	}
	if okCnt != 49 || failCnt != 1 {
		t.Fatalf("expected 49 completed + 1 failed, got ok=%d fail=%d", okCnt, failCnt)
	}

	// 补齐缺失源文件后重试失败任务 -> attempt=2 且成功完成。
	missingPath := filepath.Join(srcDir, "book_11.txt")
	if err := os.WriteFile(missingPath, []byte("第一章 补齐\n　　重试成功。\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	retried, err := mgr.Retry(failedID)
	if err != nil || retried.Attempt != 2 {
		t.Fatalf("Retry failed: %+v err=%v", retried, err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		cur, _ := mgr.Get(failedID)
		if cur.Status == task.StatusCompleted {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("retried task did not complete in time")
}

func TestTaskStartupRecoveryMarksRunningAsInterrupted(t *testing.T) {
	rootDir := t.TempDir()
	// 预置一条崩溃遗留的 running 记录到 state/tasks/index.json 与 items/t-crashed.json。
	seed := []task.Summary{{
		ID:           "t-crashed",
		Kind:         task.KindSingle,
		Name:         "crashed-book",
		Status:       task.StatusRunning,
		Revision:     2,
		Attempt:      1,
		OutputFormat: string(libricore.DefaultRecipe().Output.Format),
		SplitMode:    string(libricore.DefaultRecipe().Split.Mode),
	}}
	raw, err := json.Marshal(seed)
	if err != nil {
		t.Fatal(err)
	}
	if err := storage.WritePrivateFile(storage.TasksIndexPath(rootDir), raw); err != nil {
		t.Fatal(err)
	}
	detailRaw, err := json.Marshal(map[string]any{"recipe": libricore.DefaultRecipe()})
	if err != nil {
		t.Fatal(err)
	}
	itemPath, err := storage.TaskItemPath(rootDir, "t-crashed")
	if err != nil {
		t.Fatal(err)
	}
	if err := storage.WritePrivateFile(itemPath, detailRaw); err != nil {
		t.Fatal(err)
	}

	mgr := task.NewManager(rootDir, "", 2, task.Hooks{})
	rec, err := mgr.Get("t-crashed")
	if err != nil {
		t.Fatalf("Get recovered task failed: %v", err)
	}
	if rec.Status != task.StatusFailed || rec.ErrorCode != string(apperr.CodeTaskInterrupted) || rec.Revision != 3 {
		t.Fatalf("unexpected recovered task state: %+v", rec)
	}
}

func TestTaskExecutesWithManualSplitsEndToEnd(t *testing.T) {
	rootDir := t.TempDir()
	srcPath := filepath.Join(rootDir, "book.txt")
	outDir := filepath.Join(rootDir, "out")
	body := "第一章 启程\n第一段正文。\n手工标题 第二部分\n第二段正文。\n"
	if err := os.WriteFile(srcPath, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	doneCh := make(chan task.Summary, 1)
	mgr := task.NewManager(rootDir, "", 1, task.Hooks{
		OnChanged: func(rec task.Summary) {
			if rec.Status.IsTerminal() {
				select {
				case doneCh <- rec:
				default:
				}
			}
		},
	})
	mgr.Start()
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = mgr.Shutdown(ctx)
	}()

	recipe := libricore.DefaultRecipe()
	recipe.Split = libricore.SplitSpec{Mode: libricore.SplitModePerChapter, Level: libricore.LevelChapter}
	recipe.Output.Location = libricore.OutputLocation{Mode: libricore.OutputLocationCustom, Path: outDir}

	submitted, err := mgr.Submit(task.SubmitRequest{
		Kind:       task.KindSingle,
		Name:       "book",
		SourcePath: srcPath,
		Recipe:     recipe,
		ManualSplits: []libricore.ManualSplit{
			{Line: 2, Title: "第二部分", Level: libricore.LevelChapter},
		},
	})
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}

	select {
	case finished := <-doneCh:
		if finished.ID != submitted.ID || finished.Status != task.StatusCompleted || finished.FileCount != 2 {
			t.Fatalf("unexpected terminal task: %+v", finished)
		}
		detail, err := mgr.Get(finished.ID)
		if err != nil || len(detail.Files) != 2 {
			t.Fatalf("expected 2 split chapter files honoring manual split, got %d (err=%v): %+v", len(detail.Files), err, detail.Files)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("manual split task timed out")
	}
}

func TestTaskManagedBookSnapshotExecutionAndCleanup(t *testing.T) {
	rootDir := t.TempDir()
	outDir := filepath.Join(rootDir, "out")
	snapDir := filepath.Join(storage.SnapshotsDir(rootDir), "snap-1")
	if err := os.MkdirAll(snapDir, 0o700); err != nil {
		t.Fatal(err)
	}
	chBodyPath := filepath.Join(snapDir, "ch-1.txt")
	if err := os.WriteFile(chBodyPath, []byte("受管书籍快照正文。\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := task.WriteBookSnapshot(snapDir, pipeline.ChaptersInput{
		Name:   "星海样本",
		Format: libricore.FormatTXT,
		Style:  libricore.StyleFlat,
		Chapters: []pipeline.ChapterInput{
			{
				ID:           "ch-1",
				Kind:         libricore.NodeHeading,
				Title:        libricore.Title{Display: "第一章 启程", Raw: "第一章 启程"},
				Level:        libricore.LevelChapter,
				HasTitleLine: true,
				HeadingLine:  "第一章 启程",
				BodyPath:     chBodyPath,
			},
		},
		OutputBaseDir: outDir,
	}); err != nil {
		t.Fatalf("WriteBookSnapshot: %v", err)
	}

	doneCh := make(chan task.Summary, 1)
	mgr := task.NewManager(rootDir, "", 1, task.Hooks{
		OnChanged: func(rec task.Summary) {
			if rec.Status.IsTerminal() {
				select {
				case doneCh <- rec:
				default:
				}
			}
		},
	})
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = mgr.Shutdown(ctx)
	}()

	recipe := libricore.DefaultRecipe()
	recipe.Output.Location = libricore.OutputLocation{Mode: libricore.OutputLocationCustom, Path: outDir}
	const bookID = "01944000-0000-7000-8000-000000000001"

	submitted, err := mgr.Submit(task.SubmitRequest{
		Kind:   task.KindSingle,
		BookID: bookID,
		Name:   "星海样本",
		Recipe: recipe,
		Execution: &task.ExecutionSnapshot{
			BookSnapshotDir: snapDir,
		},
	})
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	if !mgr.HasActiveTasksForBook(bookID) || mgr.ActiveTaskCountForBook(bookID) != 1 {
		t.Fatalf("expected active task for book %s while queued", bookID)
	}

	mgr.Start()
	select {
	case finished := <-doneCh:
		if finished.ID != submitted.ID || finished.Status != task.StatusCompleted {
			t.Fatalf("unexpected terminal book task: %+v", finished)
		}
		if mgr.HasActiveTasksForBook(bookID) {
			t.Fatalf("expected no active task after completion")
		}
		if _, err := os.Stat(snapDir); !os.IsNotExist(err) {
			t.Fatalf("expected snapshot dir cleaned up after terminal completion, stat err=%v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("managed book export task timed out")
	}
}
