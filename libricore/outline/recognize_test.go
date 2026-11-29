package outline_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"librikit/libricore"
	"librikit/libricore/libritest"
	"librikit/libricore/outline"
	"librikit/libricore/outline/builtin"
	"librikit/libricore/textio"
)

func openDocFromString(t *testing.T, content string) *textio.Document {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, "sample.txt")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatalf("write sample: %v", err)
	}
	doc, err := textio.Open(context.Background(), p, textio.OpenOptions{CacheDir: dir})
	if err != nil {
		t.Fatalf("textio.Open: %v", err)
	}
	t.Cleanup(func() { _ = doc.Close() })
	return doc
}

func hasDiag(diags []libricore.Diagnostic, code string) bool {
	for _, d := range diags {
		if d.Code == code {
			return true
		}
	}
	return false
}

func TestRecognizeGapHuntAndMissingOrdinalDiagnostics(t *testing.T) {
	// 第 4 章被跳过（报告 ordinal_gap），第 7 章行首有杂字符（回扫补回并报告 recovered）。
	text, _ := libritest.GenerateBook(libritest.BookOptions{
		Style:            libritest.StyleCNChapter,
		Chapters:         10,
		SkipChapterIndex: 4,
		CorruptChapter:   7,
	})
	doc := openDocFromString(t, text)

	out, err := outline.Recognize(context.Background(), doc, libricore.RecognitionSpec{
		Mode: libricore.RecognitionModeAuto,
	}, outline.RecognizeOptions{})
	if err != nil {
		t.Fatalf("Recognize failed: %v", err)
	}
	libritest.AssertOutlineInvariants(t, doc, out)

	if !hasDiag(out.Diagnostics, libricore.DiagOutlineOrdinalGap) {
		t.Fatalf("expected ordinal_gap diagnostic for skipped chapter 4, got %+v", out.Diagnostics)
	}
	if !hasDiag(out.Diagnostics, libricore.DiagOutlineRecovered) {
		t.Fatalf("expected recovered diagnostic for corrupted chapter 7, got %+v", out.Diagnostics)
	}
	foundCh7 := false
	for _, n := range out.Nodes {
		if n.Title.Ordinal != nil && *n.Title.Ordinal == 7 {
			foundCh7 = true
			if !strings.HasSuffix(n.RuleID, "#hunt") || n.Confidence != 0.7 {
				t.Fatalf("recovered ch7 metadata unexpected: ruleId=%s conf=%v", n.RuleID, n.Confidence)
			}
		}
	}
	if !foundCh7 {
		t.Fatal("chapter 7 was not recovered by gap hunt")
	}
}

func TestRecognizeDenoiseDiagnosticsAndNoHeading(t *testing.T) {
	// 1. 无标题文档 -> full_text + outline.no_heading
	plain := openDocFromString(t, "这是一段完全没有章节标题的纯散文。\n山川湖海，日落月升，静谧安宁。\n")
	plainOut, err := outline.Recognize(context.Background(), plain, libricore.RecognitionSpec{Mode: libricore.RecognitionModeAuto}, outline.RecognizeOptions{})
	if err != nil {
		t.Fatalf("Recognize plain failed: %v", err)
	}
	libritest.AssertOutlineInvariants(t, plain, plainOut)
	if len(plainOut.Nodes) != 1 || plainOut.Nodes[0].Kind != libricore.NodeFullText || !hasDiag(plainOut.Diagnostics, libricore.DiagOutlineNoHeading) {
		t.Fatalf("expected single full_text with no_heading, got nodes=%d diags=%+v", len(plainOut.Nodes), plainOut.Diagnostics)
	}

	// 2. 重复标题 + 过短正文 + 作者感言
	rich := strings.Join([]string{
		"第1章 启程",
		strings.Repeat("正文内容展开故事剧情，人物陆续登场并推进主线。", 6),
		"第2章 启程",
		"短。",
		"第2章 启程",
		strings.Repeat("正文继续推进，山风呼啸而过，众人穿过峡谷抵达古镇。", 6),
		"第3章 请假感言",
		"各位读者大家好，我今天有点发烧，明天一定恢复更新，谢谢大家的月票订阅支持！",
		"第4章 归途",
		strings.Repeat("夜色降临，篝火燃起，长夜漫谈之后众人整装待发。", 6),
	}, "\n")
	doc := openDocFromString(t, rich)
	out, err := outline.Recognize(context.Background(), doc, libricore.RecognitionSpec{Mode: libricore.RecognitionModeAuto}, outline.RecognizeOptions{})
	if err != nil {
		t.Fatalf("Recognize rich failed: %v", err)
	}
	libritest.AssertOutlineInvariants(t, doc, out)
	for _, wantCode := range []string{
		libricore.DiagOutlineDuplicateTitle,
		libricore.DiagOutlineTinyChapter,
		libricore.DiagOutlineAuthorNote,
	} {
		if !hasDiag(out.Diagnostics, wantCode) {
			t.Errorf("missing expected diagnostic %s in %+v", wantCode, out.Diagnostics)
		}
	}
}

