package pipeline_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"librikit/libricore"
	"librikit/libricore/clean"
	"librikit/libricore/libritest"
	"librikit/libricore/merge"
	"librikit/libricore/pipeline"
	"librikit/libricore/textio"
)

func TestPipelinePreviewMatchesExecuteAndDeterminism(t *testing.T) {
	dir := t.TempDir()
	text, _ := libritest.GenerateBook(libritest.BookOptions{
		Style:          libritest.StyleCNChapter,
		Chapters:       10,
		Volumes:        2,
		IncludePreface: true,
		IncludeSpecial: true,
	})
	srcPath := filepath.Join(dir, "星海传奇.txt")
	if err := os.WriteFile(srcPath, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}

	sess, err := pipeline.Inspect(context.Background(), pipeline.Input{
		Path:     srcPath,
		CacheDir: filepath.Join(dir, "cache"),
	}, libricore.RecognitionSpec{Mode: libricore.RecognitionModeAuto}, nil)
	if err != nil {
		t.Fatalf("Inspect failed: %v", err)
	}
	defer func() { _ = sess.Close() }()

	outDir1 := filepath.Join(dir, "out1")
	outDir2 := filepath.Join(dir, "out2")

	recipe := libricore.DefaultRecipe()
	recipe.Clean = clean.DefaultSpec()
	recipe.Split = libricore.SplitSpec{Mode: libricore.SplitModeEveryN, N: 4}
	recipe.Output.Format = libricore.FormatMarkdown
	recipe.Output.LineEnding = libricore.LineEndingLF
	recipe.Output.Markdown.SeparateTOC = true
	recipe.Output.Markdown.InlineTOC = true
	recipe.Output.Markdown.Anchors = libricore.MarkdownAnchorExplicit
	recipe.Output.Naming.Template = "{name}_{index:3}"
	recipe.Output.Location = libricore.OutputLocation{Mode: libricore.OutputLocationCustom, Path: outDir1}

	preview, err := sess.PreviewPlan(context.Background(), recipe, nil, nil)
	if err != nil {
		t.Fatalf("PreviewPlan failed: %v", err)
	}
	if len(preview.Files) < 4 {
		t.Fatalf("expected >= 4 files (segments + TOC), got %d", len(preview.Files))
	}

	var lastPct int
	res1, err := sess.Execute(context.Background(), recipe, nil, nil, func(ev pipeline.ProgressEvent) {
		if ev.Progress < lastPct {
			t.Errorf("progress went backwards: %d -> %d", lastPct, ev.Progress)
		}
		lastPct = ev.Progress
	})
	if err != nil {
		t.Fatalf("Execute #1 failed: %v", err)
	}
	if lastPct != 100 {
		t.Fatalf("expected final progress 100, got %d", lastPct)
	}
	if len(res1.Files) != len(preview.Files) {
		t.Fatalf("executed files count %d != preview %d", len(res1.Files), len(preview.Files))
	}
	for i := range preview.Files {
		if res1.Files[i].FileName != preview.Files[i].FileName {
			t.Fatalf("file[%d] name %q != preview %q", i, res1.Files[i].FileName, preview.Files[i].FileName)
		}
	}

	// 同输入、同配方二次执行必须逐字节完全一致（确定性不变量）。
	recipe.Output.Location.Path = outDir2
	res2, err := sess.Execute(context.Background(), recipe, nil, nil, nil)
	if err != nil {
		t.Fatalf("Execute #2 failed: %v", err)
	}
	for i := range res1.Files {
		b1, err1 := os.ReadFile(res1.Files[i].Path)
		b2, err2 := os.ReadFile(res2.Files[i].Path)
		if err1 != nil || err2 != nil || !bytes.Equal(b1, b2) {
			t.Fatalf("determinism mismatch on file %s", res1.Files[i].FileName)
		}
	}
}

