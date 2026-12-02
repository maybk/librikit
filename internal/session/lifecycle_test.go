package session

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"librikit/internal/apperr"
	"librikit/internal/library"
	"librikit/internal/storage"
	"librikit/libricore"
	"librikit/libricore/libritest"
)

func importBookForLifecycle(t *testing.T, lib *library.Manager, dir, name string) library.BookState {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte("第一章 启程\n正文内容。\n\n第二章 归途\n尾声内容。\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	state, err := lib.ImportFile(context.Background(), p, storage.BookMetadataPatch{}, "", libricore.DefaultRecipe().Recognition, nil)
	if err != nil {
		t.Fatalf("ImportFile %s: %v", name, err)
	}
	return state
}

func TestSessionLRUAndTTLEviction(t *testing.T) {
	root := t.TempDir()
	extDir := t.TempDir()
	outDir := filepath.Join(t.TempDir(), "exports")
	lib := library.NewManager(root, "session-test")

	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	mgr := NewManager(lib, storage.RunScratchDir(root, "session-test"))
	mgr.nowFn = func() time.Time { return now }
	defer mgr.CloseAll()

	recipe := libricore.DefaultRecipe()
	recipe.Output.Location = libricore.OutputLocation{Mode: libricore.OutputLocationCustom, Path: outDir}

	// 依次预览 4 本书，LRU 容量上限应固定保持 <= 3。
	for _, fn := range []string{"a.txt", "b.txt", "c.txt", "d.txt"} {
		st := importBookForLifecycle(t, lib, extDir, fn)
		now = now.Add(time.Second)
		if _, err := mgr.PreviewPlan(context.Background(), st.Book.ID, recipe, nil, outDir); err != nil {
			t.Fatalf("PreviewPlan %s: %v", fn, err)
		}
	}
	mgr.mu.Lock()
	active := len(mgr.entries)
	mgr.mu.Unlock()
	if active != maxActiveSessions {
		t.Fatalf("expected %d LRU cached sessions, got %d", maxActiveSessions, active)
	}

	// 推进时钟超过空闲 TTL，SweepExpired 应释放全部缓存。
	now = now.Add(sessionIdleTTL + time.Second)
	if evicted := mgr.SweepExpired(); evicted != maxActiveSessions {
		t.Fatalf("expected %d evicted sessions, got %d", maxActiveSessions, evicted)
	}
}

func TestSessionConcurrentPreviewAndInvalidateRaceFree(t *testing.T) {
	root := t.TempDir()
	extDir := t.TempDir()
	outDir := filepath.Join(t.TempDir(), "exports")
	lib := library.NewManager(root, "session-test")
	mgr := NewManager(lib, storage.RunScratchDir(root, "session-test"))
	defer mgr.CloseAll()

	state := importBookForLifecycle(t, lib, extDir, "race.txt")
	recipe := libricore.DefaultRecipe()
	recipe.Output.Location = libricore.OutputLocation{Mode: libricore.OutputLocationCustom, Path: outDir}

	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range 5 {
				_, _ = mgr.PreviewPlan(context.Background(), state.Book.ID, recipe, nil, outDir)
			}
		})
	}
	wg.Go(func() {
		for range 5 {
			mgr.InvalidateBook(state.Book.ID)
		}
	})
	wg.Wait()

	finalPlan, err := mgr.PreviewPlan(context.Background(), state.Book.ID, recipe, nil, outDir)
	if err != nil || finalPlan.Plan == nil {
		t.Fatalf("final PreviewPlan failed: %+v err=%v", finalPlan, err)
	}
	mgr.CloseAll()
	libritest.AssertNoGoroutineLeak(t)
}