func TestRecognizeDerivedRuleAndCustomTemplate(t *testing.T) {
	// 自推导规则识别非标格式 "LOG-001 观测记录"
	text, want := libritest.GenerateBook(libritest.BookOptions{
		Style:    libritest.StyleCustomDash,
		Chapters: 8,
	})
	doc := openDocFromString(t, text)
	out, err := outline.Recognize(context.Background(), doc, libricore.RecognitionSpec{Mode: libricore.RecognitionModeAuto}, outline.RecognizeOptions{})
	if err != nil {
		t.Fatalf("Recognize auto derived failed: %v", err)
	}
	if out.Rule.Winner.RuleID != "auto:derived" {
		t.Fatalf("expected winner auto:derived, got %s", out.Rule.Winner.RuleID)
	}
	f1 := libritest.ComputeHeadingF1(out.Nodes, want)
	if f1.F1 < 0.99 {
		t.Fatalf("expected auto:derived F1 >= 0.99, got %+v", f1)
	}

	// 手动简易模板模式
	manualOut, err := outline.Recognize(context.Background(), doc, libricore.RecognitionSpec{
		Mode: libricore.RecognitionModeManual,
		Custom: &libricore.CustomRuleSpec{
			Syntax:  libricore.RuleSyntaxTemplate,
			Pattern: "LOG-*",
		},
	}, outline.RecognizeOptions{})
	if err != nil {
		t.Fatalf("Recognize manual template failed: %v", err)
	}
	if gotF1 := libritest.ComputeHeadingF1(manualOut.Nodes, want); gotF1.F1 < 0.99 {
		t.Fatalf("manual template F1 = %+v", gotF1)
	}
}