func TestPipelineMarkdownToTXTAndMergeWorkflow(t *testing.T) {
	dir := t.TempDir()
	mdPath1 := filepath.Join(dir, "01.md")
	mdPath2 := filepath.Join(dir, "02.md")
	if err := os.WriteFile(mdPath1, []byte("# 第一章 序幕\n\n这是**粗体**与[链接](https://example.com)正文。\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mdPath2, []byte("# 第二章 终幕\n\n故事落幕于星海深处。\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	sess, err := pipeline.InspectMerge(context.Background(), pipeline.MergeInput{
		Name: "合并书",
		Files: []merge.InputFile{
			{Path: mdPath1},
			{Path: mdPath2},
		},
		Options:  merge.Options{HeadingMode: merge.HeadingNone, BlankLinesBetween: 1},
		CacheDir: filepath.Join(dir, "cache"),
	}, libricore.RecognitionSpec{
		Mode:             libricore.RecognitionModeAuto,
		MarkdownHeadings: libricore.MarkdownHeadingsUseSource,
	}, nil)
	if err != nil {
		t.Fatalf("InspectMerge failed: %v", err)
	}
	defer func() { _ = sess.Close() }()

	if len(sess.Outline().Nodes) != 2 {
		t.Fatalf("expected 2 markdown headings from goldmark AST, got %d", len(sess.Outline().Nodes))
	}

	recipe := libricore.DefaultRecipe()
	recipe.Output.Format = libricore.FormatTXT
	recipe.Output.Encoding = textio.CharsetUTF8
	recipe.Output.LineEnding = libricore.LineEndingLF
	recipe.Output.Location = libricore.OutputLocation{Mode: libricore.OutputLocationCustom, Path: filepath.Join(dir, "txt_out")}

	res, err := sess.Execute(context.Background(), recipe, nil, nil, nil)
	if err != nil {
		t.Fatalf("Execute MD->TXT failed: %v", err)
	}
	if len(res.Files) != 1 {
		t.Fatalf("expected 1 merged txt output, got %d", len(res.Files))
	}
	raw, err := os.ReadFile(res.Files[0].Path)
	if err != nil {
		t.Fatal(err)
	}
	txt := string(raw)
	if strings.Contains(txt, "**") || strings.Contains(txt, "https://example.com") || !strings.Contains(txt, "这是粗体与链接正文。") {
		t.Fatalf("expected markdown syntax stripped in TXT output, got:\n%s", txt)
	}
}

func TestPipelineCleanRemapsFrontMatterDuplicateTitlesAndMatchedNodeIDs(t *testing.T) {
	dir := t.TempDir()
	raw := strings.Join([]string{
		"卷首版权声明   ",
		"第一章 启程",
		"主角踏上旅途，寻找星辰碎片。   ",
		"番外",
		"第一篇番外保留，含星辰线索。",
		"番外",
		"第二篇番外排除，不应出现在结果中。",
	}, "\n") + "\n"
	srcPath := filepath.Join(dir, "dup.txt")
	if err := os.WriteFile(srcPath, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}

	sess, err := pipeline.Inspect(context.Background(), pipeline.Input{
		Path:     srcPath,
		CacheDir: filepath.Join(dir, "cache"),
	}, libricore.RecognitionSpec{Mode: libricore.RecognitionModeAuto}, nil)
	if err != nil {
		t.Fatalf("Inspect failed: %v", err)
	}
	defer func() { _ = sess.Close() }()

	nodes := sess.Outline().Nodes
	if len(nodes) != 4 || nodes[0].Kind != libricore.NodeFrontMatter {
		t.Fatalf("expected [front_matter, ch1, extra1, extra2], got %+v", nodes)
	}

	excl := libricore.DispositionExclude
	edits := libricore.Dispositions{
		nodes[0].ID: {Disposition: &excl}, // 排除卷首（Display 为空）
		nodes[3].ID: {Disposition: &excl}, // 仅排除第二个重名「番外」
	}

	recipe := libricore.DefaultRecipe()
	recipe.Clean = clean.DefaultSpec() // 行尾空格将触发真实清洗重写与目录重映射
	recipe.Filter = &libricore.FilterSpec{
		Operator: libricore.FilterOperatorAND,
		Conditions: []libricore.FilterCondition{
			{Match: libricore.FilterMatchContains, Scope: libricore.FilterScopeBody, Keyword: "星辰"},
		},
	}
	recipe.Output.Location = libricore.OutputLocation{Mode: libricore.OutputLocationCustom, Path: filepath.Join(dir, "out")}

	preview, err := sess.PreviewPlan(context.Background(), recipe, edits, nil)
	if err != nil {
		t.Fatalf("PreviewPlan failed: %v", err)
	}
	if len(preview.MatchedNodeIDs) != 2 || preview.MatchedNodeIDs[0] != nodes[1].ID || preview.MatchedNodeIDs[1] != nodes[2].ID {
		t.Fatalf("unexpected matchedNodeIds: %+v", preview.MatchedNodeIDs)
	}

	res, err := sess.Execute(context.Background(), recipe, edits, nil, nil)
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	outBytes, err := os.ReadFile(res.Files[0].Path)
	if err != nil {
		t.Fatal(err)
	}
	got := string(outBytes)
	if strings.Contains(got, "卷首版权声明") {
		t.Fatalf("excluded front_matter leaked after clean remap:\n%s", got)
	}
	if !strings.Contains(got, "第一篇番外保留") || strings.Contains(got, "第二篇番外排除") {
		t.Fatalf("duplicate title remap failed:\n%s", got)
	}
}

