package pipeline_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"librikit/libricore"
	"librikit/libricore/clean"
	"librikit/libricore/pipeline"
)

func TestCleanedPlanAndExportUseSameContent(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	path := filepath.Join(dir, "book.txt")
	if err := os.WriteFile(path, []byte("第一章 启程\nKEEP 第一段正文\n第二章 后续\n第二段正文\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	recipe := libricore.DefaultRecipe()
	recipe.Output.Location = libricore.OutputLocation{Mode: libricore.OutputLocationCustom, Path: filepath.Join(dir, "out")}
	sess, err := pipeline.Inspect(ctx, pipeline.Input{Path: path, CacheDir: dir}, recipe.Recognition, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sess.Close() })

	t.Run("filters see cleaned text in all paths", func(t *testing.T) {
		filtered := recipe
		filtered.Clean.Rules = []libricore.CleanRuleSpec{
			{Kind: clean.KindReplace, Enabled: true, Pattern: "KEEP", Replacement: "CHANGED"},
		}
		filtered.Filter = &libricore.FilterSpec{
			Operator: libricore.FilterOperatorAND,
			Conditions: []libricore.FilterCondition{
				{Match: libricore.FilterMatchContains, Scope: libricore.FilterScopeBody, Keyword: "KEEP"},
			},
		}
		want := &libricore.Error{Code: libricore.CodePlanFilterEmpty}
		_, planErr := sess.PreviewPlan(ctx, filtered, nil, nil)
		_, previewErr := sess.PreviewOutput(ctx, filtered, nil, nil, 1, false, 0)
		_, exportErr := sess.Execute(ctx, filtered, nil, nil, nil)
		if !errors.Is(planErr, want) || !errors.Is(previewErr, want) || !errors.Is(exportErr, want) {
			t.Fatalf("plan: %v, output preview: %v, export: %v", planErr, previewErr, exportErr)
		}
	})

	t.Run("title rewrite preserves exclusion", func(t *testing.T) {
		edited := recipe
		edited.Clean.Rules = []libricore.CleanRuleSpec{
			{Kind: clean.KindReplace, Enabled: true, Pattern: "启程", Replacement: "启航"},
		}
		excluded := libricore.DispositionExclude
		edits := libricore.Dispositions{sess.Outline().Nodes[0].ID: {Disposition: &excluded}}
		res, err := sess.Execute(ctx, edited, edits, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := os.ReadFile(res.Files[0].Path)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(raw), "第一段正文") || !strings.Contains(string(raw), "第二段正文") {
			t.Fatalf("unexpected output %q", raw)
		}
	})
}

func TestSeparateTOCUsesPublishedNamesAfterCollision(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	path := filepath.Join(dir, "book.txt")
	if err := os.WriteFile(path, []byte("第一章 启程\n正文\n第二章 后续\n正文\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	recipe := libricore.DefaultRecipe()
	recipe.Output.Format = libricore.FormatMarkdown
	recipe.Output.Markdown.SeparateTOC = true
	recipe.Output.Markdown.Anchors = libricore.MarkdownAnchorExplicit
	recipe.Output.Location = libricore.OutputLocation{Mode: libricore.OutputLocationCustom, Path: filepath.Join(dir, "out")}
	sess, err := pipeline.Inspect(ctx, pipeline.Input{Path: path, CacheDir: dir}, recipe.Recognition, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sess.Close() })

	first, err := sess.Execute(ctx, recipe, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	second, err := sess.Execute(ctx, recipe, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(second.Files) != 2 || second.Files[0].FileName == first.Files[0].FileName {
		t.Fatalf("unexpected published files: %+v", second.Files)
	}
	toc, err := os.ReadFile(second.Files[1].Path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(toc), "book%20%282%29.md#c0001") {
		t.Fatalf("directory does not link to %q: %s", second.Files[0].FileName, toc)
	}
}

func TestPreviewUsesRequestedRecognitionRecipe(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "notes.txt")
	text := "LOG-001 Alpha\nFirst section.\nLOG-002 Beta\nSecond section.\n"
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	recipe := libricore.DefaultRecipe()
	s, err := pipeline.Inspect(ctx, pipeline.Input{Path: path}, recipe.Recognition, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	recipe.Recognition.Custom = &libricore.CustomRuleSpec{
		Syntax: libricore.RuleSyntaxRegex, Pattern: "^LOG-[0-9]+", Level: libricore.LevelChapter,
	}
	recipe.Split = libricore.SplitSpec{Mode: libricore.SplitModePerChapter, Level: libricore.LevelChapter}
	plan, err := s.PreviewPlan(ctx, recipe, nil, nil)
	if err != nil || len(plan.Files) != 2 {
		t.Fatalf("expected the requested rule to recognize two chapters, got %+v, %v", plan.Files, err)
	}
}

func TestCleanedPlanCacheStaysIsolatedAcrossEditsAndRuleChanges(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	path := filepath.Join(dir, "book.txt")
	if err := os.WriteFile(path, []byte("第一章 启程\n广告词\n第一段\n第二章 后续\n第二段\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	recipe := libricore.DefaultRecipe()
	recipe.Clean.Rules = []libricore.CleanRuleSpec{
		{Kind: clean.KindReplace, Enabled: true, Pattern: "广告词", Replacement: ""},
	}
	recipe.Split = libricore.SplitSpec{Mode: libricore.SplitModePerChapter, Level: libricore.LevelChapter}
	recipe.Output.Location = libricore.OutputLocation{Mode: libricore.OutputLocationCustom, Path: filepath.Join(dir, "out")}

	sess, err := pipeline.Inspect(ctx, pipeline.Input{Path: path, CacheDir: dir}, recipe.Recognition, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sess.Close() })

	firstID := sess.Outline().Nodes[0].ID
	excluded := libricore.DispositionExclude
	p1, err := sess.PreviewPlan(ctx, recipe, libricore.Dispositions{firstID: {Disposition: &excluded}}, nil)
	if err != nil || len(p1.Files) != 1 {
		t.Fatalf("expected 1 file with first chapter excluded, got %+v, %v", p1.Files, err)
	}
	// 取消排除后复用清洗缓存，结果必须完整恢复为 2 章而非被前一次 ID 改写污染。
	p2, err := sess.PreviewPlan(ctx, recipe, nil, nil)
	if err != nil || len(p2.Files) != 2 {
		t.Fatalf("expected 2 files after clearing edits, got %+v, %v", p2.Files, err)
	}
	// 修改清洗规则后缓存必须失效并反映新文本。
	recipe.Clean.Rules = append(recipe.Clean.Rules, libricore.CleanRuleSpec{
		Kind: clean.KindReplace, Enabled: true, Pattern: "启程", Replacement: "新起点",
	})
	p3, err := sess.PreviewPlan(ctx, recipe, nil, nil)
	if err != nil || len(p3.Files) != 2 || !strings.Contains(p3.Files[0].FirstTitle, "新起点") {
		t.Fatalf("expected refreshed clean outline, got %+v, %v", p3.Files, err)
	}
}