func TestCompileDispositionsPreservesExcludeGapsAndRejectsDangling(t *testing.T) {
	text, _ := libritest.GenerateBook(libritest.BookOptions{
		Style:          libritest.StyleCNChapter,
		Chapters:       4,
		IncludePreface: true,
	})
	doc := openDocFromString(t, text)
	out, err := outline.Recognize(context.Background(), doc, libricore.RecognitionSpec{Mode: libricore.RecognitionModeAuto}, outline.RecognizeOptions{})
	if err != nil {
		t.Fatalf("Recognize failed: %v", err)
	}
	// 节点：n0001(front_matter:include), n0002(ch1), n0003(ch2), n0004(ch3), n0005(ch4)
	if len(out.Nodes) != 5 {
		t.Fatalf("expected 5 nodes, got %d", len(out.Nodes))
	}
	if out.Nodes[0].Kind != libricore.NodeFrontMatter || out.Nodes[0].Disposition != libricore.DispositionInclude {
		t.Fatalf("expected front_matter to default to include, got kind=%s disp=%s", out.Nodes[0].Kind, out.Nodes[0].Disposition)
	}

	// 默认不传 edits 时：卷首独立保留，不污染第一章！
	defaultUnits, err := outline.Compile(out, nil)
	if err != nil {
		t.Fatalf("Compile default failed: %v", err)
	}
	if len(defaultUnits) != 5 || defaultUnits[0].Kind != libricore.NodeFrontMatter || defaultUnits[1].Title.Line != out.Nodes[1].Title.Line {
		t.Fatalf("expected independent front_matter unit before ch1, got %d units", len(defaultUnits))
	}

	// 关键回归：front_matter(attach_next) + ch1(include) -> ch2(exclude) -> ch3(attach_previous) 绝不能吞回 ch2！
	excl := libricore.DispositionExclude
	attPrev := libricore.DispositionAttachPrevious
	attNext := libricore.DispositionAttachNext
	renamed := "第一章 改名后"
	units, err := outline.Compile(out, libricore.Dispositions{
		out.Nodes[0].ID: {Disposition: &attNext},
		out.Nodes[1].ID: {TitleOverride: &renamed},
		out.Nodes[2].ID: {Disposition: &excl},
		out.Nodes[3].ID: {Disposition: &attPrev},
	})
	if err != nil {
		t.Fatalf("Compile failed: %v", err)
	}
	if len(units) != 2 {
		t.Fatalf("expected 2 compiled units, got %d", len(units))
	}
	if units[0].Title.Display != renamed {
		t.Fatalf("expected renamed title %q, got %q", renamed, units[0].Title.Display)
	}
	// units[0] 必须由两段不连续区间组成：[front_matter+ch1] 与 [ch3]，总字节严格等于总内容减去 ch2 和 ch4！
	if len(units[0].Ranges) != 2 {
		t.Fatalf("expected 2 disjoint ranges around excluded ch2, got %+v", units[0].Ranges)
	}
	wantSum := out.Content.Bytes() - out.Nodes[2].Range.Bytes()
	gotSum := units[0].TotalBytes() + units[1].TotalBytes()
	if gotSum != wantSum {
		t.Fatalf("byte conservation violated: got=%d want=%d", gotSum, wantSum)
	}

	// 悬空 attach_next 末尾报错。
	_, err = outline.Compile(out, libricore.Dispositions{
		out.Nodes[4].ID: {Disposition: &attNext},
	})
	if !errors.Is(err, &libricore.Error{Code: libricore.CodePlanDanglingAttach}) {
		t.Fatalf("expected plan.dangling_attach for trailing attach_next, got %v", err)
	}

	// attach_next 紧跟 exclude 报错。
	_, err = outline.Compile(out, libricore.Dispositions{
		out.Nodes[0].ID: {Disposition: &attNext},
		out.Nodes[1].ID: {Disposition: &excl},
	})
	if !errors.Is(err, &libricore.Error{Code: libricore.CodePlanDanglingAttach}) {
		t.Fatalf("expected plan.dangling_attach for attach_next -> exclude, got %v", err)
	}
}