func TestPipelineDefaultRecipeAutoNamingAcrossSplitModesAndVolumes(t *testing.T) {
	dir := t.TempDir()
	body := strings.Repeat("这是用于验证默认命名策略和卷首独立拆分的正文内容。", 6)
	raw := strings.Join([]string{
		"书名：示例长篇",
		"作者：测试作者",
		"",
		"第一卷 启程",
		"",
		"第一章 启程，踏入新境？",
		body,
		"第二章 风雨同舟",
		body,
		"第二卷 风起",
		"",
		"第一章 新的开始",
		body,
		"第2-3章 终极合章",
		body,
	}, "\n") + "\n"
	srcPath := filepath.Join(dir, "示例长篇.txt")
	if err := os.WriteFile(srcPath, []byte(raw), 0o600); err != nil {
		t.Fatal(err)
	}

	sess, err := pipeline.Inspect(context.Background(), pipeline.Input{
		Path:     srcPath,
		CacheDir: filepath.Join(dir, "cache"),
	}, libricore.RecognitionSpec{Mode: libricore.RecognitionModeAuto}, nil)
	if err != nil {
		t.Fatalf("Inspect failed: %v", err)
	}
	defer func() { _ = sess.Close() }()

	// 1. DefaultRecipe 切到逐章（扁平）：不论单卷多卷默认统一为 {index}_{title}，卷首独立为 000_前言.txt，清爽整齐且不重名。
	recFlat := libricore.DefaultRecipe()
	recFlat.Split = libricore.SplitSpec{Mode: libricore.SplitModePerChapter, Level: libricore.LevelChapter}
	recFlat.Output.Location = libricore.OutputLocation{Mode: libricore.OutputLocationCustom, Path: filepath.Join(dir, "out_flat")}

	prevFlat, err := sess.PreviewPlan(context.Background(), recFlat, nil, nil)
	if err != nil {
		t.Fatalf("PreviewPlan flat err: %v", err)
	}
	wantFlat := []string{
		"000_前言.txt",
		"001_第一章 启程，踏入新境？.txt",
		"002_第二章 风雨同舟.txt",
		"003_第一章 新的开始.txt",
		"004_第2-3章 终极合章.txt",
	}
	if len(prevFlat.Files) != len(wantFlat) {
		t.Fatalf("flat files count = %d, want %d: %+v", len(prevFlat.Files), len(wantFlat), prevFlat.Files)
	}
	for i, w := range wantFlat {
		if prevFlat.Files[i].FileName != w {
			t.Fatalf("flat file[%d] = %q, want %q", i, prevFlat.Files[i].FileName, w)
		}
	}

	// 验证第一章文件内容干净，不含卷首书名作者！
	resFlat, err := sess.Execute(context.Background(), recFlat, nil, nil, nil)
	if err != nil {
		t.Fatalf("Execute flat err: %v", err)
	}
	ch1Bytes, err := os.ReadFile(resFlat.Files[1].Path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(ch1Bytes), "作者：测试作者") || !strings.HasPrefix(string(ch1Bytes), "第一章") {
		t.Fatalf("chapter 1 should not contain front_matter:\n%s", string(ch1Bytes))
	}

	// 2. 开启可选「按卷建子目录」：按卷分组目录，文件名默认仍保持统一 {index}_{title}。
	recVolDir := libricore.DefaultRecipe()
	recVolDir.Split = libricore.SplitSpec{Mode: libricore.SplitModePerChapter, Level: libricore.LevelChapter, GroupByVolume: true}
	recVolDir.Output.Location = libricore.OutputLocation{Mode: libricore.OutputLocationCustom, Path: filepath.Join(dir, "out_voldir")}

	resVolDir, err := sess.Execute(context.Background(), recVolDir, nil, nil, nil)
	if err != nil {
		t.Fatalf("Execute voldir err: %v", err)
	}
	wantVolDir := []string{
		"000_前言.txt",
		"01_第一卷 启程/001_第一章 启程，踏入新境？.txt",
		"01_第一卷 启程/002_第二章 风雨同舟.txt",
		"02_第二卷 风起/003_第一章 新的开始.txt",
		"02_第二卷 风起/004_第2-3章 终极合章.txt",
	}
	for i, w := range wantVolDir {
		if resVolDir.Files[i].FileName != w {
			t.Fatalf("voldir file[%d] = %q, want %q", i, resVolDir.Files[i].FileName, w)
		}
	}

	// 3. 每 N 章（N=2 扁平）：命名形如 001_第一章~第二章.txt、002_第一章~第2-3章.txt；N=1 与逐章一致。
	recEvery2 := libricore.DefaultRecipe()
	recEvery2.Split = libricore.SplitSpec{Mode: libricore.SplitModeEveryN, N: 2}
	recEvery2.Output.Location = libricore.OutputLocation{Mode: libricore.OutputLocationCustom, Path: filepath.Join(dir, "out_every2")}
	prevEvery2, err := sess.PreviewPlan(context.Background(), recEvery2, nil, nil)
	if err != nil {
		t.Fatalf("PreviewPlan every2 err: %v", err)
	}
	wantEvery2 := []string{
		"000_前言.txt",
		"001_第一章~第二章.txt",
		"002_第一章~第2-3章.txt",
	}
	if len(prevEvery2.Files) != len(wantEvery2) {
		t.Fatalf("every2 count = %d, want %d: %+v", len(prevEvery2.Files), len(wantEvery2), prevEvery2.Files)
	}
	for i, w := range wantEvery2 {
		if prevEvery2.Files[i].FileName != w {
			t.Fatalf("every2 file[%d] = %q, want %q", i, prevEvery2.Files[i].FileName, w)
		}
	}
}

