package publish

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"librikit/libricore"
)

func TestPublishAtomicRenameConflictAndSameAsInputProtection(t *testing.T) {
	dir := t.TempDir()
	srcFile := filepath.Join(dir, "novel.txt")
	if err := os.WriteFile(srcFile, []byte("original source"), 0o600); err != nil {
		t.Fatal(err)
	}

	// 1. overwrite 模式严禁覆盖输入源文件。
	_, err := Execute(context.Background(), Request{
		OutputRoot: dir,
		InputPaths: []string{srcFile},
		Conflict:   libricore.ConflictOverwrite,
		Artifacts: []ArtifactSpec{{
			FileName:     "novel.txt",
			SegmentIndex: 1,
			Write:        func(_ context.Context, w io.Writer) error { _, e := w.Write([]byte("new")); return e },
		}},
	})
	if !errors.Is(err, &libricore.Error{Code: libricore.CodeOutputSameAsInput}) {
		t.Fatalf("expected output.same_as_input, got %v", err)
	}

	// 2. rename 策略自动改名为 "novel (2).txt"，且源文件毫发无损。
	res, err := Execute(context.Background(), Request{
		OutputRoot: dir,
		InputPaths: []string{srcFile},
		Conflict:   libricore.ConflictRename,
		Artifacts: []ArtifactSpec{{
			FileName:     "novel.txt",
			SegmentIndex: 1,
			Write:        func(_ context.Context, w io.Writer) error { _, e := w.Write([]byte("exported")); return e },
		}},
	})
	if err != nil {
		t.Fatalf("publish rename failed: %v", err)
	}
	if len(res.Files) != 1 || res.Files[0].FileName != "novel (2).txt" {
		t.Fatalf("unexpected renamed publish result: %+v", res)
	}
	origBytes, _ := os.ReadFile(srcFile)
	if string(origBytes) != "original source" {
		t.Fatalf("source file was modified: %q", string(origBytes))
	}

	// 3. 路径穿越拦截。
	_, err = Execute(context.Background(), Request{
		OutputRoot: dir,
		Conflict:   libricore.ConflictRename,
		Artifacts: []ArtifactSpec{{
			FileName:     "../escape.txt",
			SegmentIndex: 1,
			Write:        func(_ context.Context, w io.Writer) error { return nil },
		}},
	})
	if !errors.Is(err, &libricore.Error{Code: libricore.CodeOutputUnsafeName}) {
		t.Fatalf("expected output.unsafe_name for path traversal, got %v", err)
	}
}

func TestPublishFaultInjectionLeavesNoHalfWrittenArtifacts(t *testing.T) {
	dir := t.TempDir()

	// 注入写盘阶段失败：目标目录不能出现任何产出文件或残留临时目录。
	_, err := executeWithHooks(context.Background(), Request{
		OutputRoot: dir,
		Subdir:     "book",
		Conflict:   libricore.ConflictRename,
		Artifacts: []ArtifactSpec{
			{FileName: "001.txt", SegmentIndex: 1, Write: func(_ context.Context, w io.Writer) error { _, e := w.Write([]byte("ok")); return e }},
			{FileName: "002.txt", SegmentIndex: 2, Write: func(_ context.Context, w io.Writer) error { return errors.New("injected write boom") }},
		},
	}, faultHooks{})
	if err == nil {
		t.Fatal("expected error from injected write failure")
	}
	entries, _ := os.ReadDir(filepath.Join(dir, "book"))
	if len(entries) != 0 {
		t.Fatalf("expected clean output dir with zero leftovers after write failure, got %d entries", len(entries))
	}

	// 注入第二文件改名前取消：第一个完整文件保留，第二个不会出现半成品，且临时目录已清干净。
	ctx, cancel := context.WithCancel(context.Background())
	res, err := executeWithHooks(ctx, Request{
		OutputRoot: dir,
		Subdir:     "book",
		Conflict:   libricore.ConflictRename,
		Artifacts: []ArtifactSpec{
			{FileName: "001.txt", SegmentIndex: 1, Write: func(_ context.Context, w io.Writer) error { _, e := w.Write([]byte("part1")); return e }},
			{FileName: "002.txt", SegmentIndex: 2, Write: func(_ context.Context, w io.Writer) error { _, e := w.Write([]byte("part2")); return e }},
		},
	}, faultHooks{
		beforeRename: func(index int, _ string) error {
			if index == 1 {
				cancel()
				return nil
			}
			return nil
		},
	})
	if err != nil && !errors.Is(err, &libricore.Error{Code: libricore.CodeCanceled}) {
		t.Fatalf("unexpected error: %v", err)
	}
	// 确认无 .librikit-tmp-* 残留。
	entries, _ = os.ReadDir(filepath.Join(dir, "book"))
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), tempDirPrefix) {
			t.Fatalf("leftover temp dir %s not cleaned", e.Name())
		}
	}
	if len(res.Files) == 0 {
		t.Fatalf("expected at least first atomically committed file")
	}

	// CleanStaleTempDirs 清理模拟崩溃残留。
	staleDir := filepath.Join(dir, "book", tempDirPrefix+"crashed")
	if err := os.MkdirAll(staleDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if cleaned := CleanStaleTempDirs(dir); cleaned != 1 {
		t.Fatalf("expected CleanStaleTempDirs to remove 1 dir, got %d", cleaned)
	}
}