func TestRecognizeCombinedAndDecimalChaptersNoFalseGap(t *testing.T) {
	body := strings.Repeat("正文内容展开故事主线，人物行动清晰而连贯。", 8)
	text := strings.Join([]string{
		"书名：合章测试小说",
		"作者：测试作者",
		"",
		"第8章 启程",
		body,
		"第9章 试炼",
		body,
		"第10-11章 决战合章",
		body,
		"第12章 凯旋",
		body,
		"第12.5章 幕间插曲",
		body,
		"第13章尾声开启",
		body,
	}, "\n") + "\n"

	doc := openDocFromString(t, text)
	out, err := outline.Recognize(context.Background(), doc, libricore.RecognitionSpec{Mode: libricore.RecognitionModeAuto}, outline.RecognizeOptions{})
	if err != nil {
		t.Fatalf("Recognize failed: %v", err)
	}
	libritest.AssertOutlineInvariants(t, doc, out)

	// 1 front_matter + 6 chapters = 7 nodes
	if len(out.Nodes) != 7 {
		t.Fatalf("expected 7 nodes (front_matter + 6 chapters), got %d: %+v", len(out.Nodes), out.Nodes)
	}
	if out.Nodes[0].Kind != libricore.NodeFrontMatter || out.Nodes[0].Disposition != libricore.DispositionInclude {
		t.Fatalf("expected independent front_matter, got %+v", out.Nodes[0])
	}
	combined := out.Nodes[3]
	if combined.Title.Ordinal == nil || *combined.Title.Ordinal != 10 || combined.Title.OrdinalEnd == nil || *combined.Title.OrdinalEnd != 11 {
		t.Fatalf("expected combined chapter ordinal 10..11, got %+v", combined.Title)
	}
	if hasDiag(out.Diagnostics, libricore.DiagOutlineOrdinalGap) {
		t.Fatalf("unexpected ordinal_gap diagnostic for combined chapter 10-11: %+v", out.Diagnostics)
	}
	if hasDiag(out.Diagnostics, libricore.DiagOutlineOrdinalReorder) {
		t.Fatalf("unexpected ordinal_reorder diagnostic for decimal chapter 12.5: %+v", out.Diagnostics)
	}
	if hasDiag(out.Diagnostics, libricore.DiagOutlineSuspiciousTitle) {
		t.Fatalf("unexpected suspicious_title diagnostic for combined/decimal chapter: %+v", out.Diagnostics)
	}
}

func TestRecognizeCancelNoGoroutineLeak(t *testing.T) {
	text := libritest.GenerateLargeBook(512 * 1024)
	doc := openDocFromString(t, text)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := outline.Recognize(ctx, doc, libricore.RecognitionSpec{Mode: libricore.RecognitionModeAuto}, outline.RecognizeOptions{})
	if !errors.Is(err, &libricore.Error{Code: libricore.CodeCanceled}) {
		t.Fatalf("expected canceled error, got %v", err)
	}
	libritest.AssertNoGoroutineLeak(t)
}

func FuzzRecognizeNoPanic(f *testing.F) {
	f.Add("第一章 启程\n正文内容。\n第二章 归途\n尾声。")
	f.Add("1. 初见\n2. 离别\n2. 离别（下）\n")
	f.Add("===\n【序章】\n第0章\n第9999999章\n")

	dir := f.TempDir()
	f.Fuzz(func(t *testing.T, text string) {
		if len(text) == 0 || len(text) > 64*1024 {
			return
		}
		p := filepath.Join(dir, "fuzz.txt")
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		doc, err := textio.Open(context.Background(), p, textio.OpenOptions{CacheDir: dir})
		if err != nil {
			return
		}
		defer func() { _ = doc.Close() }()
		out, err := outline.Recognize(context.Background(), doc, libricore.RecognitionSpec{Mode: libricore.RecognitionModeAuto}, outline.RecognizeOptions{})
		if err != nil {
			return
		}
		if vErr := out.Validate(); vErr != nil {
			t.Fatalf("invalid outline on fuzz input: %v", vErr)
		}
	})
}

func TestRecognitionHonorsDisabledBuiltinOverrides(t *testing.T) {
	ctx := context.Background()
	doc := openDocFromString(t, "第一章 启程\n甲乙丙丁。\n第二章 归途\n戊己庚辛。\n")
	rules := builtin.Rules()
	for i := range rules {
		rules[i].Enabled = false
	}
	out, err := outline.Recognize(ctx, doc, libricore.DefaultRecipe().Recognition, outline.RecognizeOptions{ExtraRules: rules})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Nodes) != 1 || out.Nodes[0].Kind != libricore.NodeFullText {
		t.Fatalf("disabled builtin rules still found headings: %+v", out.Nodes)
	}
}
