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

	// 取消上下文应中止复制与流式哈希计算，且不遗留目标文件。
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	canceledDst := filepath.Join(dir, "canceled.txt")
	if _, _, err := CopyFileContext(canceledCtx, src, canceledDst, 0o600); err == nil {
		t.Fatal("expected error for canceled context")
	}
	if _, statErr := os.Stat(canceledDst); !os.IsNotExist(statErr) {
		t.Fatalf("expected no target left after cancel, err = %v", statErr)
	}
	if _, _, err := FileSHA256AndSizeContext(canceledCtx, src); err == nil {
		t.Fatal("expected error for canceled FileSHA256AndSizeContext")
	}

	stagedDst := filepath.Join(dir, "staged.txt")
	if err := LinkOrCopyStagedContext(context.Background(), src, stagedDst, 0o600); err != nil {
		t.Fatalf("LinkOrCopyStagedContext: %v", err)
	}
	stagedHash, stagedSize, err := FileSHA256AndSize(stagedDst)
	if err != nil || stagedHash != hash || stagedSize != size {
		t.Fatalf("staged file = (%q, %d, %v), want (%q, %d, nil)", stagedHash, stagedSize, err, hash, size)
	}

	// 验证跨卷回退路径 copyFileStagedNoHash（含多块 >4 MiB 拷贝）内容逐字节一致。
	largeSrc := filepath.Join(dir, "large.bin")
	largePayload := make([]byte, kernelCopyChunkSizeBytes+4096)
	for i := range largePayload {
		largePayload[i] = byte((i*31 + 7) & 0xFF)
	}
	if err := os.WriteFile(largeSrc, largePayload, 0o600); err != nil {
		t.Fatal(err)
	}
	largeDst := filepath.Join(dir, "large-copy.bin")
	if err := copyFileStagedNoHash(context.Background(), largeSrc, largeDst, 0o600); err != nil {
		t.Fatalf("copyFileStagedNoHash: %v", err)
	}
	gotLargeHash, gotLargeSize, err := FileSHA256AndSize(largeDst)
	if err != nil || gotLargeSize != int64(len(largePayload)) || gotLargeHash != SHA256Hex(largePayload) {
		t.Fatalf("copyFileStagedNoHash mismatch: size=%d hash=%q err=%v", gotLargeSize, gotLargeHash, err)
	}

	// 验证 RenameWithRetry 与 RemoveAllWithRetry 基本路径。
	renamedDst := filepath.Join(dir, "large-renamed.bin")
	if err := RenameWithRetry(largeDst, renamedDst); err != nil {
		t.Fatalf("RenameWithRetry: %v", err)
	}
	if _, err := os.Stat(renamedDst); err != nil {
		t.Fatalf("expected renamed file: %v", err)
	}
	if err := RemoveAllWithRetry(filepath.Join(dir, "sub")); err != nil {
		t.Fatalf("RemoveAllWithRetry: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "sub")); !os.IsNotExist(err) {
		t.Fatalf("expected sub dir removed, err=%v", err)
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
