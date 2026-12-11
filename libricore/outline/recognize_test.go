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

	if !hasDiag(out.Diagnostics, libricore.DiagOutlineRecovered) {
		t.Fatalf("expected recovered diagnostic for corrupted chapter 7, got %+v", out.Diagnostics)
	}
	foundCh4 := false
	foundCh7 := false
	for _, n := range out.Nodes {
		if n.Title.Ordinal != nil && *n.Title.Ordinal == 4 {
			foundCh4 = true
		}
		if n.Title.Ordinal != nil && *n.Title.Ordinal == 7 {
			foundCh7 = true
			if !strings.HasSuffix(n.RuleID, "#hunt") || n.Confidence != 0.7 {
				t.Fatalf("recovered ch7 metadata unexpected: ruleId=%s conf=%v", n.RuleID, n.Confidence)
			}
		}
	}
	if foundCh4 {
		t.Fatal("skipped chapter 4 should remain absent from outline nodes")
	}
	if !foundCh7 {
		t.Fatal("chapter 7 was not recovered by gap hunt")
	}
}

func TestRecognizeNoHeadingAndRegressionGuards(t *testing.T) {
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

	// 2. 副标题包含"第"字（如"第一次相遇""世界第一"）不得被噪声表误杀；混排缺号由备选规则召回。
	body := strings.Repeat("山风掠过古道，夜色渐深，一行人策马前行探寻线索。", 8)
	mixed := strings.Join([]string{
		"第01章 启程",
		body,
		"第02章 第一次相遇",
		body,
		"第03章 世界第一",
		body,
		"04章 混排格式也能被缺号回扫召回",
		body,
		"第05章 归途",
		body,
	}, "\n")
	mixedDoc := openDocFromString(t, mixed)
	mixedOut, err := outline.Recognize(context.Background(), mixedDoc, libricore.RecognitionSpec{Mode: libricore.RecognitionModeAuto}, outline.RecognizeOptions{})
	if err != nil {
		t.Fatalf("Recognize mixed failed: %v", err)
	}
	libritest.AssertOutlineInvariants(t, mixedDoc, mixedOut)
	if len(mixedOut.Nodes) != 5 {
		t.Fatalf("expected all 5 chapters recognized (including '第一次'/'世界第一' and mixed 04章), got %d nodes: %+v", len(mixedOut.Nodes), mixedOut.Nodes)
	}

	// 3. 极大文档仅命中 2 章时不得因 Coverage/Continuity 漏洞拿到 >= 0.5 的虚假高分。
	hugeBody := strings.Repeat("长篇正文段落持续推进人物关系与主线冲突发展，环境描写细腻完整。\n", 4000)
	sparse := "第01章 开端\n" + hugeBody + "第02章 终局\n" + hugeBody
	sparseDoc := openDocFromString(t, sparse)
	sparseOut, err := outline.Recognize(context.Background(), sparseDoc, libricore.RecognitionSpec{Mode: libricore.RecognitionModeAuto}, outline.RecognizeOptions{})
	if err != nil {
		t.Fatalf("Recognize sparse failed: %v", err)
	}
	if sparseOut.Rule.Winner.Total >= 0.5 {
		t.Fatalf("expected sparse 2-chapter huge book score < 0.5, got %+v", sparseOut.Rule.Winner)
	}
	if !hasDiag(sparseOut.Diagnostics, libricore.DiagOutlineLowStructureScore) {
		t.Fatalf("expected low_structure_score for sparse huge book, got %+v", sparseOut.Diagnostics)
	}

	// 4. 超长章内嵌从非 1 起始的纯数字子章节（如第 10 章后嵌入 11 / 12 / 13）应能被局部回扫拆出。
	medBody := strings.Repeat("故事中段节奏紧凑，主角在暗巷与对手周旋并揭开真相。\n", 220)
	var b strings.Builder
	for i := 1; i <= 10; i++ {
		b.WriteString("第" + string(rune('0'+i/10)) + string(rune('0'+i%10)) + "章 正常章\n")
		if i == 10 {
			b.WriteString(medBody)
			b.WriteString("\n11 暗夜伏兵\n" + medBody)
			b.WriteString("\n12 破局突围\n" + medBody)
			b.WriteString("\n13 黎明将至\n" + medBody)
		} else {
			b.WriteString(strings.Repeat("标准正文段落描写人物行动与对话。\n", 180))
		}
	}
	b.WriteString("第14章 后续\n" + strings.Repeat("标准正文段落描写人物行动与对话。\n", 180))
	subDoc := openDocFromString(t, b.String())
	subOut, err := outline.Recognize(context.Background(), subDoc, libricore.RecognitionSpec{Mode: libricore.RecognitionModeAuto}, outline.RecognizeOptions{})
	if err != nil {
		t.Fatalf("Recognize oversized sub-number failed: %v", err)
	}
	gotOrds := make(map[int]bool)
	for _, n := range subOut.Nodes {
		if n.Title.Ordinal != nil {
			gotOrds[*n.Title.Ordinal] = true
		}
	}
	for _, wantOrd := range []int{11, 12, 13} {
		if !gotOrds[wantOrd] {
			t.Errorf("expected oversized local resplit to recover chapter %d, got ordinals=%v", wantOrd, gotOrds)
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

func TestRecognizePartDelimiterAndAttachedEnglishChapter(t *testing.T) {
	body := strings.Repeat("The story advances steadily through clear narrative paragraphs. ", 6)
	enText := strings.Join([]string{
		"Chapter01 Dawn",
		body,
		"Chapter02 Storm",
		body,
		"Chapter03 Horizon",
		body,
	}, "\n") + "\n"
	enDoc := openDocFromString(t, enText)
	enOut, err := outline.Recognize(context.Background(), enDoc, libricore.RecognitionSpec{Mode: libricore.RecognitionModeAuto}, outline.RecognizeOptions{})
	if err != nil {
		t.Fatalf("Recognize attached English chapters: %v", err)
	}
	if len(enOut.Nodes) != 3 || enOut.Nodes[0].Title.Ordinal == nil || *enOut.Nodes[0].Title.Ordinal != 1 || *enOut.Nodes[2].Title.Ordinal != 3 {
		t.Fatalf("expected 3 chapters with ordinals 1..3 for Chapter01..03, got %+v", enOut.Nodes)
	}

	cnBody := strings.Repeat("这是足够长的一段正常故事正文内容，包含人物行动与冲突推进。", 8)
	cnText := strings.Join([]string{
		"第一部：部落之战",
		"第一章 启程",
		cnBody,
		"第二章 伏兵",
		cnBody,
	}, "\n") + "\n"
	cnDoc := openDocFromString(t, cnText)
	cnOut, err := outline.Recognize(context.Background(), cnDoc, libricore.RecognitionSpec{Mode: libricore.RecognitionModeAuto}, outline.RecognizeOptions{})
	if err != nil {
		t.Fatalf("Recognize part with delimiter: %v", err)
	}
	if len(cnOut.Nodes) != 3 || cnOut.Nodes[0].Level != libricore.LevelPart {
		t.Fatalf("expected part heading '第一部：部落之战' preserved without quantifier false kill, got %+v", cnOut.Nodes)
	}
}
