package service

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"librikit/internal/apperr"
	"librikit/internal/preset"
	"librikit/internal/settings"
	"librikit/internal/storage"
	"librikit/libricore"
	"librikit/libricore/merge"
)

func TestExternalPathGuardBlocksAllManagedDomainsAndAllowsSiblingPrefix(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, ".librikit")
	siblingDir := filepath.Join(base, ".librikit-exports")
	if err := os.MkdirAll(siblingDir, 0o700); err != nil {
		t.Fatal(err)
	}
	externalBook := filepath.Join(siblingDir, "novel.txt")
	if err := os.WriteFile(externalBook, []byte("第一章 边界\n正文内容。\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	svc := New(root, "0.1.0", settings.NewStore(root))
	svc.Bootstrap(t.Context())
	defer func() { _ = svc.Shutdown(t.Context()) }()

	// 兄弟前缀目录（.librikit-exports）不得被误拦，应可正常导入、设置默认输出与扫描。
	imported, err := svc.ImportBook(t.Context(), externalBook, storage.BookMetadataPatch{}, "")
	if err != nil {
		t.Fatalf("ImportBook from sibling prefix should succeed, got %v", err)
	}
	if _, err := svc.UpdateSettings(settings.Patch{
		DefaultOutput: &settings.DefaultOutput{Mode: settings.OutputModeCustom, Path: siblingDir},
	}); err != nil {
		t.Fatalf("UpdateSettings with sibling prefix should succeed, got %v", err)
	}
	if scanned, err := svc.ScanMergeFiles(t.Context(), []string{externalBook}); err != nil || len(scanned) != 1 {
		t.Fatalf("ScanMergeFiles from sibling prefix = (%d, %v), want 1 nil", len(scanned), err)
	}

	// 受管根目录及全部五域子路径一律拦截外部读写配置与导入。
	blockedDirs := []string{
		root,
		storage.ConfigDir(root),
		storage.BooksDir(root),
		storage.StateDir(root),
		storage.TmpDir(root),
		storage.LogsDir(root),
	}
	for _, blocked := range blockedDirs {
		if _, err := svc.UpdateSettings(settings.Patch{
			DefaultOutput: &settings.DefaultOutput{Mode: settings.OutputModeCustom, Path: blocked},
		}); apperr.ReasonOf(err) != apperr.ReasonPathInsideDataDir {
			t.Fatalf("UpdateSettings(%q) err = %v, want %s", blocked, err, apperr.ReasonPathInsideDataDir)
		}

		recipe := libricore.DefaultRecipe()
		recipe.Output.Location = libricore.OutputLocation{Mode: libricore.OutputLocationCustom, Path: blocked}
		if err := svc.SaveBookRecipe(imported.Book.ID, recipe); apperr.ReasonOf(err) != apperr.ReasonPathInsideDataDir {
			t.Fatalf("SaveBookRecipe(%q) err = %v, want %s", blocked, err, apperr.ReasonPathInsideDataDir)
		}
		if _, err := svc.SavePreset(preset.Item{
			Kind:   preset.KindRecipe,
			Name:   "unsafe-recipe",
			Output: &recipe.Output,
		}); apperr.ReasonOf(err) != apperr.ReasonPathInsideDataDir {
			t.Fatalf("SavePreset(%q) err = %v, want %s", blocked, err, apperr.ReasonPathInsideDataDir)
		}

		insideFile := filepath.Join(blocked, "internal.txt")
		if _, err := svc.ImportBook(t.Context(), insideFile, storage.BookMetadataPatch{}, ""); apperr.ReasonOf(err) != apperr.ReasonPathInsideDataDir {
			t.Fatalf("ImportBook(%q) err = %v, want %s", insideFile, err, apperr.ReasonPathInsideDataDir)
		}
		if _, err := svc.ImportBookPaths(t.Context(), []string{insideFile}); apperr.ReasonOf(err) != apperr.ReasonPathInsideDataDir {
			t.Fatalf("ImportBookPaths(%q) err = %v, want %s", insideFile, err, apperr.ReasonPathInsideDataDir)
		}
		if _, err := svc.ImportMergedBook(t.Context(), MergeOpenRequest{
			Name:  "merged",
			Files: []merge.InputFile{{Path: insideFile}},
		}); apperr.ReasonOf(err) != apperr.ReasonPathInsideDataDir {
			t.Fatalf("ImportMergedBook(%q) err = %v, want %s", insideFile, err, apperr.ReasonPathInsideDataDir)
		}
		if _, err := svc.ScanMergeFiles(t.Context(), []string{insideFile}); apperr.ReasonOf(err) != apperr.ReasonPathInsideDataDir {
			t.Fatalf("ScanMergeFiles(%q) err = %v, want %s", insideFile, err, apperr.ReasonPathInsideDataDir)
		}
		if _, err := svc.PreviewMergeFile(t.Context(), insideFile, ""); apperr.ReasonOf(err) != apperr.ReasonPathInsideDataDir {
			t.Fatalf("PreviewMergeFile(%q) err = %v, want %s", insideFile, err, apperr.ReasonPathInsideDataDir)
		}
		if _, err := svc.SubmitBatchTasks(t.Context(), BatchSubmitRequest{
			Paths:    []string{insideFile},
			RecipeID: "builtin:default",
		}); apperr.ReasonOf(err) != apperr.ReasonPathInsideDataDir {
			t.Fatalf("SubmitBatchTasks(%q) err = %v, want %s", insideFile, err, apperr.ReasonPathInsideDataDir)
		}
	}
}

func TestExternalPathGuardBlocksDanglingAndNestedSymlinks(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation requires elevated privileges on Windows")
	}

	base := t.TempDir()
	root := filepath.Join(base, ".librikit")
	svc := New(root, "0.1.0", settings.NewStore(root))
	svc.Bootstrap(t.Context())
	defer func() { _ = svc.Shutdown(t.Context()) }()

	// 1. 悬空符号链接指向尚未创建的受管子目录，应阻止设为自定义导出路径。
	danglingOut := filepath.Join(base, "dangling-out")
	if err := os.Symlink(filepath.Join(storage.ConfigDir(root), "future-out"), danglingOut); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.UpdateSettings(settings.Patch{
		DefaultOutput: &settings.DefaultOutput{Mode: settings.OutputModeCustom, Path: danglingOut},
	}); apperr.ReasonOf(err) != apperr.ReasonPathInsideDataDir {
		t.Fatalf("expected dangling symlink output blocked, got %v", err)
	}

	// 2. 外部目录内嵌指向受管文件的符号链接，扫描/批处理/批量导入均应拦截。
	secretInternal := filepath.Join(storage.ConfigDir(root), "settings.txt")
	if err := storage.WriteManagedPrivateFile(root, secretInternal, []byte("第一章 内部\n内容\n")); err != nil {
		t.Fatal(err)
	}
	dragDir := filepath.Join(base, "drag-folder")
	if err := os.MkdirAll(dragDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secretInternal, filepath.Join(dragDir, "sneaky.txt")); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.ScanMergeFiles(t.Context(), []string{dragDir}); apperr.ReasonOf(err) != apperr.ReasonPathInsideDataDir {
		t.Fatalf("ScanMergeFiles nested symlink err = %v, want %s", err, apperr.ReasonPathInsideDataDir)
	}
	if _, err := svc.ImportBookPaths(t.Context(), []string{dragDir}); apperr.ReasonOf(err) != apperr.ReasonPathInsideDataDir {
		t.Fatalf("ImportBookPaths nested symlink err = %v, want %s", err, apperr.ReasonPathInsideDataDir)
	}
	if _, err := svc.SubmitBatchTasks(t.Context(), BatchSubmitRequest{
		Paths:    []string{dragDir},
		RecipeID: "builtin:default",
	}); apperr.ReasonOf(err) != apperr.ReasonPathInsideDataDir {
		t.Fatalf("SubmitBatchTasks nested symlink err = %v, want %s", err, apperr.ReasonPathInsideDataDir)
	}

	// 3. 目录中无关的非文本符号链接不应误伤正常书籍导入（避免过度防御）。
	mixedDir := filepath.Join(base, "mixed-folder")
	if err := os.MkdirAll(mixedDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(mixedDir, "valid.txt"), []byte("第一章 正常书\n正文内容。\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secretInternal, filepath.Join(mixedDir, "ignored.bak")); err != nil {
		t.Fatal(err)
	}
	res, err := svc.ImportBookPaths(t.Context(), []string{mixedDir})
	if err != nil || len(res.Imported) != 1 || len(res.Failed) != 0 {
		t.Fatalf("unrelated non-text symlink must not block valid book import: res=%+v err=%v", res, err)
	}
}
