package clean_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/text/encoding/charmap"

	"librikit/libricore"
	"librikit/libricore/clean"
	"librikit/libricore/outline"
	"librikit/libricore/textio"
)

func openCleanDoc(t *testing.T, content string) *textio.Document {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, "in.txt")
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatalf("write: %v", err)
	}
	doc, err := textio.Open(context.Background(), p, textio.OpenOptions{CacheDir: dir})
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = doc.Close() })
	return doc
}

func TestCleanIdempotencyAndZeroDamageWhenDisabled(t *testing.T) {
	raw := "第一章 启程\n　　山川湖海，日落月升。\n\n\n\n　　零宽\u200B字符与尾空格   \n"
	doc := openCleanDoc(t, raw)

	// 关闭全部规则 -> 零复制、Changed=false。
	outDoc, rep, err := clean.Apply(context.Background(), doc, libricore.CleanSpec{}, t.TempDir(), clean.Options{})
	if err != nil || rep.Changed || outDoc != doc {
		t.Fatalf("expected no-op with empty rules, changed=%v sameDoc=%v err=%v", rep.Changed, outDoc == doc, err)
	}

	// 开启默认清洗执行两次 -> 第二次 Changed=false（幂等性）。
	spec := clean.DefaultSpec()
	cacheDir := t.TempDir()
	firstDoc, rep1, err := clean.Apply(context.Background(), doc, spec, cacheDir, clean.Options{})
	if err != nil || !rep1.Changed || firstDoc == doc {
		t.Fatalf("first apply expected changed=true, got changed=%v err=%v", rep1.Changed, err)
	}
	defer func() { _ = firstDoc.Close() }()

	secondDoc, rep2, err := clean.Apply(context.Background(), firstDoc, spec, cacheDir, clean.Options{})
	if err != nil {
		t.Fatalf("second apply err: %v", err)
	}
	if rep2.Changed || secondDoc != firstDoc {
		t.Fatalf("expected idempotent second clean (Changed=false), got rep2=%+v", rep2)
	}
}

func TestCleanHardWrapRecoveryAndNormalTextNoOp(t *testing.T) {
	// 1. 构造固定 ~32 字强制换行的 2 个长段落 + 标题（满宽行占比 > 70%，满足硬换行判定 60% 门槛）。
	wrapped := strings.Join([]string{
		"第一章 夜行",
		"　　长风破浪会有时直挂云帆济沧海夜色低垂江面泛起微光远处灯火闪烁",
		"众人静立船头商议明日行程与补给事宜丝毫不敢懈怠前方雾气渐渐弥漫开来",
		"风浪拍打船舷发出低沉的回响水手们迅速调整帆索确保船身平稳穿过暗礁区",
		"领航员举起铜灯仔细辨认岸边标杆嘴里轻声报出吃水深度和航道偏移角度值",
		"舵手紧握木舵稳住航向准备穿过险滩。",
		"　　黎明将至天边露出鱼肚白海鸟成群掠过桅杆水手们齐声呐喊收起锚链",
		"船队迎着朝阳驶向远方港口每个人脸上都洋溢着久违的笑意与期待之色此刻",
		"岸边商旅早已排起长队等候卸货搬运工人挥舞旗帜引导大船缓慢靠拢泊位处",
		"甲板上顿时响起一阵热烈的欢呼声大伙纷纷整理行囊准备登岸休整三日时光",
		"新的旅程正式启航。",
		"第二章 到达",
		"　　码头上人声鼎沸货箱整齐码放在仓库门前商队管事手持账簿逐一清点",
		"船长走下舷梯与港口监督握手寒暄随后带领船员前往客栈休整准备下次航行",
		"伙计端来热气腾腾的茶水和点心众人围坐一堂复盘此行所遇风浪与航线记录",
		"窗外市集喧嚣声此起彼伏远处钟楼敲响正午钟声预示着一段安稳岁月的开始",
		"一切井然有序。",
	}, "\n")

	spec := libricore.CleanSpec{
		Rules: []libricore.CleanRuleSpec{
			{Ref: clean.RuleUnwrap, Enabled: true, Params: map[string]any{"factor": 0.4}},
		},
	}
	opts := clean.Options{
		IsHeadingCandidate: func(line string) bool {
			return outline.IsCandidateLine(line, 60) && strings.HasPrefix(strings.TrimSpace(line), "第")
		},
	}

	doc := openCleanDoc(t, wrapped)
	outDoc, rep, err := clean.Apply(context.Background(), doc, spec, t.TempDir(), opts)
	if err != nil {
		t.Fatalf("Apply unwrap err: %v", err)
	}
	defer func() { _ = outDoc.Close() }()
	if !rep.Changed || outDoc.LineCount() != 5 {
		t.Fatalf("expected unwrap to collapse to 5 lines (2 headings + 3 paragraphs), got lines=%d changed=%v", outDoc.LineCount(), rep.Changed)
	}

	// 2. 正常排版文本（每段独立完整带句号）-> unwrap Hits=0。
	normal := strings.Join([]string{
		"第一章 正常排版",
		"　　第一段非常短。",
		"　　第二段很长，包含非常多的描述性文字和完整的标点符号，讲述主角在清晨醒来后前往集市采买物资的全过程，一路上遇到了许多熟人并交换了最新的消息。",
		"　　第三段中等长度，描写午后骤雨初歇时的街道景象。",
		"　　第四段只有一句话。",
		"　　第五段写晚风吹过屋檐，灯笼在廊下轻轻摇晃。",
		"　　第六段结尾。",
	}, "\n")
	normalDoc := openCleanDoc(t, normal)
	repNormal, err := clean.Preview(context.Background(), normalDoc, spec, opts)
	if err != nil {
		t.Fatalf("Preview normal unwrap err: %v", err)
	}
	if repNormal.Changed || (len(repNormal.Rules) > 0 && repNormal.Rules[0].Hits != 0) {
		t.Fatalf("normal text should not trigger unwrap, got rep=%+v", repNormal)
	}
}

