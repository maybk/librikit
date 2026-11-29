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
	"librikit/libricore/textio"
)

func TestPreviewOutputWithCleanAndManualSplits(t *testing.T) {
	dir := t.TempDir()
	srcPath := filepath.Join(dir, "sanguo.txt")
	body := strings.Join([]string{
		"第一章 桃园结义",
		"求收藏求推荐求月票",
		"　　宴桃园豪杰三结义。",
		"手工分界 斩黄巾英雄首立功",
		"　　英雄起兵平乱。",
		"第二章 翼德怒鞭督邮",
		"　　张翼德怒鞭督邮。",
	}, "\n") + "\n"
	if err := os.WriteFile(srcPath, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	sess, err := pipeline.Inspect(context.Background(), pipeline.Input{
		Path:     srcPath,
		CacheDir: filepath.Join(dir, "cache"),
	}, libricore.RecognitionSpec{Mode: libricore.RecognitionModeAuto}, nil)
	if err != nil {
		t.Fatalf("Inspect: %v", err)
	}
	defer func() { _ = sess.Close() }()

	// 在第 3 行（0-based）手工拆章，并启用会删行的广告清洗（删除第 1 行导致行号整体前移）。
	if _, err := sess.ApplyManualSplits([]libricore.ManualSplit{
		{Line: 3, Title: "手工新章 斩黄巾", Level: libricore.LevelChapter},
	}); err != nil {
		t.Fatalf("ApplyManualSplits: %v", err)
	}

	recipe := libricore.DefaultRecipe()
	recipe.Clean = libricore.CleanSpec{
		Rules: []libricore.CleanRuleSpec{
			{Ref: clean.RuleAdLines, Enabled: true},
		},
	}
	recipe.Split = libricore.SplitSpec{Mode: libricore.SplitModePerChapter, Level: libricore.LevelChapter}
	bookTitle := true
	recipe.Output = libricore.OutputSpec{
		Format:     libricore.FormatMarkdown,
		Encoding:   textio.CharsetGB18030,
		LineEnding: libricore.LineEndingCRLF,
		Markdown: &libricore.MarkdownOutputSpec{
			BookTitle:   bookTitle,
			SeparateTOC: true,
		},
		Location: libricore.OutputLocation{
			Mode: libricore.OutputLocationCustom,
			Path: filepath.Join(dir, "out"),
		},
	}

	plan, err := sess.PreviewPlan(context.Background(), recipe, nil, nil)
	if err != nil {
		t.Fatalf("PreviewPlan: %v", err)
	}
	// 3 个章节文件 + 1 个独立目录文件。
	if len(plan.Files) != 4 {
		t.Fatalf("expected 4 planned files (3 chapters + TOC), got %d: %+v", len(plan.Files), plan.Files)
	}
	if len(plan.Files[1].NodeIDs) == 0 {
		t.Fatalf("expected NodeIDs populated on planned file: %+v", plan.Files[1])
	}

	// 实时预览第 2 个输出文件（手工拆出的章节，且经过清洗重映射 + GB18030 配置仍应返回合法 UTF-8 预览）。
	outPrev, err := sess.PreviewOutput(context.Background(), recipe, nil, nil, 2, false, pipeline.MaxOutputPreviewBytes)
	if err != nil {
		t.Fatalf("PreviewOutput file 2: %v", err)
	}
	if outPrev.Encoding != textio.CharsetGB18030 || outPrev.LineEnding != libricore.LineEndingCRLF {
		t.Fatalf("unexpected export target metadata: %+v", outPrev)
	}
	if !strings.Contains(outPrev.Text, "## 手工新章 斩黄巾") || !strings.Contains(outPrev.Text, "英雄起兵平乱") {
		t.Fatalf("expected cleaned & manually split markdown preview, got:\n%s", outPrev.Text)
	}
	if strings.Contains(outPrev.Text, "求收藏") {
		t.Fatalf("expected ad line removed from output preview, got:\n%s", outPrev.Text)
	}

	// 预览独立目录文件。
	tocPrev, err := sess.PreviewOutput(context.Background(), recipe, nil, nil, 0, true, pipeline.MaxOutputPreviewBytes)
	if err != nil {
		t.Fatalf("PreviewOutput TOC: %v", err)
	}
	if !tocPrev.IsTOC || !strings.Contains(tocPrev.Text, "手工新章 斩黄巾") {
		t.Fatalf("unexpected TOC preview: %+v", tocPrev)
	}

	// 验证极小 maxBytes 截断早停且不产生非法 UTF-8。
	truncPrev, err := sess.PreviewOutput(context.Background(), recipe, nil, nil, 2, false, 24)
	if err != nil {
		t.Fatalf("PreviewOutput truncated: %v", err)
	}
	if !truncPrev.Truncated || len(truncPrev.Text) > 24 {
		t.Fatalf("expected truncated preview <= 24 bytes, got truncated=%v len=%d", truncPrev.Truncated, len(truncPrev.Text))
	}
}