func TestPublishArtifactSubdirsAndTraversalGuard(t *testing.T) {
	dir := t.TempDir()

	// 1. 合法按卷子目录原子发布。
	res, err := Execute(context.Background(), Request{
		OutputRoot: dir,
		Subdir:     "示例小说",
		Conflict:   libricore.ConflictRename,
		Artifacts: []ArtifactSpec{
			{FileName: "000_前言.txt", SegmentIndex: 0, Write: func(_ context.Context, w io.Writer) error { _, e := w.Write([]byte("fm")); return e }},
			{Subdir: "01_第一卷", FileName: "001_第一章.txt", SegmentIndex: 1, Write: func(_ context.Context, w io.Writer) error { _, e := w.Write([]byte("v1c1")); return e }},
			{Subdir: "02_第二卷", FileName: "001_第一章.txt", SegmentIndex: 2, Write: func(_ context.Context, w io.Writer) error { _, e := w.Write([]byte("v2c1")); return e }},
		},
	})
	if err != nil {
		t.Fatalf("publish with subdirs failed: %v", err)
	}
	if len(res.Files) != 3 || res.Files[1].FileName != "01_第一卷/001_第一章.txt" || res.Files[2].FileName != "02_第二卷/001_第一章.txt" {
		t.Fatalf("unexpected subdir publish files: %+v", res.Files)
	}
	b1, err := os.ReadFile(res.Files[1].Path)
	if err != nil || string(b1) != "v1c1" {
		t.Fatalf("read v1c1 failed: %q err=%v", string(b1), err)
	}

	// 2. 子目录路径穿越必须被拦截。
	_, err = Execute(context.Background(), Request{
		OutputRoot: dir,
		Conflict:   libricore.ConflictRename,
		Artifacts: []ArtifactSpec{{
			Subdir:       "../escape",
			FileName:     "001.txt",
			SegmentIndex: 1,
			Write:        func(_ context.Context, w io.Writer) error { return nil },
		}},
	})
	if !errors.Is(err, &libricore.Error{Code: libricore.CodeOutputUnsafeName}) {
		t.Fatalf("expected output.unsafe_name for subdir traversal, got %v", err)
	}
}

func TestRenameDoesNotReplaceConcurrentlyCreatedFile(t *testing.T) {
	dir := t.TempDir()
	req := Request{
		OutputRoot: dir,
		Artifacts: []ArtifactSpec{{
			FileName: "book.txt",
			Write: func(_ context.Context, w io.Writer) error {
				_, err := io.WriteString(w, "new edition")
				return err
			},
		}},
	}
	created := false
	res, err := executeWithHooks(context.Background(), req, faultHooks{
		beforeRename: func(_ int, name string) error {
			if created {
				return nil
			}
			created = true
			return os.WriteFile(filepath.Join(dir, name), []byte("other edition"), 0o600)
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(filepath.Join(dir, "book.txt"))
	if err != nil || string(original) != "other edition" || res.Files[0].FileName != "book (2).txt" {
		t.Fatalf("original: %q, error: %v, files: %+v", original, err, res.Files)
	}
}

func TestRenameFallsBackGracefullyWhenHardLinksUnsupported(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "book.txt"), []byte("existing"), 0o600); err != nil {
		t.Fatal(err)
	}
	req := Request{
		OutputRoot: dir,
		Conflict:   libricore.ConflictRename,
		Artifacts: []ArtifactSpec{{
			FileName: "book.txt",
			Write: func(_ context.Context, w io.Writer) error {
				_, err := io.WriteString(w, "new edition")
				return err
			},
		}},
	}
	res, err := executeWithHooks(context.Background(), req, faultHooks{
		linkFile: func(_ *os.Root, _, _ string) error {
			return errors.ErrUnsupported
		},
	})
	if err != nil {
		t.Fatalf("expected graceful fallback when hard links are unsupported, got %v", err)
	}
	if len(res.Files) != 1 || res.Files[0].FileName != "book (2).txt" {
		t.Fatalf("unexpected fallback published files: %+v", res.Files)
	}
	orig, err := os.ReadFile(filepath.Join(dir, "book.txt"))
	if err != nil || string(orig) != "existing" {
		t.Fatalf("existing file was modified: %q, %v", orig, err)
	}
	next, err := os.ReadFile(filepath.Join(dir, "book (2).txt"))
	if err != nil || string(next) != "new edition" {
		t.Fatalf("renamed file content mismatch: %q, %v", next, err)
	}
}