func TestPipelineSeparateTOCFilenameFollowsBookLanguage(t *testing.T) {
	cases := []struct {
		name     string
		fileName string
		content  string
		wantTOC  string
	}{
		{
			name:     "chinese",
			fileName: "星海漫游.txt",
			content:  "第一章 启航\n内容。\n\n第二章 归途\n内容。\n",
			wantTOC:  "星海漫游_目录.md",
		},
		{
			name:     "english",
			fileName: "Starlight.txt",
			content:  "Chapter 1 Arrival\nSome harbor story.\n\nChapter 2 Beacon\nMore story.\n",
			wantTOC:  "Starlight_TOC.md",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			src := filepath.Join(dir, tc.fileName)
			if err := os.WriteFile(src, []byte(tc.content), 0o600); err != nil {
				t.Fatal(err)
			}
			sess, err := pipeline.Inspect(context.Background(), pipeline.Input{
				Path:     src,
				CacheDir: filepath.Join(dir, "cache"),
			}, libricore.RecognitionSpec{Mode: libricore.RecognitionModeAuto}, nil)
			if err != nil {
				t.Fatalf("Inspect failed: %v", err)
			}
			defer func() { _ = sess.Close() }()

			recipe := libricore.DefaultRecipe()
			recipe.Output.Format = libricore.FormatMarkdown
			recipe.Output.Markdown = &libricore.MarkdownOutputSpec{SeparateTOC: true}
			recipe.Output.Location = libricore.OutputLocation{
				Mode: libricore.OutputLocationCustom,
				Path: filepath.Join(dir, "out"),
			}

			plan, err := sess.PreviewPlan(context.Background(), recipe, nil, nil)
			if err != nil {
				t.Fatalf("PreviewPlan failed: %v", err)
			}
			var gotTOC string
			for _, f := range plan.Files {
				if f.IsTOC {
					gotTOC = f.FileName
				}
			}
			if gotTOC != tc.wantTOC {
				t.Fatalf("TOC fileName = %q, want %q", gotTOC, tc.wantTOC)
			}
		})
	}
}
