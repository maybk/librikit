package pipeline_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"librikit/libricore"
	"librikit/libricore/clean"
	"librikit/libricore/pipeline"
)

func TestInspectChaptersPreviewAndExecute(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	ch1Path := filepath.Join(dir, "ch1.txt")
	ch2Path := filepath.Join(dir, "ch2.txt")
	if err := os.WriteFile(ch1Path, []byte("第一段内容\n第二段内容"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(ch2Path, []byte("第二章的正文"), 0o600); err != nil {
		t.Fatal(err)
	}

	outDir := filepath.Join(dir, "exports")
	sess, err := pipeline.InspectChapters(ctx, pipeline.ChaptersInput{
		Name:   "星海纪事",
		Format: libricore.FormatTXT,
		Style:  libricore.StyleFlat,
		Chapters: []pipeline.ChapterInput{
			{
				ID:           "ch-001",
				Kind:         libricore.NodeHeading,
				Title:        libricore.Title{Display: "第一章 启程（已修改）", Raw: "第一章 启程（已修改）"},
				Level:        libricore.LevelChapter,
				HasTitleLine: true,
				HeadingLine:  "第一章 启程（已修改）",
				BodyPath:     ch1Path,
			},
			{
				ID:           "ch-002",
				Kind:         libricore.NodeHeading,
				Title:        libricore.Title{Display: "第二章 归途", Raw: "第二章 归途"},
				Level:        libricore.LevelChapter,
				HasTitleLine: true,
				HeadingLine:  "第二章 归途",
				BodyPath:     ch2Path,
			},
		},
		OutputBaseDir: outDir,
		CacheDir:      filepath.Join(dir, "cache"),
	})
	if err != nil {
		t.Fatalf("InspectChapters: %v", err)
	}
	defer func() { _ = sess.Close() }()

	recipe := libricore.DefaultRecipe()
	recipe.Output.Format = libricore.FormatMarkdown
	recipe.Output.Location.Mode = libricore.OutputLocationBeside
	recipe.Output.Markdown.BookTitle = true

	plan, err := sess.PreviewPlan(ctx, recipe, nil, nil)
	if err != nil {
		t.Fatalf("PreviewPlan: %v", err)
	}
	if plan.OutputDir != outDir || len(plan.Files) != 1 {
		t.Fatalf("unexpected plan: %+v", plan)
	}

	preview, err := sess.PreviewOutput(ctx, recipe, nil, nil, plan.Files[0].Index, false, 64*1024)
	if err != nil {
		t.Fatalf("PreviewOutput: %v", err)
	}
	if !strings.Contains(preview.Text, "## 第一章 启程（已修改）") || !strings.Contains(preview.Text, "第二章的正文") {
		t.Fatalf("unexpected preview output:\n%s", preview.Text)
	}

	res, err := sess.Execute(ctx, recipe, nil, nil, nil)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(res.Files) != 1 {
		t.Fatalf("expected 1 published file, got %d", len(res.Files))
	}
	exported, err := os.ReadFile(filepath.Join(res.OutputDir, res.Files[0].FileName))
	if err != nil {
		t.Fatalf("read exported file: %v", err)
	}
	if !strings.Contains(string(exported), "## 第一章 启程（已修改）") || !strings.Contains(string(exported), "第一段内容") {
		t.Fatalf("exported content mismatch:\n%s", string(exported))
	}
}

func TestCleanApplyLines(t *testing.T) {
	spec := libricore.CleanSpec{
		Rules: []libricore.CleanRuleSpec{
			{Ref: clean.RuleTrailingSpace, Enabled: true},
			{Ref: clean.RuleAdLines, Enabled: true, Params: map[string]any{"keywords": []string{"求月票"}}},
		},
	}
	lines, rep, err := clean.ApplyLines(context.Background(), []string{"正文一行   ", "兄弟们求月票！", "正文二行"}, spec, clean.Options{})
	if err != nil {
		t.Fatalf("ApplyLines: %v", err)
	}
	if !rep.Changed || len(lines) != 2 || lines[0] != "正文一行" || lines[1] != "正文二行" {
		t.Fatalf("ApplyLines = (%#v, %+v)", lines, rep)
	}
}

func TestInspectChaptersStreamingLineEndingsAndCancel(t *testing.T) {
	cases := []struct {
		name      string
		raw       string
		wantLines int
		wantRunes int
	}{
		{name: "empty_body", raw: "", wantLines: 1, wantRunes: 0},
		{name: "single_line_no_lf", raw: "第一行", wantLines: 1, wantRunes: 3},
		{name: "trailing_lf", raw: "第一行\n", wantLines: 2, wantRunes: 3},
		{name: "crlf_lines", raw: "第一行\r\n第二行\r\n", wantLines: 3, wantRunes: 6},
		{name: "classic_cr", raw: "第一行\r第二行", wantLines: 2, wantRunes: 6},
		{name: "mixed_cr_crlf", raw: "第一行\r\r\n", wantLines: 3, wantRunes: 3},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			bodyPath := filepath.Join(dir, "body.txt")
			if err := os.WriteFile(bodyPath, []byte(tc.raw), 0o600); err != nil {
				t.Fatal(err)
			}
			sess, err := pipeline.InspectChapters(context.Background(), pipeline.ChaptersInput{
				Name:   tc.name,
				Format: libricore.FormatTXT,
				Style:  libricore.StyleFlat,
				Chapters: []pipeline.ChapterInput{{
					ID:           "ch-1",
					Kind:         libricore.NodeFullText,
					Title:        libricore.Title{Display: tc.name},
					HasTitleLine: false,
					BodyPath:     bodyPath,
				}},
				CacheDir: filepath.Join(dir, "cache"),
			})
			if err != nil {
				t.Fatalf("InspectChapters: %v", err)
			}
			defer func() { _ = sess.Close() }()
			node := sess.Outline().Nodes[0]
			gotLines := node.Range.EndLine - node.Range.StartLine + 1
			if gotLines != tc.wantLines || node.Runes != tc.wantRunes {
				t.Fatalf("got (lines=%d, runes=%d), want (%d, %d)", gotLines, node.Runes, tc.wantLines, tc.wantRunes)
			}
		})
	}

	// 验证已取消上下文立即中断章节流式装配。
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := pipeline.InspectChapters(canceled, pipeline.ChaptersInput{
		Name:     "cancel",
		Format:   libricore.FormatTXT,
		Style:    libricore.StyleFlat,
		Chapters: []pipeline.ChapterInput{{ID: "ch-1", Kind: libricore.NodeFullText, BodyText: "a\nb"}},
		CacheDir: t.TempDir(),
	}); err == nil {
		t.Fatal("expected cancellation error")
	}
}
