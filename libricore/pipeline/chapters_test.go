package pipeline_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"unicode/utf8"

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

func makeChapterInputWithMeta(
	t *testing.T,
	dir, id string,
	kind libricore.NodeKind,
	level libricore.Level,
	title string,
	hasTitleLine bool,
	body string,
	ord *int,
) pipeline.ChapterInput {
	t.Helper()
	p := filepath.Join(dir, id+".txt")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	lines := 0
	if body != "" {
		lines = strings.Count(body, "\n") + 1
	}
	runes := utf8.RuneCountInString(strings.ReplaceAll(body, "\n", ""))
	if hasTitleLine {
		runes += utf8.RuneCountInString(title)
	}
	return pipeline.ChapterInput{
		ID:   id,
		Kind: kind,
		Title: libricore.Title{
			Raw:     title,
			Display: title,
			Ordinal: ord,
			Line:    -1,
		},
		Level:        level,
		HasTitleLine: hasTitleLine,
		HeadingLine:  title,
		BodyPath:     p,
		BodyBytes:    int64(len(body)),
		BodyLines:    lines,
		Runes:        runes,
		HasMetadata:  true,
	}
}

func TestPreviewPlanFromChaptersMatchesInspectChapters(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	outDir := filepath.Join(dir, "exports")
	intPtr := func(v int) *int { return &v }

	input := pipeline.ChaptersInput{
		Name:   "星海编年史",
		Format: libricore.FormatTXT,
		Style:  libricore.StyleVolumeChapter,
		Chapters: []pipeline.ChapterInput{
			makeChapterInputWithMeta(t, dir, "fm-0", libricore.NodeFrontMatter, 0, "书前简介", false, "这是一段书前简介。\n共两行。", nil),
			makeChapterInputWithMeta(t, dir, "vol-1", libricore.NodeHeading, libricore.LevelVolume, "第一卷 启航", true, "", intPtr(1)),
			makeChapterInputWithMeta(t, dir, "ch-1", libricore.NodeHeading, libricore.LevelChapter, "第一章 晨星", true, "第一行正文\n第二行正文", intPtr(1)),
			makeChapterInputWithMeta(t, dir, "ch-2", libricore.NodeHeading, libricore.LevelChapter, "第二章 远行", true, "带末尾换行的正文\n", intPtr(2)),
			makeChapterInputWithMeta(t, dir, "ch-3", libricore.NodeHeading, libricore.LevelChapter, "第三章 静默", true, "", intPtr(3)),
			makeChapterInputWithMeta(t, dir, "vol-2", libricore.NodeHeading, libricore.LevelVolume, "第二卷 归途", true, "   \n\t\n", intPtr(2)),
			makeChapterInputWithMeta(t, dir, "ch-4", libricore.NodeHeading, libricore.LevelChapter, "第四章 星门", true, strings.Repeat("星辰大海，归帆渐近。", 10), intPtr(4)),
			makeChapterInputWithMeta(t, dir, "vol-3", libricore.NodeHeading, libricore.LevelVolume, "第三卷 尾声导语", true, "本卷导语正文内容。", intPtr(3)),
			makeChapterInputWithMeta(t, dir, "ch-5", libricore.NodeHeading, libricore.LevelChapter, "第五章 终幕", true, "最后一章正文。", intPtr(5)),
			makeChapterInputWithMeta(t, dir, "sp-1", libricore.NodeSpecial, libricore.LevelVolume, "后记", true, "感谢阅读。", nil),
		},
		OutputBaseDir: outDir,
		CacheDir:      filepath.Join(dir, "cache"),
	}

	sess, err := pipeline.InspectChapters(ctx, input)
	if err != nil {
		t.Fatalf("InspectChapters: %v", err)
	}
	defer func() { _ = sess.Close() }()

	baseRecipe := func() libricore.Recipe {
		r := libricore.DefaultRecipe()
		r.Output.Location = libricore.OutputLocation{Mode: libricore.OutputLocationCustom, Path: outDir}
		return r
	}

	cases := []struct {
		name   string
		mutate func(*libricore.Recipe)
	}{
		{name: "none_utf8_lf", mutate: func(r *libricore.Recipe) {
			r.Split.Mode = libricore.SplitModeNone
			r.Output.LineEnding = libricore.LineEndingLF
		}},
		{name: "none_utf8_crlf_bom", mutate: func(r *libricore.Recipe) {
			r.Split.Mode = libricore.SplitModeNone
			r.Output.Encoding = "UTF-8-BOM"
			r.Output.LineEnding = libricore.LineEndingCRLF
		}},
		{name: "per_chapter_volume_subdirs", mutate: func(r *libricore.Recipe) {
			r.Split = libricore.SplitSpec{Mode: libricore.SplitModePerChapter, Level: libricore.LevelChapter, GroupByVolume: true}
		}},
		{name: "per_volume", mutate: func(r *libricore.Recipe) {
			r.Split = libricore.SplitSpec{Mode: libricore.SplitModePerChapter, Level: libricore.LevelVolume}
		}},
		{name: "every_2_group_by_volume", mutate: func(r *libricore.Recipe) {
			r.Split = libricore.SplitSpec{Mode: libricore.SplitModeEveryN, N: 2, GroupByVolume: true}
		}},
		{name: "smart_normal", mutate: func(r *libricore.Recipe) {
			r.Split = libricore.SplitSpec{Mode: libricore.SplitModeSmart, MaxBytes: 1024}
		}},
		{name: "markdown_separate_toc", mutate: func(r *libricore.Recipe) {
			r.Split = libricore.SplitSpec{Mode: libricore.SplitModePerChapter, Level: libricore.LevelChapter}
			r.Output.Format = libricore.FormatMarkdown
			r.Output.Markdown.BookTitle = true
			r.Output.Markdown.SeparateTOC = true
		}},
		{name: "title_filter_only", mutate: func(r *libricore.Recipe) {
			r.Split = libricore.SplitSpec{Mode: libricore.SplitModePerChapter, Level: libricore.LevelChapter}
			r.Filter = &libricore.FilterSpec{
				Operator: libricore.FilterOperatorOR,
				Conditions: []libricore.FilterCondition{
					{Match: libricore.FilterMatchContains, Scope: libricore.FilterScopeTitle, Keyword: "星"},
					{Match: libricore.FilterMatchContains, Scope: libricore.FilterScopeTitle, Keyword: "后记"},
				},
			}
		}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := baseRecipe()
			tc.mutate(&r)
			want, wantErr := sess.PreviewPlan(ctx, r, nil, nil)
			got, handled, gotErr := pipeline.PreviewPlanFromChapters(ctx, input, r)
			if !handled {
				t.Fatalf("expected fast path handled=true for %s", tc.name)
			}
			if (wantErr != nil) != (gotErr != nil) {
				t.Fatalf("error mismatch: got=%v want=%v", gotErr, wantErr)
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("plan mismatch for %s:\ngot:  %+v\nwant: %+v", tc.name, got, want)
			}
		})
	}

	// 验证必须回退至完整装配的场景（返回 handled=false）。
	fallbackCases := []struct {
		name   string
		in     pipeline.ChaptersInput
		mutate func(*libricore.Recipe)
	}{
		{name: "body_filter", in: input, mutate: func(r *libricore.Recipe) {
			r.Filter = &libricore.FilterSpec{
				Operator:   libricore.FilterOperatorAND,
				Conditions: []libricore.FilterCondition{{Match: libricore.FilterMatchContains, Scope: libricore.FilterScopeBody, Keyword: "正文"}},
			}
		}},
		{name: "size_split", in: input, mutate: func(r *libricore.Recipe) {
			r.Split = libricore.SplitSpec{Mode: libricore.SplitModeSize, MaxBytes: 128}
		}},
		{name: "gb18030_output", in: input, mutate: func(r *libricore.Recipe) {
			r.Output.Encoding = "GB18030"
		}},
		{name: "smart_oversized_single_chapter", in: input, mutate: func(r *libricore.Recipe) {
			r.Split = libricore.SplitSpec{Mode: libricore.SplitModeSmart, MaxBytes: 64}
		}},
		{name: "missing_metadata", in: func() pipeline.ChaptersInput {
			cp := input
			cp.Chapters = append([]pipeline.ChapterInput(nil), input.Chapters...)
			cp.Chapters[0].HasMetadata = false
			return cp
		}(), mutate: func(*libricore.Recipe) {}},
	}
	for _, tc := range fallbackCases {
		t.Run("fallback_"+tc.name, func(t *testing.T) {
			r := baseRecipe()
			tc.mutate(&r)
			_, handled, err := pipeline.PreviewPlanFromChapters(ctx, tc.in, r)
			if err != nil || handled {
				t.Fatalf("expected fallback (handled=false, err=nil), got handled=%v err=%v", handled, err)
			}
		})
	}
}

