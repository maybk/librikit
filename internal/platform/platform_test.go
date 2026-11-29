package platform

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestValidateAbsPathAndOpenDirectoryGuards(t *testing.T) {
	if err := OpenDirectory(""); err == nil {
		t.Fatal("expected empty path to fail")
	}
	if err := OpenDirectory("relative/dir"); err == nil {
		t.Fatal("expected relative path to fail")
	}

	dir := t.TempDir()
	filePath := filepath.Join(dir, "sample.txt")
	if err := os.WriteFile(filePath, []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := OpenDirectory(filePath); err == nil {
		t.Fatal("expected regular file to be rejected by OpenDirectory")
	}
	if runtime.GOOS != "windows" {
		linkDir := filepath.Join(dir, "link")
		if err := os.Symlink(dir, linkDir); err != nil {
			t.Fatal(err)
		}
		if err := OpenDirectory(linkDir); err == nil {
			t.Fatal("expected symlink directory to be rejected by OpenDirectory")
		}
	}
}

func TestValidateSafeOpenTargetGuards(t *testing.T) {
	dir := t.TempDir()

	// 允许常规文本文档与普通目录。
	txtPath := filepath.Join(dir, "chapter.txt")
	if err := os.WriteFile(txtPath, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	if info, err := os.Lstat(txtPath); err != nil || validateSafeOpenTarget(txtPath, info) != nil {
		t.Fatalf("expected regular .txt file to be allowed, err=%v", err)
	}
	if info, err := os.Lstat(dir); err != nil || validateSafeOpenTarget(dir, info) != nil {
		t.Fatalf("expected regular directory to be allowed, err=%v", err)
	}

	// 拒绝可执行/脚本后缀文件。
	for _, name := range []string{"run.sh", "tool.exe", "script.bat", "launcher.command", "link.desktop"} {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := OpenPath(p); !errors.Is(err, ErrUnsafeOpenTarget) {
			t.Fatalf("OpenPath(%q) = %v, want ErrUnsafeOpenTarget", name, err)
		}
	}

	// 拒绝 macOS 应用包目录。
	appDir := filepath.Join(dir, "Demo.app")
	if err := os.Mkdir(appDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := OpenPath(appDir); !errors.Is(err, ErrUnsafeOpenTarget) {
		t.Fatalf("OpenPath(.app dir) = %v, want ErrUnsafeOpenTarget", err)
	}

	// 非 Windows 下拒绝带可执行位的文本文档与符号链接。
	if runtime.GOOS != "windows" {
		execTxt := filepath.Join(dir, "exec.txt")
		if err := os.WriteFile(execTxt, []byte("#!/bin/sh\n"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := OpenPath(execTxt); !errors.Is(err, ErrUnsafeOpenTarget) {
			t.Fatalf("OpenPath(executable .txt) = %v, want ErrUnsafeOpenTarget", err)
		}

		linkTxt := filepath.Join(dir, "alias.txt")
		if err := os.Symlink(txtPath, linkTxt); err != nil {
			t.Fatal(err)
		}
		if err := OpenPath(linkTxt); !errors.Is(err, ErrUnsafeOpenTarget) {
			t.Fatalf("OpenPath(symlink .txt) = %v, want ErrUnsafeOpenTarget", err)
		}
	}
}

func TestToFileURIEscapesSpecialCharactersSafely(t *testing.T) {
	got := toFileURI("/tmp/测试 目录/a'b,c[1]\"#?.txt")
	if !strings.HasPrefix(got, "file:///tmp/") {
		t.Fatalf("unexpected URI prefix: %q", got)
	}
	for _, raw := range []string{"'", ",", " ", "\"", "[", "]", "#", "?"} {
		if strings.Contains(got, raw) {
			t.Fatalf("file URI %q must escape %q", got, raw)
		}
	}
	if !strings.Contains(got, "%27") || !strings.Contains(got, "%2C") {
		t.Fatalf("expected quote and comma percent-encoded in %q", got)
	}
}
