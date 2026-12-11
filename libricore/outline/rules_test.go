package outline

import (
	"testing"

	"librikit/libricore/outline/builtin"
)

func TestOrdinalParsingAndMutualExclusion(t *testing.T) {
	cases := []struct {
		in   string
		want int
		ok   bool
	}{
		{"12", 12, true},
		{"００７", 7, true},
		{"一", 1, true},
		{"十", 10, true},
		{"十一", 11, true},
		{"二十三", 23, true},
		{"一百零五", 105, true},
		{"两千零一十", 2010, true},
		{"一百二", 120, true},
		{"壹佰贰拾叁", 123, true},
		{"二〇二四", 2024, true},
		{"IV", 4, true},
		{"XLII", 42, true},
		{"Twelve", 12, true},
		{"Twenty-One", 21, true},
		{"Ninety-Nine", 99, true},
		// 严格罗马数字反演校验，拒绝非法组合与普通英文单词。
		{"IIX", 0, false},
		{"VV", 0, false},
		{"IC", 0, false},
		{"CIVIL", 0, false},
		{"Hello", 0, false},
	}
	for _, tc := range cases {
		got, ok := ParseOrdinal(tc.in)
		if ok != tc.ok || (ok && got != tc.want) {
			t.Errorf("ParseOrdinal(%q) = (%d, %v), want (%d, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}

	// 互斥提取防 "925一大波" 混拼，且复合标题 "卷一 第三章" 优先取章号 3。
	extractCases := []struct {
		title string
		want  int
		ok    bool
	}{
		{"925一大波僵尸来袭", 925, true},
		{"卷一 第三章 启程", 3, true},
		{"第一卷 第12章 归途", 12, true},
		{"CHAPTER IV. The Storm", 4, true},
		{"Part Two: Departure", 2, true},
		{"序章 无序号", 0, false},
	}
	for _, tc := range extractCases {
		got, ok := ExtractOrdinal(tc.title)
		if ok != tc.ok || (ok && got != tc.want) {
			t.Errorf("ExtractOrdinal(%q) = (%d, %v), want (%d, %v)", tc.title, got, ok, tc.want, tc.ok)
		}
	}

	// 合章区间与小数插章提取校验。
	rangeCases := []struct {
		title     string
		wantStart int
		wantEnd   int // 0 表示无区间终点
		wantOK    bool
	}{
		{"第10-11章 决战", 10, 11, true},
		{"第十、十一章 风云", 10, 11, true},
		{"第10~12章 三合一", 10, 12, true},
		{"第10章-第11章 双章合一", 10, 11, true},
		{"第十章、第十一章 尾声", 10, 11, true},
		{"第10.5章 幕间", 10, 0, true},
		{"Chapters 10-11: Battle", 10, 11, true},
		{"Chapter 10 & 11 Return", 10, 11, true},
		{"Chapter 10.5 Interlude", 10, 0, true},
		{"10-11 合并章节", 10, 11, true},
	}
	for _, tc := range rangeCases {
		gotStart, gotEnd, ok := ExtractOrdinalRange(tc.title)
		endVal := 0
		if gotEnd != nil {
			endVal = *gotEnd
		}
		if ok != tc.wantOK || gotStart != tc.wantStart || endVal != tc.wantEnd {
			t.Errorf("ExtractOrdinalRange(%q) = (%d, %d, %v), want (%d, %d, %v)", tc.title, gotStart, endVal, ok, tc.wantStart, tc.wantEnd, tc.wantOK)
		}
	}

	// 合章与小数插章必须保持与常规章相同的骨架，避免一致性去噪误报。
	p1, s1 := ExtractSkeleton("第9章 启程")
	p2, s2 := ExtractSkeleton("第10-11章 决战")
	p3, s3 := ExtractSkeleton("第10.5章 幕间")
	if p1 != p2 || s1 != s2 || p1 != p3 || s1 != s3 {
		t.Fatalf("skeleton mismatch: ch9=(%q,%q) ch10-11=(%q,%q) ch10.5=(%q,%q)", p1, s1, p2, s2, p3, s3)
	}
}

func TestAllBuiltinRulesPositiveAndNegativeExamples(t *testing.T) {
	// 每条内置规则至少覆盖 3 个正例 + 3 个反例。
	matrix := map[string]struct {
		positives []string
		negatives []string
	}{
		"builtin:cn-chapter": {
			positives: []string{
				"第一章 启程",
				"第12章：归途",
				"卷一 第三章 破晓",
				"第一卷 第100章 终战",
				"第一卷 启程 第一章 破晓",
				"第10-11章 决战",
				"第十、十一章 合章",
				"第10章-第11章 双章",
				"第10.5章 幕间",
				"第一章初入江湖",
				"第10章之一",
				"第02章 第一次相遇",
				"第15章 世界第一",
				"第88章 第三只眼",
				"第02章「夜袭」",
				"第02章从零开始",
				"## 第03章 归途",
				"第12章 赏赐与打赏",
			},
			negatives: []string{
				"这不是第三章说的吗",
				"第一章到第五章的内容",
				"第一到第五章的内容",
				"他在第一章出场了。",
				"第一章里他就已经出发了。",
				"第一章太阳升起来了。",
			},
		},
		"builtin:cn-hui": {
			positives: []string{"第一回 宴桃园", "第三十二回 战赤壁", "第100回 大结局"},
			negatives: []string{"他回到了故乡。", "第一章 启程", "且听下回分解。"},
		},
		"builtin:cn-volume": {
			positives: []string{"第一卷 黑暗崛起", "卷三 暗流", "第2集 风起"},
			negatives: []string{"第三集合点", "卷一 第一章 启程", "第一集市很热闹。"},
		},
		"builtin:cn-part": {
			positives: []string{"第一部 暗流涌动", "第二篇 星海", "上篇 缘起"},
			negatives: []string{"第三部分", "第二部门", "第一部队出发了。"},
		},
		"builtin:cn-section": {
			positives: []string{"第一节 午夜敲门声", "第12节 尾声", "第三节：风暴"},
			negatives: []string{"第一节课", "第二节目单", "第三节点异常。"},
		},
		"builtin:cn-episode": {
			positives: []string{"第一话 开始", "第十话：归途", "第102话 星辰"},
			negatives: []string{"他没说话。", "第一章 开始", "求月票第1话"},
		},
		"builtin:special": {
			positives: []string{"序章 起始之夜", "楔子", "后记：致读者", "Prologue: Dawn", "间章 午后", "幕间", "番外一 假日", "番外1.5 秘密", "后日谈", "Interlude: Snow"},
			negatives: []string{"第一章 启程", "这只是序曲而已，别急。", "普通正文一段文字。"},
		},
		"builtin:number-title": {
			positives: []string{"1 初见", "12. 归途", "47 风起（上）", "10-11 合并章节"},
			negatives: []string{"3.14 圆周率", "1：请问你喜欢吗", "2026-11-27"},
		},
		"builtin:cn-number-title": {
			positives: []string{"一、初遇", "二、暗流", "十二 归途", "二十三. 风暴"},
			negatives: []string{"一 个人走过街角", "一：问题清单", "一天过去了。"},
		},
		"builtin:cn-short-chapter": {
			positives: []string{"01章 归途", "12章：夜色", "章一 启程", "章12 暗流"},
			negatives: []string{"第一章 启程", "他说了好多章的事情。", "12"},
		},
		"builtin:en-chapter": {
			positives: []string{"Chapter 3", "CHAPTER IV. The Storm", "Chap. 12: Return", "Chapter 10-11: Battle", "Chapters 10-11", "Chapter 10.5 Interlude", "Chapter Twenty-One: Dawn"},
			negatives: []string{"Part One", "In chapter 3 we saw that.", "Hello world."},
		},
		"builtin:en-part": {
			positives: []string{"Part One", "Book II: The Tower", "Vol. 3 Awakening"},
			negatives: []string{"Chapter 1", "This part is done.", "Booking confirmed."},
		},
		"builtin:decorated": {
			positives: []string{"【第一章】启程", "=== 第三章 ===", "☆、启程", "（三）暗夜"},
			negatives: []string{"普通正文句子。", "这是什么意思？", "求月票【第一章】"},
		},
	}

	defs := builtin.Rules()
	if len(defs) != len(matrix) {
		t.Fatalf("builtin rules count = %d, test matrix has %d", len(defs), len(matrix))
	}
	for _, def := range defs {
		cr, err := CompileRuleDef(def)
		if err != nil {
			t.Fatalf("compile builtin rule %s: %v", def.ID, err)
		}
		// 自身 example 必须通过自检。
		exCand, ok := inspectCandidateLine(0, def.Example, def.MaxTitleRunes)
		if !ok {
			t.Fatalf("builtin %s example %q failed candidate filter", def.ID, def.Example)
		}
		if matched, err := cr.matchCandidate(exCand); err != nil || !matched {
			t.Fatalf("builtin %s failed to match its own example %q (matched=%v err=%v)", def.ID, def.Example, matched, err)
		}

		tc := matrix[def.ID]
		for _, pos := range tc.positives {
			c, ok := inspectCandidateLine(0, pos, def.MaxTitleRunes)
			if !ok {
				t.Errorf("[%s] positive %q rejected by candidate filter", def.ID, pos)
				continue
			}
			if m, err := cr.matchCandidate(c); err != nil || !m {
				t.Errorf("[%s] positive %q did not match (m=%v err=%v)", def.ID, pos, m, err)
			}
		}
		for _, neg := range tc.negatives {
			c, ok := inspectCandidateLine(0, neg, def.MaxTitleRunes)
			if !ok {
				continue // 在候选阶段已被噪声过滤掉，符合预期。
			}
			if m, err := cr.matchCandidate(c); err == nil && m {
				t.Errorf("[%s] negative %q unexpectedly matched", def.ID, neg)
			}
		}
	}
}

func TestCompileTemplateAndCleanDisplayTitle(t *testing.T) {
	pat, err := CompileTemplate("卷一-第*章")
	if err != nil {
		t.Fatalf("CompileTemplate failed: %v", err)
	}
	re, err := CompileRegex(pat, false)
	if err != nil {
		t.Fatalf("CompileRegex failed: %v", err)
	}
	if ok, err := re.MatchString("卷一-第3章 初见"); err != nil || !ok {
		t.Fatalf("expected template to match '卷一-第3章 初见', ok=%v err=%v", ok, err)
	}
	if ok, _ := re.MatchString("卷二-第3章 初见"); ok {
		t.Fatal("template should not match mismatched prefix")
	}

	if got := CleanDisplayTitle("  === 【第一章　启程】 ===  "); got != "第一章 启程" {
		t.Fatalf("CleanDisplayTitle = %q, want %q", got, "第一章 启程")
	}
}
