package storage

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestIsWithinDirBoundariesAndCaseRules(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, ".librikit")
	sibling := filepath.Join(base, ".librikit-exports")
	nestedMissing := filepath.Join(root, "config", "presets", "new.json")
	outsideMissing := filepath.Join(sibling, "book.txt")

	cases := []struct {
		name   string
		target string
		want   bool
	}{
		{name: "root itself", target: root, want: true},
		{name: "nested missing under root", target: nestedMissing, want: true},
		{name: "sibling prefix outside root", target: sibling, want: false},
		{name: "nested under sibling prefix", target: outsideMissing, want: false},
		{name: "traversal back into root", target: filepath.Join(sibling, "..", ".librikit", "state", "tasks"), want: true},
		{name: "traversal escaping root", target: filepath.Join(root, "books", "..", "..", "outside.txt"), want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := IsWithinDir(root, tc.target)
			if err != nil {
				t.Fatalf("IsWithinDir(%q, %q) err = %v", root, tc.target, err)
			}
			if got != tc.want {
				t.Fatalf("IsWithinDir(%q, %q) = %v, want %v", root, tc.target, got, tc.want)
			}
		})
	}

	// 验证大小写折叠策略：macOS / Windows 不区分大小写，Linux 精确匹配。
	if !isWithinNormalizedDir("/Users/alice/.librikit", "/Users/alice/.LIBRIKIT/config/settings.json", true) {
		t.Fatal("expected case-insensitive match to detect managed path")
	}
	if isWithinNormalizedDir("/home/alice/.librikit", "/home/alice/.LIBRIKIT/config/settings.json", false) {
		t.Fatal("expected case-sensitive match to distinguish case on Linux")
	}
	if isWithinNormalizedDir(`C:\Users\Alice\.librikit`, `D:\Users\Alice\.librikit\books`, true) {
		t.Fatal("different volumes must never match")
	}
}

func TestIsWithinDirResolvesExistingAndDanglingSymlinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation requires elevated privileges on Windows")
	}

	base := t.TempDir()
	root := filepath.Join(base, ".librikit")
	configDir := ConfigDir(root)
	if err := os.MkdirAll(configDir, 0o700); err != nil {
		t.Fatal(err)
	}

	// 1. 已存在目标的符号链接指向受管目录内。
	existingLink := filepath.Join(base, "link-to-config")
	if err := os.Symlink(configDir, existingLink); err != nil {
		t.Fatal(err)
	}
	if inside, err := IsWithinDir(root, filepath.Join(existingLink, "future.txt")); err != nil || !inside {
		t.Fatalf("expected symlink into existing managed dir to be detected: inside=%v err=%v", inside, err)
	}

	// 2. 悬空符号链接指向受管目录内尚未创建的子目录。
	danglingTarget := filepath.Join(root, "future-domain", "sub")
	danglingLink := filepath.Join(base, "dangling-to-managed")
	if err := os.Symlink(danglingTarget, danglingLink); err != nil {
		t.Fatal(err)
	}
	if inside, err := IsWithinDir(root, filepath.Join(danglingLink, "export.txt")); err != nil || !inside {
		t.Fatalf("expected dangling symlink into managed dir to be detected: inside=%v err=%v", inside, err)
	}

	// 3. 符号链接环应返回错误而非死循环。
	loopA := filepath.Join(base, "loop-a")
	loopB := filepath.Join(base, "loop-b")
	if err := os.Symlink(loopB, loopA); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(loopA, loopB); err != nil {
		t.Fatal(err)
	}
	if _, err := IsWithinDir(root, filepath.Join(loopA, "file.txt")); err == nil {
		t.Fatal("expected symlink loop to return error")
	}
}
