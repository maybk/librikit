//go:build !windows

package storage

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestUnixRestrictPrivateFileAndBroadPermissions(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "secret.key")
	if err := os.WriteFile(path, []byte("synthetic\n"), 0o644); err != nil {
		t.Fatalf("WriteFile: %v", err)
	}
	if !HasBroadPermissions(path) {
		t.Fatal("expected 0644 file to report broad permissions")
	}
	if err := RestrictPrivateFile(path); err != nil {
		t.Fatalf("RestrictPrivateFile: %v", err)
	}
	if HasBroadPermissions(path) {
		t.Fatal("expected tightened 0600 file not to report broad permissions")
	}

	privatePath := filepath.Join(dir, "private.json")
	if err := WritePrivateFile(privatePath, []byte(`{"ok":true}`+"\n")); err != nil {
		t.Fatalf("WritePrivateFile: %v", err)
	}
	if HasBroadPermissions(privatePath) {
		t.Fatal("expected WritePrivateFile output not to report broad permissions")
	}
	if err := RestrictPrivateFile(dir); !errors.Is(err, os.ErrInvalid) {
		t.Fatalf("RestrictPrivateFile(dir) err = %v, want os.ErrInvalid", err)
	}

	// 验证对符号链接拒绝收紧且绝不篡改目标文件权限。
	target := filepath.Join(dir, "outside.txt")
	if err := os.WriteFile(target, []byte("outside\n"), 0o644); err != nil {
		t.Fatalf("WriteFile target: %v", err)
	}
	link := filepath.Join(dir, "link.key")
	if err := os.Symlink(target, link); err != nil {
		t.Fatalf("Symlink: %v", err)
	}
	if HasBroadPermissions(link) {
		t.Fatal("expected symlink not to report broad permissions")
	}
	if err := RestrictPrivateFile(link); !errors.Is(err, os.ErrInvalid) {
		t.Fatalf("RestrictPrivateFile(symlink) err = %v, want os.ErrInvalid", err)
	}
	info, err := os.Stat(target)
	if err != nil {
		t.Fatalf("Stat target: %v", err)
	}
	if info.Mode().Perm() != 0o644 {
		t.Fatalf("symlink target permission mutated to %04o, want 0644", info.Mode().Perm())
	}

	// EnsurePrivateDir / RestrictPrivateDir 应收紧常规目录至 0700 并拒绝常规文件与符号链接。
	privDir := filepath.Join(dir, "private-dir")
	if err := os.MkdirAll(privDir, 0o755); err != nil {
		t.Fatalf("MkdirAll: %v", err)
	}
	if err := os.Chmod(privDir, 0o755); err != nil {
		t.Fatalf("Chmod dir: %v", err)
	}
	if err := EnsurePrivateDir(privDir); err != nil {
		t.Fatalf("EnsurePrivateDir: %v", err)
	}
	if dinfo, err := os.Stat(privDir); err != nil || dinfo.Mode().Perm() != 0o700 {
		t.Fatalf("private dir mode = %o (err=%v), want 0700", dinfo.Mode().Perm(), err)
	}
	if err := RestrictPrivateDir(path); !errors.Is(err, os.ErrInvalid) {
		t.Fatalf("RestrictPrivateDir(file) err = %v, want os.ErrInvalid", err)
	}
	dirLink := filepath.Join(dir, "dir-link")
	if err := os.Symlink(privDir, dirLink); err != nil {
		t.Fatalf("Symlink dir: %v", err)
	}
	if err := RestrictPrivateDir(dirLink); !errors.Is(err, os.ErrInvalid) {
		t.Fatalf("RestrictPrivateDir(symlink) err = %v, want os.ErrInvalid", err)
	}

	// MarkDataDirNoIndex 在类 Unix 平台校验常规目录且不写入多余占位标记文件，同时拒绝文件、符号链接与不存在目录。
	if err := MarkDataDirNoIndex(privDir); err != nil {
		t.Fatalf("MarkDataDirNoIndex: %v", err)
	}
	if err := MarkDataDirNoIndex(path); !errors.Is(err, os.ErrInvalid) {
		t.Fatalf("MarkDataDirNoIndex(file) err = %v, want os.ErrInvalid", err)
	}
	if err := MarkDataDirNoIndex(dirLink); !errors.Is(err, os.ErrInvalid) {
		t.Fatalf("MarkDataDirNoIndex(symlink) err = %v, want os.ErrInvalid", err)
	}
	if err := MarkDataDirNoIndex(filepath.Join(dir, "missing-dir")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("MarkDataDirNoIndex(missing) err = %v, want os.ErrNotExist", err)
	}
	entries, err := os.ReadDir(privDir)
	if err != nil {
		t.Fatalf("ReadDir(privDir): %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("MarkDataDirNoIndex must not create marker files on Unix, got %d entries", len(entries))
	}
	if err := SyncDir(privDir); err != nil {
		t.Fatalf("SyncDir(privDir): %v", err)
	}
}
