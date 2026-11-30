package session

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"librikit/internal/library"
	"librikit/internal/storage"
	"librikit/libricore"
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
	lib := library.NewManager(root)

	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	mgr := NewManager(lib, storage.CacheDir(root))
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
	lib := library.NewManager(root)
	mgr := NewManager(lib, storage.CacheDir(root))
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
}
