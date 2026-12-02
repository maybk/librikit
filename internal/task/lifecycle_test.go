package task

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"testing/synctest"
	"time"

	"librikit/libricore"
	"librikit/libricore/libritest"
)

func TestShutdownCanBeRetriedAfterDeadline(t *testing.T) {
	root := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		manager := NewManager(root, "", 1, Hooks{})
		manager.Start()
		release := make(chan struct{})
		manager.wg.Go(func() { <-release })

		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		if err := manager.Shutdown(ctx); !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("Shutdown with blocked worker = %v", err)
		}
		close(release)
		if err := manager.Shutdown(t.Context()); err != nil {
			t.Fatalf("Shutdown after worker exits: %v", err)
		}
	})
}

func TestPersistenceRetryWaitEndsOnTimerOrShutdown(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const retryDelay = time.Second

		timer := make(chan struct{})
		manager := &Manager{stop: make(chan struct{})}
		go func() {
			manager.waitForPersistence(retryDelay)
			close(timer)
		}()
		synctest.Sleep(retryDelay - time.Millisecond)
		select {
		case <-timer:
			t.Fatal("persistence retried before the delay")
		default:
		}
		synctest.Sleep(time.Millisecond)
		select {
		case <-timer:
		default:
			t.Fatal("persistence retry did not wake after its delay")
		}

		if got := nextPersistRetryDelay(retryDelay); got != 2*time.Second {
			t.Fatalf("nextPersistRetryDelay(1s) = %v, want 2s", got)
		}
		if got := nextPersistRetryDelay(maxPersistRetryDelay); got != maxPersistRetryDelay {
			t.Fatalf("nextPersistRetryDelay(max) = %v, want %v", got, maxPersistRetryDelay)
		}

		start := time.Now()
		stopping := make(chan struct{})
		go func() {
			manager.waitForPersistence(maxPersistRetryDelay)
			close(stopping)
		}()
		synctest.Wait()
		close(manager.stop)
		<-stopping
		if elapsed := time.Since(start); elapsed != 0 {
			t.Fatalf("shutdown waited for the retry timer: %v", elapsed)
		}
	})
}

func TestStartCreatesOnlyOneDispatcher(t *testing.T) {
	root := t.TempDir()
	synctest.Test(t, func(t *testing.T) {
		firstStarted := make(chan struct{})
		secondStarted := make(chan struct{})
		releaseFirst := make(chan struct{})
		manager := NewManager(root, "", 2, Hooks{
			OnChanged: func(rec Summary) {
				if rec.Status != StatusRunning {
					return
				}
				if rec.Name == "first" {
					close(firstStarted)
					<-releaseFirst
				} else {
					close(secondStarted)
				}
			},
		})
		defer func() {
			close(releaseFirst)
			if err := manager.Shutdown(t.Context()); err != nil {
				t.Errorf("Shutdown: %v", err)
			}
		}()

		if _, err := manager.SubmitMany([]SubmitRequest{{Name: "first"}, {Name: "second"}}); err != nil {
			t.Fatal(err)
		}
		manager.Start()
		manager.Start()
		<-firstStarted
		synctest.Wait()
		select {
		case <-secondStarted:
			t.Fatal("second dispatcher overtook the first running notification")
		default:
		}
	})
}

func TestManagerShutdownLeavesNoLeakedGoroutines(t *testing.T) {
	root := t.TempDir()
	srcPath := filepath.Join(t.TempDir(), "sample.txt")
	outDir := filepath.Join(t.TempDir(), "out")
	if err := os.WriteFile(srcPath, []byte("第一章 启程\n正文内容。\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	completed := make(chan struct{}, 1)
	manager := NewManager(root, "", 2, Hooks{
		OnChanged: func(rec Summary) {
			if rec.Status == StatusCompleted {
				select {
				case completed <- struct{}{}:
				default:
				}
			}
		},
	})
	manager.Start()
	t.Cleanup(func() {
		_ = manager.Shutdown(context.Background())
	})

	recipe := libricore.DefaultRecipe()
	recipe.Output.Location = libricore.OutputLocation{Mode: libricore.OutputLocationCustom, Path: outDir}
	if _, err := manager.Submit(SubmitRequest{
		Kind:       KindSingle,
		Name:       "leak-check",
		SourcePath: srcPath,
		Recipe:     recipe,
	}); err != nil {
		t.Fatalf("Submit: %v", err)
	}

	select {
	case <-completed:
	case <-time.After(5 * time.Second):
		t.Fatal("task did not complete in time")
	}

	if err := manager.Shutdown(t.Context()); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	libritest.AssertNoGoroutineLeak(t)
}