func TestCleanMojibakeDetectionAndUserRules(t *testing.T) {
	// 用 UTF-8 中文按 Windows-1252/Latin-1 误解码构造真实乱码样本。
	utf8Sample := "这是一段被错误按拉丁编码打开的中文小说正文内容测试行。\n"
	garbledBytes, err := charmap.ISO8859_1.NewDecoder().Bytes([]byte(utf8Sample))
	if err != nil {
		t.Fatalf("build garble: %v", err)
	}
	garbledLine := string(garbledBytes)
	// 20 行乱码 + 20 行正常中文。
	var sb strings.Builder
	for range 20 {
		sb.WriteString(garbledLine)
	}
	for range 20 {
		sb.WriteString("　　正常中文正文段落，山河远阔，人间烟火，标点符号完整。\n")
	}

	doc := openCleanDoc(t, sb.String())
	spec := libricore.CleanSpec{
		Rules: []libricore.CleanRuleSpec{
			{Ref: clean.RuleMojibakeScan, Enabled: true, Params: map[string]any{"threshold": 4}},
		},
	}
	rep, err := clean.Preview(context.Background(), doc, spec, clean.Options{})
	if err != nil {
		t.Fatalf("Preview mojibake err: %v", err)
	}
	if rep.Changed {
		t.Fatal("mojibake-scan must be detect-only and never set Changed=true")
	}
	if len(rep.Rules) != 1 || rep.Rules[0].Hits != 20 {
		t.Fatalf("expected exactly 20 mojibake hits (100%% recall, 0%% false positive), got %+v", rep.Rules)
	}

	// 用户规则：delete-block + untilHeading + replace。
	blockText := "第一章 正文\n正文行\n作者有话说：\n求月票求订阅\n第二章 继续\nfoo 正文\n"
	bDoc := openCleanDoc(t, blockText)
	uSpec := libricore.CleanSpec{
		Rules: []libricore.CleanRuleSpec{
			{ID: "u1", Kind: clean.KindDeleteBlock, Enabled: true, Start: "作者有话说", UntilHeading: true},
			{ID: "u2", Kind: clean.KindReplace, Enabled: true, Pattern: "foo", Replacement: "bar"},
		},
	}
	uOut, uRep, err := clean.Apply(context.Background(), bDoc, uSpec, t.TempDir(), clean.Options{
		IsHeadingCandidate: func(line string) bool { return strings.HasPrefix(line, "第") },
	})
	if err != nil {
		t.Fatalf("Apply user rules err: %v", err)
	}
	defer func() { _ = uOut.Close() }()
	got, _, _ := uOut.ReadRange(uOut.ContentRange(), 0)
	if !uRep.Changed || strings.Contains(got, "求月票") || !strings.Contains(got, "bar 正文") || !strings.Contains(got, "第二章 继续") {
		t.Fatalf("unexpected user rule output: %q", got)
	}
}

