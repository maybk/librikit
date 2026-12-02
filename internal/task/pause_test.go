package task

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"librikit/internal/apperr"
	"librikit/libricore"
	"librikit/libricore/outline/builtin"
)

func TestPauseRequeuesRunningTasksBlocksSubmitAndResumes(t *testing.T) {
	root := t.TempDir()
	srcDir := filepath.Join(root, "src")
	outDir := filepath.Join(root, "out")
	if err := os.MkdirAll(srcDir, 0o700); err != nil {
		t.Fatal(err)
	}
	bookPath := filepath.Join(srcDir, "demo.txt")
	if err := os.WriteFile(bookPath, []byte("第一章 开始\n这是一段正文内容。\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	var attempts atomic.Int32
	firstEntered := make(chan struct{})
	releaseFirst := make(chan struct{})
	completedCh := make(chan Summary, 2)

	mgr := NewManager(root, "", 1, Hooks{
		ResolveRecipe: func(r libricore.Recipe) (libricore.Recipe, []builtin.RuleDef, error) {
			if attempts.Add(1) == 1 {
				close(firstEntered)
				<-releaseFirst
			}
			return r, nil, nil
		},
		OnChanged: func(rec Summary) {
			if rec.Status == StatusCompleted {
				completedCh <- rec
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
	recipe.Split = libricore.SplitSpec{Mode: libricore.SplitModeNone}
	recipe.Output.Location = libricore.OutputLocation{Mode: libricore.OutputLocationCustom, Path: outDir}

	submitted, err := mgr.Submit(SubmitRequest{
		Kind:       KindSingle,
		Name:       "demo",
		SourcePath: bookPath,
		Recipe:     recipe,
	})
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}

	select {
	case <-firstEntered:
	case <-time.After(3 * time.Second):
		t.Fatal("first worker did not start in time")
	}

	// 在 worker 阻塞期间发起 Pause，再放行让其观察到 ctx.Canceled。
	pauseDone := make(chan error, 1)
	go func() {
		pauseCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		pauseDone <- mgr.Pause(pauseCtx)
	}()

	// 等待 Pause 取消运行上下文并置 paused 标志后再放行 resolver。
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
	close(releaseFirst)

	if err := <-pauseDone; err != nil {
		t.Fatalf("Pause failed: %v", err)
	}

	// 暂停期间新任务提交应被拒绝并返回 busy。
	if _, err := mgr.Submit(SubmitRequest{Kind: KindSingle, Name: "blocked", SourcePath: bookPath, Recipe: recipe}); apperr.CodeOf(err) != apperr.CodeBusy {
		t.Fatalf("Submit while paused = %v, want busy", err)
	}

	// 原任务应已安全回退为 queued（而非 cancelled 或 failed），且已落盘等待恢复。
	got, err := mgr.Get(submitted.ID)
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if got.Status != StatusQueued {
		t.Fatalf("paused task status = %q, want %q (record=%+v)", got.Status, StatusQueued, got)
	}

	// 恢复后自动续跑完成。
	mgr.Resume()
	select {
	case rec := <-completedCh:
		if rec.ID != submitted.ID || rec.Status != StatusCompleted {
			t.Fatalf("unexpected completed record: %+v", rec)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("resumed task did not complete in time")
	}
}

func TestPausePersistsQueuedAcrossRestartAndRespectsUserCancel(t *testing.T) {
	root := t.TempDir()
	srcDir := filepath.Join(root, "src")
	outDir := filepath.Join(root, "out")
	if err := os.MkdirAll(srcDir, 0o700); err != nil {
		t.Fatal(err)
	}
	bookPath := filepath.Join(srcDir, "restart.txt")
	if err := os.WriteFile(bookPath, []byte("第一章 启程\n正文内容。\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	entered := make(chan struct{})
	release := make(chan struct{})
	mgr := NewManager(root, "", 1, Hooks{
		ResolveRecipe: func(r libricore.Recipe) (libricore.Recipe, []builtin.RuleDef, error) {
			close(entered)
			<-release
			return r, nil, nil
		},
	})
	mgr.Start()

	recipe := libricore.DefaultRecipe()
	recipe.Split = libricore.SplitSpec{Mode: libricore.SplitModeNone}
	recipe.Output.Location = libricore.OutputLocation{Mode: libricore.OutputLocationCustom, Path: outDir}

	taskA, err := mgr.Submit(SubmitRequest{Kind: KindSingle, Name: "a", SourcePath: bookPath, Recipe: recipe})
	if err != nil {
		t.Fatal(err)
	}
	taskB, err := mgr.Submit(SubmitRequest{Kind: KindSingle, Name: "b", SourcePath: bookPath, Recipe: recipe})
	if err != nil {
		t.Fatal(err)
	}
	<-entered

	// 用户先主动取消正在运行的 taskA，随后再进入更新暂停。
	if _, err := mgr.Cancel(taskA.ID); err != nil {
		t.Fatalf("Cancel(taskA): %v", err)
	}

	pauseDone := make(chan error, 1)
	go func() {
		pauseDone <- mgr.Pause(context.Background())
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

	// 模拟更新重启前的关闭：不调用 Resume，直接 Shutdown。
	if err := mgr.Shutdown(context.Background()); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}

	// 新进程恢复队列：用户取消的 taskA 必须保持 cancelled，未开始的 taskB 自动续跑完成。
	doneB := make(chan Summary, 1)
	restarted := NewManager(root, "", 1, Hooks{
		OnChanged: func(rec Summary) {
			if rec.ID == taskB.ID && rec.Status == StatusCompleted {
				doneB <- rec
			}
		},
	})
	restarted.Start()
	defer func() { _ = restarted.Shutdown(context.Background()) }()

	recA, err := restarted.Get(taskA.ID)
	if err != nil || recA.Status != StatusCancelled {
		t.Fatalf("user-cancelled taskA after restart = (%+v, %v), want cancelled", recA, err)
	}
	select {
	case recB := <-doneB:
		if recB.Status != StatusCompleted {
			t.Fatalf("unexpected taskB record: %+v", recB)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("queued taskB did not auto-resume after restart")
	}
}

func TestPauseTimeoutResumesQueue(t *testing.T) {
	root := t.TempDir()
	mgr := NewManager(root, "", 1, Hooks{})
	mgr.mu.Lock()
	mgr.running["stuck"] = func() {}
	mgr.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := mgr.Pause(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Pause timeout err = %v, want DeadlineExceeded", err)
	}
	mgr.mu.Lock()
	stillPaused := mgr.paused
	delete(mgr.running, "stuck")
	mgr.mu.Unlock()
	if stillPaused {
		t.Fatal("Pause timeout must release paused flag")
	}
}
