package md_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"

	"librikit/libricore"
	"librikit/libricore/codec"
	"librikit/libricore/codec/md"
	"librikit/libricore/textio"
)

func TestComputeHeadingDepthMapMatchesSpec(t *testing.T) {
	// 1. 只有章 -> 章=#, 节=##
	m1 := md.ComputeHeadingDepthMap([]libricore.Level{libricore.LevelChapter, libricore.LevelSection}, false)
	if m1[libricore.LevelChapter] != 1 || m1[libricore.LevelSection] != 2 {
		t.Fatalf("flat depth map wrong: %+v", m1)
	}
	// 2. 卷 + 章 -> 卷=#, 章=##
	m2 := md.ComputeHeadingDepthMap([]libricore.Level{libricore.LevelVolume, libricore.LevelChapter}, false)
	if m2[libricore.LevelVolume] != 1 || m2[libricore.LevelChapter] != 2 {
		t.Fatalf("volume+chapter depth map wrong: %+v", m2)
	}
	// 3. 部 + 章 -> 部=#, 章=##（无卷时不空跳层级）
	m3 := md.ComputeHeadingDepthMap([]libricore.Level{libricore.LevelPart, libricore.LevelChapter}, false)
	if m3[libricore.LevelPart] != 1 || m3[libricore.LevelChapter] != 2 {
		t.Fatalf("part+chapter depth map wrong: %+v", m3)
	}
	// 4. 开启 bookTitle -> 整体下移一级
	m4 := md.ComputeHeadingDepthMap([]libricore.Level{libricore.LevelPart, libricore.LevelVolume, libricore.LevelChapter, libricore.LevelSection}, true)
	if m4[libricore.LevelPart] != 2 || m4[libricore.LevelVolume] != 3 || m4[libricore.LevelChapter] != 4 || m4[libricore.LevelSection] != 5 {
		t.Fatalf("bookTitle shifted depth map wrong: %+v", m4)
	}
}

func TestMarkdownEscapeAndGoldmarkRoundTripHeadingCount(t *testing.T) {
	dir := t.TempDir()
	// 正文中故意塞入看起来像 Markdown 标题/列表/引用的行，转义后用 goldmark 回解析标题数必须恰好等于预期 2 个！
	raw := "第一卷 启明\n第一章 开始\n# 这不是标题\n> 这不是引用\n1. 这不是列表\n    四个空格缩进正文\n"
	p := filepath.Join(dir, "in.txt")
	if err := os.WriteFile(p, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	doc, err := textio.Open(context.Background(), p, textio.OpenOptions{CacheDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = doc.Close() }()

	ln0, _ := doc.Line(0)
	ln1, _ := doc.Line(1)
	seg := codec.SegmentInput{
		Index:    1,
		FileName: "book.md",
		Ranges:   []libricore.Range{doc.ContentRange()},
		Headings: []codec.HeadingRef{
			{NodeID: "n1", Kind: libricore.NodeHeading, Title: libricore.Title{Display: "第一卷 启明", Line: 0}, Level: libricore.LevelVolume, TitleRange: libricore.Range{StartLine: 0, EndLine: 0, Start: ln0.Start, End: ln0.End}},
			{NodeID: "n2", Kind: libricore.NodeHeading, Title: libricore.Title{Display: "第一章 开始", Line: 1}, Level: libricore.LevelChapter, TitleRange: libricore.Range{StartLine: 1, EndLine: 1, Start: ln1.Start, End: ln1.End}},
		},
	}
	book := codec.BookMeta{
		Title:         "示例书",
		SourceFormat:  libricore.FormatTXT,
		Style:         libricore.StyleVolumeChapter,
		PresentLevels: []libricore.Level{libricore.LevelVolume, libricore.LevelChapter},
	}

	var out bytes.Buffer
	err = (md.Codec{}).Write(context.Background(), &out, doc, seg, book, codec.WriteOptions{
		Output: libricore.OutputSpec{
			Format:     libricore.FormatMarkdown,
			Encoding:   textio.CharsetUTF8,
			LineEnding: libricore.LineEndingLF,
			Markdown: &libricore.MarkdownOutputSpec{
				InlineTOC:        true,
				SeparateTOC:      true,
				Anchors:          libricore.MarkdownAnchorExplicit,
				ParagraphSpacing: 1,
			},
		},
	})
	if err != nil {
		t.Fatalf("md.Write failed: %v", err)
	}

	// 用 goldmark 回解析生成结果，断言只存在 2 个真正的 Heading（# 第一卷 启明、## 第一章 开始）！
	mdBytes := out.Bytes()
	root := goldmark.New().Parser().Parse(text.NewReader(mdBytes))
	var headings []int
	_ = ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if entering {
			if h, ok := n.(*ast.Heading); ok {
				headings = append(headings, h.Level)
			}
		}
		return ast.WalkContinue, nil
	})
	if len(headings) != 2 || headings[0] != 1 || headings[1] != 2 {
		t.Fatalf("goldmark round-trip headings = %v, want [1 2]; output:\n%s", headings, out.String())
	}

	// 独立目录文件验证。
	toc := md.RenderSeparateTOC(book, []codec.SegmentInput{seg}, libricore.OutputSpec{
		LineEnding: libricore.LineEndingLF,
		Markdown:   &libricore.MarkdownOutputSpec{Anchors: libricore.MarkdownAnchorExplicit},
	})
	if !strings.Contains(toc, "[第一卷 启明](book.md#c0001)") || !strings.Contains(toc, "  - [第一章 开始](book.md#c0002)") {
		t.Fatalf("unexpected separate TOC:\n%s", toc)
	}
}

