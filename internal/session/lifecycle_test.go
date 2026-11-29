package session

import (
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"librikit/libricore"
)

func TestSessionTTLEvictionClosesCacheOutsideLock(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "ttl.txt")
	if err := os.WriteFile(p, []byte("第一章 启程\n正文内容。\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	now := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	mgr := NewManager(filepath.Join(dir, "cache"))
	mgr.nowFn = func() time.Time { return now }
	defer mgr.CloseAll()

	spec := libricore.RecognitionSpec{Mode: libricore.RecognitionModeAuto}
	snap, err := mgr.Open(context.Background(), p, "", spec, nil)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}

	// 推进时钟超过空闲 TTL，触发 lookup 自动淘汰并释放会话。
	now = now.Add(sessionIdleTTL + time.Second)
	if _, _, err := mgr.ReadRange(snap.ID, snap.Outline.Content, 1024); err == nil {
		t.Fatal("expected expired session to be evicted")
	}

	mgr.mu.Lock()
	remaining := len(mgr.sessions)
	mgr.mu.Unlock()
	if remaining != 0 {
		t.Fatalf("expected 0 active sessions after TTL eviction, got %d", remaining)
	}
}

func TestSessionConcurrentRecognizeAndReadRangeRaceFree(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "concurrent.txt")
	body := "第一章 启程\n　　山河远阔，长夜未央。\n\n第二章 归途\n　　星辰大海，归帆渐近。\n"
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	mgr := NewManager(filepath.Join(dir, "cache"))
	defer mgr.CloseAll()

	spec := libricore.RecognitionSpec{Mode: libricore.RecognitionModeAuto}
	snap, err := mgr.Open(context.Background(), p, "", spec, nil)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}

	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() {
			for range 5 {
				_, _ = mgr.Recognize(context.Background(), snap.ID, spec, nil)
			}
		})
	}
	for range 6 {
		wg.Go(func() {
			for range 8 {
				text, _, readErr := mgr.ReadRange(snap.ID, snap.Outline.Content, 4096)
				if readErr != nil || text == "" {
					t.Errorf("ReadRange failed during concurrent Recognize: text=%q err=%v", text, readErr)
				}
			}
		})
	}
	wg.Wait()

	// 最后再执行一次顺序 Recognize，确认状态一致且修订号持续推进。
	finalSnap, err := mgr.Recognize(context.Background(), snap.ID, spec, nil)
	if err != nil {
		t.Fatalf("final Recognize failed: %v", err)
	}
	if finalSnap.Revision <= snap.Revision {
		t.Fatalf("expected revision to advance beyond %d, got %d", snap.Revision, finalSnap.Revision)
	}
}

func TestSessionConcurrentOpenAndCloseAllRaceFree(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "race.txt")
	if err := os.WriteFile(p, []byte("第一章 启程\n正文内容。\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	mgr := NewManager(filepath.Join(dir, "cache"))
	defer mgr.CloseAll()

	spec := libricore.RecognitionSpec{Mode: libricore.RecognitionModeAuto}
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range 6 {
				snap, err := mgr.Open(context.Background(), p, "", spec, nil)
				if err == nil && snap.ID == "" {
					t.Error("expected non-empty session id")
				}
			}
		})
	}
	wg.Go(func() {
		for range 8 {
			mgr.CloseAll()
		}
	})
	wg.Wait()
}