func TestSessionIdleTimerAutoEvictsAndStopsWhenEmpty(t *testing.T) {
	root := t.TempDir()
	extDir := t.TempDir()
	outDir := filepath.Join(t.TempDir(), "exports")
	cacheDir := storage.RunScratchDir(root, "session-test")
	lib := library.NewManager(root, "session-test")
	state := importBookForLifecycle(t, lib, extDir, "idle.txt")
	recipe := libricore.DefaultRecipe()
	recipe.Output.Location = libricore.OutputLocation{Mode: libricore.OutputLocationCustom, Path: outDir}

	synctest.Test(t, func(t *testing.T) {
		mgr := NewManager(lib, cacheDir)
		defer mgr.CloseAll()

		// PreviewOutput 会装配临时 .book.txt，随后单书空闲无需任何外部调用也应由按需定时器自动回收。
		if _, err := mgr.PreviewOutput(t.Context(), state.Book.ID, recipe, nil, outDir, 1, false, 4096); err != nil {
			t.Fatalf("PreviewOutput: %v", err)
		}
		mgr.mu.Lock()
		initialEntries := len(mgr.entries)
		hasTimer := mgr.sweepTimer != nil
		mgr.mu.Unlock()
		if initialEntries != 1 || !hasTimer {
			t.Fatalf("expected 1 cached entry with armed sweep timer, got entries=%d hasTimer=%v", initialEntries, hasTimer)
		}

		// 未达空闲 TTL 前不应提前回收。
		synctest.Sleep(sessionIdleTTL - time.Millisecond)
		mgr.mu.Lock()
		midEntries := len(mgr.entries)
		midTimer := mgr.sweepTimer != nil
		mgr.mu.Unlock()
		if midEntries != 1 || !midTimer {
			t.Fatalf("entry evicted before idle TTL: entries=%d hasTimer=%v", midEntries, midTimer)
		}

		// 到达空闲 TTL 后按需定时器确定性触发并停表。
		synctest.Sleep(time.Millisecond)
		mgr.mu.Lock()
		remaining := len(mgr.entries)
		timerAfter := mgr.sweepTimer
		mgr.mu.Unlock()
		if remaining != 0 || timerAfter != nil {
			t.Fatalf("expected idle session evicted and timer stopped, got remaining=%d timer=%v", remaining, timerAfter)
		}
		// 验证缓存目录下的临时装配文件已随会话关闭被清理。
		matches, err := filepath.Glob(filepath.Join(cacheDir, "*.book.txt"))
		if err != nil {
			t.Fatal(err)
		}
		if len(matches) != 0 {
			t.Fatalf("expected assembled .book.txt cleaned on idle eviction, found %v", matches)
		}
	})
}

func TestSessionIdleSweepSkipsInUseEntry(t *testing.T) {
	root := t.TempDir()
	lib := library.NewManager(root, "session-test")

	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	mgr := NewManager(lib, storage.RunScratchDir(root, "session-test"))
	mgr.nowFn = func() time.Time { return now }
	defer mgr.CloseAll()

	entry := mgr.acquireEntry("book-in-flight")
	now = now.Add(sessionIdleTTL + time.Minute)
	if evicted := mgr.SweepExpired(); evicted != 0 {
		t.Fatalf("in-use entry must not be evicted, got %d", evicted)
	}

	mgr.releaseEntry(entry)
	now = now.Add(sessionIdleTTL + time.Second)
	if evicted := mgr.SweepExpired(); evicted != 1 {
		t.Fatalf("released idle entry should be evicted, got %d", evicted)
	}
}

func TestSessionSearchBookConcurrentAndNoLeak(t *testing.T) {
	root := t.TempDir()
	extDir := t.TempDir()
	lib := library.NewManager(root, "session-test")
	state := importBookForLifecycle(t, lib, extDir, "search.txt")
	mgr := NewManager(lib, storage.RunScratchDir(root, "session-test"))

	var wg sync.WaitGroup
	for i := range 6 {
		wg.Go(func() {
			for range 8 {
				req := library.BookSearchRequest{Query: "正文"}
				if i%2 == 1 {
					req.ChapterID = state.Outline.Chapters[0].ID
				}
				res, err := mgr.SearchBook(t.Context(), state.Book.ID, req)
				if err != nil {
					if apperr.CodeOf(err) != apperr.CodeCanceled {
						t.Errorf("SearchBook unexpected err: %v", err)
					}
					continue
				}
				if res.TotalMatches == 0 {
					t.Errorf("SearchBook returned 0 matches for existing text")
				}
			}
		})
	}
	wg.Wait()

	finalRes, err := mgr.SearchBook(t.Context(), state.Book.ID, library.BookSearchRequest{Query: "正文"})
	if err != nil || finalRes.TotalMatches == 0 {
		t.Fatalf("final SearchBook = (%+v, %v)", finalRes, err)
	}

	mgr.CloseAll()
	libritest.AssertNoGoroutineLeak(t)
}