func TestInspectChaptersRejectsSymlinkBody(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation requires elevated privileges on Windows")
	}
	dir := t.TempDir()
	realFile := filepath.Join(dir, "real.txt")
	linkFile := filepath.Join(dir, "link.txt")
	if err := os.WriteFile(realFile, []byte("hello"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(realFile, linkFile); err != nil {
		t.Fatal(err)
	}
	_, err := pipeline.InspectChapters(context.Background(), pipeline.ChaptersInput{
		Name:   "symlink-test",
		Format: libricore.FormatTXT,
		Style:  libricore.StyleFlat,
		Chapters: []pipeline.ChapterInput{{
			ID:       "ch-1",
			Kind:     libricore.NodeFullText,
			Title:    libricore.Title{Display: "ch-1"},
			BodyPath: linkFile,
		}},
		CacheDir: filepath.Join(dir, "cache"),
	})
	if err == nil {
		t.Fatal("expected symlink body to be rejected")
	}
}

func BenchmarkLargeBookPreviewPlan(b *testing.B) {
	ctx := context.Background()
	dir := b.TempDir()
	outDir := filepath.Join(dir, "exports")
	body := strings.Repeat("山河远阔，长夜未央，清风拂过万里山峦，星辉映照远方归途。\n", 60)
	bodyBytes := int64(len(body))
	bodyLines := strings.Count(body, "\n") + 1
	bodyRunes := utf8.RuneCountInString(strings.ReplaceAll(body, "\n", ""))

	const totalChapters = 2000
	chapters := make([]pipeline.ChapterInput, totalChapters)
	for i := range totalChapters {
		id := fmt.Sprintf("ch-%04d", i+1)
		title := fmt.Sprintf("第%d章 星海远征", i+1)
		p := filepath.Join(dir, id+".txt")
		if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
			b.Fatal(err)
		}
		ord := i + 1
		chapters[i] = pipeline.ChapterInput{
			ID:           id,
			Kind:         libricore.NodeHeading,
			Title:        libricore.Title{Raw: title, Display: title, Ordinal: &ord, Line: -1},
			Level:        libricore.LevelChapter,
			HasTitleLine: true,
			HeadingLine:  title,
			BodyPath:     p,
			BodyBytes:    bodyBytes,
			BodyLines:    bodyLines,
			Runes:        bodyRunes + utf8.RuneCountInString(title),
			HasMetadata:  true,
		}
	}

	input := pipeline.ChaptersInput{
		Name:          "星海两千章",
		Format:        libricore.FormatTXT,
		Style:         libricore.StyleFlat,
		Chapters:      chapters,
		OutputBaseDir: outDir,
		CacheDir:      filepath.Join(dir, "cache"),
	}
	recipe := libricore.DefaultRecipe()
	recipe.Split = libricore.SplitSpec{Mode: libricore.SplitModePerChapter, Level: libricore.LevelChapter}
	recipe.Output.Location = libricore.OutputLocation{Mode: libricore.OutputLocationCustom, Path: outDir}

	b.Run("MetadataFastPath", func(b *testing.B) {
		b.ResetTimer()
		for range b.N {
			plan, handled, err := pipeline.PreviewPlanFromChapters(ctx, input, recipe)
			if err != nil || !handled || len(plan.Files) != totalChapters {
				b.Fatalf("unexpected fast plan: handled=%v files=%d err=%v", handled, len(plan.Files), err)
			}
		}
	})

	b.Run("FullInspectAndPreviewPlan", func(b *testing.B) {
		b.ResetTimer()
		for range b.N {
			sess, err := pipeline.InspectChapters(ctx, input)
			if err != nil {
				b.Fatal(err)
			}
			plan, err := sess.PreviewPlan(ctx, recipe, nil, nil)
			_ = sess.Close()
			if err != nil || len(plan.Files) != totalChapters {
				b.Fatalf("unexpected full plan: files=%d err=%v", len(plan.Files), err)
			}
		}
	})
}