func TestCleanIndentModesAndPunctScope(t *testing.T) {
	doc := openCleanDoc(t, "Hello, world!\n你好,世界!\n")

	// fullwidth2 + punct-width(cjk-only)：英文行不转全角标点，中文行转为全角标点且两行加两个全角空格缩进。
	specCJK := libricore.CleanSpec{
		Rules: []libricore.CleanRuleSpec{
			{Ref: clean.RuleIndent, Enabled: true, Params: map[string]any{"mode": "fullwidth2"}},
			{Ref: clean.RulePunctWidth, Enabled: true, Params: map[string]any{"scope": "cjk-only"}},
		},
	}
	outCJK, repCJK, err := clean.Apply(context.Background(), doc, specCJK, t.TempDir(), clean.Options{})
	if err != nil || !repCJK.Changed {
		t.Fatalf("apply cjk-only failed: changed=%v err=%v", repCJK.Changed, err)
	}
	defer func() { _ = outCJK.Close() }()
	gotCJK, _, _ := outCJK.ReadRange(outCJK.ContentRange(), 0)
	if !strings.Contains(gotCJK, "\u3000\u3000Hello, world!") || !strings.Contains(gotCJK, "\u3000\u3000你好，世界！") {
		t.Fatalf("unexpected cjk-only + fullwidth2 output: %q", gotCJK)
	}

	// spaces4 + punct-width(all)：英文行半角标点也转全角且首行加 4 空格。
	specAll := libricore.CleanSpec{
		Rules: []libricore.CleanRuleSpec{
			{Ref: clean.RuleIndent, Enabled: true, Params: map[string]any{"mode": "spaces4"}},
			{Ref: clean.RulePunctWidth, Enabled: true, Params: map[string]any{"scope": "all"}},
		},
	}
	outAll, repAll, err := clean.Apply(context.Background(), doc, specAll, t.TempDir(), clean.Options{})
	if err != nil || !repAll.Changed {
		t.Fatalf("apply all failed: changed=%v err=%v", repAll.Changed, err)
	}
	defer func() { _ = outAll.Close() }()
	gotAll, _, _ := outAll.ReadRange(outAll.ContentRange(), 0)
	if !strings.Contains(gotAll, "    Hello， world！") || !strings.Contains(gotAll, "    你好，世界！") {
		t.Fatalf("unexpected all + spaces4 output: %q", gotAll)
	}
}

func TestCleanDiffSampleCarriesUserRuleMetadataEvenWhenEarlierRuleDisabled(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "sample.txt")
	content := "第一行\t\n广告行请删除\n正文替换目标\n"
	if err := os.WriteFile(src, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	doc, err := textio.Open(context.Background(), src, textio.OpenOptions{CacheDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = doc.Close() }()

	rep, err := clean.Preview(context.Background(), doc, libricore.CleanSpec{
		Rules: []libricore.CleanRuleSpec{
			{Ref: clean.RuleTrailingSpace, Enabled: true},
			{Kind: clean.KindReplace, Enabled: false, Pattern: "禁用规则"},
			{Kind: clean.KindDeleteLine, Enabled: true, Pattern: "广告行"},
			{ID: "user-clean-42", Kind: clean.KindReplace, Enabled: true, Pattern: "替换目标", Replacement: "新内容"},
		},
	}, clean.Options{})
	if err != nil {
		t.Fatalf("Preview failed: %v", err)
	}

	byID := make(map[string]clean.DiffSample, len(rep.Samples))
	for _, s := range rep.Samples {
		byID[s.RuleID] = s
	}
	if s, ok := byID[clean.RuleTrailingSpace]; !ok || s.RuleKind != "" || s.RulePattern != "" {
		t.Fatalf("builtin sample should not carry user metadata: %+v", s)
	}
	if s, ok := byID["user:1"]; !ok || s.RuleKind != clean.KindDeleteLine || s.RulePattern != "广告行" {
		t.Fatalf("unnamed enabled user rule sample mismatch: %+v", s)
	}
	if s, ok := byID["user-clean-42"]; !ok || s.RuleKind != clean.KindReplace || s.RulePattern != "替换目标" {
		t.Fatalf("named user rule sample mismatch: %+v", s)
	}
}

func FuzzCleanUserReplaceNoPanic(f *testing.F) {
	f.Add("第一章 内容 foo bar", "foo", "baz", true)
	f.Add("测试文本 (a+)+$", "(a+)+$", "x", true)
	f.Fuzz(func(t *testing.T, text, pat, repl string, isRegex bool) {
		if len(text) == 0 || len(text) > 8192 || len(pat) > 512 {
			return
		}
		dir := t.TempDir()
		p := filepath.Join(dir, "f.txt")
		if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
		doc, err := textio.Open(context.Background(), p, textio.OpenOptions{CacheDir: dir})
		if err != nil {
			return
		}
		defer func() { _ = doc.Close() }()
		_, _ = clean.Preview(context.Background(), doc, libricore.CleanSpec{
			Rules: []libricore.CleanRuleSpec{
				{ID: "fuzz", Kind: clean.KindReplace, Enabled: true, Pattern: pat, Replacement: repl, Regex: isRegex},
			},
		}, clean.Options{})
	})
}