func TestMarkdownSourcePreservesCodeIndentAndDeduplicatesAutoSlugs(t *testing.T) {
	dir := t.TempDir()
	raw := "# 番外\n\n    indentedCode()\n\n- outer\n  - nested\n\n# 番外\n\n第二篇番外正文。\n"
	p := filepath.Join(dir, "src.md")
	if err := os.WriteFile(p, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	doc, err := textio.Open(context.Background(), p, textio.OpenOptions{CacheDir: dir, Format: libricore.FormatMarkdown})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = doc.Close() }()

	ln0, _ := doc.Line(0)
	ln7, _ := doc.Line(7)
	seg := codec.SegmentInput{
		Index:    1,
		FileName: "out.md",
		Ranges:   []libricore.Range{doc.ContentRange()},
		Headings: []codec.HeadingRef{
			{NodeID: "n1", Kind: libricore.NodeHeading, Title: libricore.Title{Display: "番外", Line: 0}, Level: libricore.LevelChapter, TitleRange: libricore.Range{StartLine: 0, EndLine: 0, Start: ln0.Start, End: ln0.End}},
			{NodeID: "n2", Kind: libricore.NodeHeading, Title: libricore.Title{Display: "番外", Line: 7}, Level: libricore.LevelChapter, TitleRange: libricore.Range{StartLine: 7, EndLine: 7, Start: ln7.Start, End: ln7.End}},
		},
	}
	book := codec.BookMeta{
		Title:         "合集",
		SourceFormat:  libricore.FormatMarkdown,
		PresentLevels: []libricore.Level{libricore.LevelChapter},
	}
	stripTrue := true
	var out bytes.Buffer
	err = (md.Codec{}).Write(context.Background(), &out, doc, seg, book, codec.WriteOptions{
		Output: libricore.OutputSpec{
			Format:     libricore.FormatMarkdown,
			Encoding:   textio.CharsetUTF8,
			LineEnding: libricore.LineEndingLF,
			Markdown: &libricore.MarkdownOutputSpec{
				InlineTOC:        true,
				Anchors:          libricore.MarkdownAnchorAuto,
				ParagraphSpacing: 1,
				StripIndent:      &stripTrue,
			},
		},
	})
	if err != nil {
		t.Fatalf("md.Write failed: %v", err)
	}
	got := out.String()
	if !strings.Contains(got, "    indentedCode()") || !strings.Contains(got, "  - nested") {
		t.Fatalf("markdown source indentation should be preserved:\n%s", got)
	}
	if !strings.Contains(got, "- [番外](#番外)") || !strings.Contains(got, "- [番外](#番外-1)") {
		t.Fatalf("expected GFM deduplicated auto TOC slugs:\n%s", got)
	}
}

func TestRenderSeparateTOCEscapesVolumeSubdirsAndFrontMatter(t *testing.T) {
	book := codec.BookMeta{
		Title:         "多卷书",
		PresentLevels: []libricore.Level{libricore.LevelVolume, libricore.LevelChapter},
	}
	segs := []codec.SegmentInput{
		{Index: 0, FileName: "000_前言.md", Label: "前言"},
		{
			Index:       1,
			FileName:    "01_第一卷/001_第一章.md",
			VolumeTitle: "第一卷 启程",
			Headings: []codec.HeadingRef{{
				NodeID: "n1",
				Kind:   libricore.NodeHeading,
				Title:  libricore.Title{Display: "第一章 初遇", Line: 5},
				Level:  libricore.LevelChapter,
			}},
		},
	}
	toc := md.RenderSeparateTOC(book, segs, libricore.OutputSpec{
		LineEnding: libricore.LineEndingLF,
		Markdown:   &libricore.MarkdownOutputSpec{Anchors: libricore.MarkdownAnchorExplicit},
	})
	if !strings.Contains(toc, "- [前言](") {
		t.Fatalf("expected front_matter link in TOC:\n%s", toc)
	}
	if !strings.Contains(toc, "- 第一卷 启程\n  - [第一章 初遇](01_%E7%AC%AC%E4%B8%80%E5%8D%B7/001_%E7%AC%AC%E4%B8%80%E7%AB%A0.md#c0001)") {
		t.Fatalf("expected properly path-escaped subdir link with volume grouping:\n%s", toc)
	}
}

func TestMarkdownHeadingParserRejectsUnboundedLineCount(t *testing.T) {
	path := filepath.Join(t.TempDir(), "many-lines.md")
	if err := os.WriteFile(path, []byte("# Title\n"+strings.Repeat("a\n", md.MaxHeadingLines)), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := (md.Codec{}).Open(context.Background(), path, codec.ReadOptions{})
	if !errors.Is(err, &libricore.Error{Code: libricore.CodeMarkdownTooLarge}) {
		t.Fatalf("expected Markdown resource limit error, got %v", err)
	}
}

func TestHeadingOffsetsFollowIndexedContinuationLines(t *testing.T) {
	path := filepath.Join(t.TempDir(), "long-line.md")
	raw := strings.Repeat("a", 70*1024) + "\r\n\r\n# Chapter\r\ntext\r\n"
	if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}
	stream, err := (md.Codec{}).Open(context.Background(), path, codec.ReadOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = stream.Document.Close() })
	if len(stream.HeadingHints) != 1 || stream.HeadingHints[0].Line != 3 || stream.HeadingHints[0].Raw != "# Chapter" {
		t.Fatalf("unexpected heading mapping: %+v", stream.HeadingHints)
	}
}
