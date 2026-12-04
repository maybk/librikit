package storage

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestHardenExistingLayoutDoesNotPreCreateMissingDirs(t *testing.T) {
	missingRoot := filepath.Join(t.TempDir(), "not-yet-created")
	if err := HardenExistingLayout(missingRoot); err != nil {
		t.Fatalf("HardenExistingLayout(missing): %v", err)
	}
	if _, err := os.Lstat(missingRoot); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("HardenExistingLayout must not pre-create missing root, stat err=%v", err)
	}

	// 仅预建 config/ 与 tmp/，验证 HardenExistingLayout 只加固已有目录并补齐 tmp/CACHEDIR.TAG，不预建其余域。
	if err := os.MkdirAll(ConfigDir(missingRoot), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(TmpDir(missingRoot), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := HardenExistingLayout(missingRoot); err != nil {
		t.Fatalf("HardenExistingLayout(existing): %v", err)
	}
	for _, untouched := range []string{BooksDir(missingRoot), StateDir(missingRoot), LogsDir(missingRoot)} {
		if _, err := os.Lstat(untouched); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("HardenExistingLayout must not pre-create %s, stat err=%v", untouched, err)
		}
	}
	tagPath := filepath.Join(TmpDir(missingRoot), CacheDirTagFileName)
	raw, err := os.ReadFile(tagPath)
	if err != nil || !strings.HasPrefix(string(raw), cacheDirTagSignature) {
		t.Fatalf("expected CACHEDIR.TAG repaired for existing tmp/, got (%q, %v)", string(raw), err)
	}

	regularFile := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(regularFile, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := HardenExistingLayout(regularFile); !errors.Is(err, os.ErrInvalid) {
		t.Fatalf("HardenExistingLayout(regular file) = %v, want os.ErrInvalid", err)
	}
}

func TestEnsureManagedDirEnsureTmpDirAndSymlinkRejection(t *testing.T) {
	root := filepath.Join(t.TempDir(), ".librikit")
	nested := filepath.Join(PresetsDir(root), "recipes")
	if err := EnsureManagedDir(root, nested); err != nil {
		t.Fatalf("EnsureManagedDir(nested): %v", err)
	}
	if runtime.GOOS != "windows" {
		for _, dir := range []string{root, ConfigDir(root), PresetsDir(root), nested} {
			info, err := os.Lstat(dir)
			if err != nil {
				t.Fatalf("Lstat(%s): %v", dir, err)
			}
			if info.Mode().Perm() != 0o700 {
				t.Fatalf("%s perm = %#o, want 0700", dir, info.Mode().Perm())
			}
		}
	}

	// 拒绝受管根目录之外的路径，且不创建外部目录。
	outside := filepath.Join(t.TempDir(), "escape")
	if err := EnsureManagedDir(root, outside); !errors.Is(err, os.ErrInvalid) {
		t.Fatalf("EnsureManagedDir(outside) = %v, want os.ErrInvalid", err)
	}
	if _, err := os.Lstat(outside); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("EnsureManagedDir must not create outside dir, stat err=%v", err)
	}

	// EnsureTmpDir 仅接受 tmp/ 子路径并幂等写入 CACHEDIR.TAG。
	scratch := RunScratchDir(root, "run-test")
	if err := EnsureTmpDir(root, scratch); err != nil {
		t.Fatalf("EnsureTmpDir(scratch): %v", err)
	}
	if raw, err := os.ReadFile(filepath.Join(TmpDir(root), CacheDirTagFileName)); err != nil || !strings.HasPrefix(string(raw), cacheDirTagSignature) {
		t.Fatalf("EnsureTmpDir must write CACHEDIR.TAG, got (%q, %v)", string(raw), err)
	}
	if err := EnsureTmpDir(root, ConfigDir(root)); !errors.Is(err, os.ErrInvalid) {
		t.Fatalf("EnsureTmpDir(config) = %v, want os.ErrInvalid", err)
	}

	// 中间目录为符号链接时必须拒绝跟随创建。
	if runtime.GOOS != "windows" {
		symRoot := filepath.Join(t.TempDir(), "sym-root")
		escapeTarget := t.TempDir()
		if err := os.MkdirAll(symRoot, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(escapeTarget, StateDir(symRoot)); err != nil {
			t.Fatal(err)
		}
		if err := EnsureManagedDir(symRoot, TaskItemsDir(symRoot)); !errors.Is(err, os.ErrInvalid) {
			t.Fatalf("EnsureManagedDir(intermediate symlink) = %v, want os.ErrInvalid", err)
		}
		if _, err := os.Lstat(filepath.Join(escapeTarget, "tasks")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("EnsureManagedDir followed intermediate symlink, stat err=%v", err)
		}
	}
}

func TestQuarantineFileUTCCollisionAvoidanceAndNoFollow(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "index.json")
	fixedNow := time.Date(2026, 12, 4, 8, 30, 0, 0, time.UTC)

	// 不存在时返回空路径且无错误。
	if backup, err := QuarantineFile(target, "corrupt", fixedNow); err != nil || backup != "" {
		t.Fatalf("QuarantineFile(missing) = (%q, %v), want empty nil", backup, err)
	}

	// 第一次与同秒第二次隔离应自动避让重名。
	if err := os.WriteFile(target, []byte("{bad1"), 0o600); err != nil {
		t.Fatal(err)
	}
	b1, err := QuarantineFile(target, "corrupt", fixedNow)
	if err != nil {
		t.Fatalf("first QuarantineFile: %v", err)
	}
	if !strings.HasSuffix(b1, "index.json.corrupt-20261204T083000Z") {
		t.Fatalf("unexpected first backup path: %q", b1)
	}

	if err := os.WriteFile(target, []byte("{bad2"), 0o600); err != nil {
		t.Fatal(err)
	}
	b2, err := QuarantineFile(target, "corrupt", fixedNow)
	if err != nil {
		t.Fatalf("second QuarantineFile: %v", err)
	}
	if !strings.HasSuffix(b2, "index.json.corrupt-20261204T083000Z-1") {
		t.Fatalf("unexpected collision-avoided backup path: %q", b2)
	}

	// 支持自定义安全标签（如 oversize）。
	if err := os.WriteFile(target, []byte("{huge"), 0o600); err != nil {
		t.Fatal(err)
	}
	b3, err := QuarantineFile(target, "oversize", fixedNow)
	if err != nil || !strings.Contains(b3, ".oversize-20261204T083000Z") {
		t.Fatalf("QuarantineFile(oversize) = (%q, %v)", b3, err)
	}

	// 符号链接必须拒绝隔离。
	if runtime.GOOS != "windows" {
		realFile := filepath.Join(dir, "real.json")
		linkFile := filepath.Join(dir, "link.json")
		if err := os.WriteFile(realFile, []byte("ok"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(realFile, linkFile); err != nil {
			t.Fatal(err)
		}
		if _, err := QuarantineFile(linkFile, "corrupt", fixedNow); !errors.Is(err, os.ErrInvalid) {
			t.Fatalf("QuarantineFile(symlink) = %v, want os.ErrInvalid", err)
		}
	}
}
