package storage

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestCopyFileContextAndHash(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.txt")
	dst := filepath.Join(dir, "sub", "dst.txt")
	payload := []byte("第一章 启程\nhello librikit\n")
	if err := os.WriteFile(src, payload, 0o600); err != nil {
		t.Fatal(err)
	}

	hash, size, err := CopyFileContext(context.Background(), src, dst, 0o600)
	if err != nil {
		t.Fatalf("CopyFileContext: %v", err)
	}
	if size != int64(len(payload)) || hash != SHA256Hex(payload) {
		t.Fatalf("CopyFileContext = (%q, %d), want (%q, %d)", hash, size, SHA256Hex(payload), len(payload))
	}
	gotHash, gotSize, err := FileSHA256AndSize(dst)
	if err != nil || gotHash != hash || gotSize != size {
		t.Fatalf("FileSHA256AndSize = (%q, %d, %v), want (%q, %d, nil)", gotHash, gotSize, err, hash, size)
	}

	// 取消上下文应中止复制并不遗留目标文件。
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	canceledDst := filepath.Join(dir, "canceled.txt")
	if _, _, err := CopyFileContext(canceledCtx, src, canceledDst, 0o600); err == nil {
		t.Fatal("expected error for canceled context")
	}
	if _, statErr := os.Stat(canceledDst); !os.IsNotExist(statErr) {
		t.Fatalf("expected no target left after cancel, err = %v", statErr)
	}
}

func TestOutputDirsStore(t *testing.T) {
	root := t.TempDir()
	store := NewOutputDirsStore(root)
	if got := store.List(); len(got) != 0 {
		t.Fatalf("expected empty list, got %v", got)
	}
	d1 := filepath.Join(root, "out-a")
	d2 := filepath.Join(root, "out-b")
	if err := store.Record(d1); err != nil {
		t.Fatal(err)
	}
	if err := store.Record(d2); err != nil {
		t.Fatal(err)
	}
	if err := store.Record(d1); err != nil {
		t.Fatal(err)
	}
	got := store.List()
	if len(got) != 2 || got[0] != d1 || got[1] != d2 {
		t.Fatalf("List() = %v, want [%s %s]", got, d1, d2)
	}
}
