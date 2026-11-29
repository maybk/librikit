package merge_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"librikit/libricore/merge"
)

func TestScanNaturalSortAndBuildWithInjectedHeadings(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []struct {
		name string
		body string
	}{
		{"第10章.txt", "第十章正文内容。"},
		{"第2章.txt", "第二章正文内容。"},
		{"第1章.txt", "第一章正文内容。"},
		{"ignore.pdf", "not supported"},
		{".hidden.txt", "hidden"},
	} {
		if err := os.WriteFile(filepath.Join(dir, f.name), []byte(f.body), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	scanned, err := merge.Scan(context.Background(), []string{dir})
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	if len(scanned) != 3 {
		t.Fatalf("expected 3 supported files, got %d", len(scanned))
	}
	if scanned[0].Name != "第1章.txt" || scanned[1].Name != "第2章.txt" || scanned[2].Name != "第10章.txt" {
		t.Fatalf("natural sort order wrong: %+v", []string{scanned[0].Name, scanned[1].Name, scanned[2].Name})
	}

	inputs := make([]merge.InputFile, len(scanned))
	for i, s := range scanned {
		inputs[i] = merge.InputFile{Path: s.Path}
	}
	doc, err := merge.Build(context.Background(), inputs, merge.Options{
		Name:              "合集",
		HeadingMode:       merge.HeadingChapter,
		BlankLinesBetween: 1,
	}, t.TempDir())
	if err != nil {
		t.Fatalf("Build failed: %v", err)
	}
	defer func() { _ = doc.Close() }()

	got, _, err := doc.ReadRange(doc.ContentRange(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "第1章\n\n第一章正文内容。") || !strings.Contains(got, "第10章\n\n第十章正文内容。") {
		t.Fatalf("unexpected merged content:\n%s", got)
	}
}

func TestMergeMixedMarkdownAndTXTUsesUnifiedTXTHeadings(t *testing.T) {
	dir := t.TempDir()
	mdPath := filepath.Join(dir, "01_序卷.md")
	txtPath := filepath.Join(dir, "02_正卷.txt")
	if err := os.WriteFile(mdPath, []byte("序卷正文内容。"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(txtPath, []byte("正卷正文内容。"), 0o600); err != nil {
		t.Fatal(err)
	}

	doc, err := merge.Build(context.Background(), []merge.InputFile{
		{Path: mdPath},
		{Path: txtPath},
	}, merge.Options{
		Name:              "混排合集",
		HeadingMode:       merge.HeadingVolume,
		BlankLinesBetween: 1,
	}, t.TempDir())
	if err != nil {
		t.Fatalf("Build mixed failed: %v", err)
	}
	defer func() { _ = doc.Close() }()

	if doc.Source().Format != "txt" {
		t.Fatalf("expected mixed merge format txt, got %s", doc.Source().Format)
	}
	got, _, err := doc.ReadRange(doc.ContentRange(), 0)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(got, "# 01_序卷") {
		t.Fatalf("mixed merge must not inject markdown '#' heading into first file:\n%s", got)
	}
	if !strings.Contains(got, "第1卷 01_序卷") || !strings.Contains(got, "第2卷 02_正卷") {
		t.Fatalf("expected unified TXT volume headings for mixed inputs:\n%s", got)
	}
}
