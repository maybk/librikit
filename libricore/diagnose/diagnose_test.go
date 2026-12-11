package diagnose_test

import (
	"context"
	"io"
	"strconv"
	"strings"
	"testing"

	"librikit/libricore"
	"librikit/libricore/diagnose"
	"librikit/libricore/outline"
)

func hasDiagCode(diags []libricore.Diagnostic, code string) bool {
	for _, d := range diags {
		if d.Code == code {
			return true
		}
	}
	return false
}

func findDiags(diags []libricore.Diagnostic, code string) []libricore.Diagnostic {
	var out []libricore.Diagnostic
	for _, d := range diags {
		if d.Code == code {
			out = append(out, d)
		}
	}
	return out
}

func TestRobustOversizedEliminatesMaskingEffectAndProbesCandidates(t *testing.T) {
	// 复现掩蔽效应：第01章 42,514 字 + 第02章 14,549 字 + 18 章正常 3,000 字。
	// 旧 mean+2*std 算法会因为第01章拉高标准差而漏报第02章；稳健 MAD/IQR 必须两者同时检出。
	entries := []diagnose.Entry{
		{ID: "c1", Kind: libricore.NodeHeading, Title: "第01章", Ordinal: new(1), Level: libricore.LevelChapter, HasTitleLine: true, Runes: 42514, BodyRunes: 42510, HasBodyRunes: true},
		{ID: "c2", Kind: libricore.NodeHeading, Title: "第02章", Ordinal: new(2), Level: libricore.LevelChapter, HasTitleLine: true, Runes: 14549, BodyRunes: 14545, HasBodyRunes: true},
	}
	for i := 3; i <= 20; i++ {
		entries = append(entries, diagnose.Entry{
			ID:           "c" + strconv.Itoa(i),
			Kind:         libricore.NodeHeading,
			Title:        "第" + strconv.Itoa(i) + "章",
			Ordinal:      new(i),
			Level:        libricore.LevelChapter,
			HasTitleLine: true,
			Runes:        3000,
			BodyRunes:    2996,
			HasBodyRunes: true,
		})
	}

	bodies := map[string]string{
		"c1": "开篇第一段正文。\n\n一、暗夜潜行\n这里藏着未切开的子章节正文。\n\n02章 意外突围\n另一段正文内容。\n",
		"c2": "第二章前半段正文。\n\n【番外】遗落的手记\n后半段内容。\n",
	}
	opener := func(_ context.Context, e diagnose.Entry) (io.ReadCloser, error) {
		return io.NopCloser(strings.NewReader(bodies[e.ID])), nil
	}

	rep := diagnose.Analyze(context.Background(), diagnose.Input{
		Entries:     entries,
		OpenContent: opener,
	})

	oversized := findDiags(rep.Diagnostics, libricore.DiagOutlineOversized)
	if len(oversized) != 2 {
		t.Fatalf("expected both c1(42514) and c2(14549) flagged as oversized, got %d: %+v", len(oversized), oversized)
	}
	byID := make(map[string]libricore.Diagnostic)
	for _, d := range oversized {
		byID[d.NodeID] = d
	}
	c1Diag, ok1 := byID["c1"]
	c2Diag, ok2 := byID["c2"]
	if !ok1 || !ok2 {
		t.Fatalf("missing c1 or c2 in oversized: %+v", oversized)
	}
	if len(c1Diag.Candidates) < 2 {
		t.Fatalf("expected c1 probe to locate embedded headings, got %+v", c1Diag.Candidates)
	}
	// 行号校验：0="开篇第一段正文。", 1="", 2="一、暗夜潜行", 3=..., 4="", 5="02章 意外突围"
	if c1Diag.Candidates[0].Line != 2 || c1Diag.Candidates[1].Line != 5 {
		t.Fatalf("unexpected c1 candidate lines: %+v", c1Diag.Candidates)
	}
	if c1Diag.Line != 2 || len(c1Diag.Actions) < 2 || c1Diag.Actions[0].Kind != libricore.DiagActionSplitAtLine || c1Diag.Actions[0].Line != 2 {
		t.Fatalf("expected split_at_line action aligned to line 2, got line=%d actions=%+v", c1Diag.Line, c1Diag.Actions)
	}
	if len(c2Diag.Candidates) != 1 || c2Diag.Candidates[0].Line != 2 {
		t.Fatalf("expected c2 candidate at line 2, got %+v", c2Diag.Candidates)
	}
	if c1Diag.Params["ratio"] == "" || c1Diag.Params["median"] != "3000" {
		t.Fatalf("expected median and ratio params, got %+v", c1Diag.Params)
	}
}

func TestLISSequenceAuditPreventsCascadeFalseGapsAndCatchesAllAnomalies(t *testing.T) {
	// 场景混合：
	// 1. 10 -> 1000 -> 11：1000 是孤立错号（夹在 10 与 11 间 -> suspicious_title，绝不误报缺 11..999）
	// 2. 11 -> 12 -> 12(无分部标记)：duplicate_ordinal
	// 3. 12 -> 12(下)：合法分部续章，不报 duplicate_ordinal
	// 4. 12 -> 14：ordinal_gap(missing=13)
	// 5. 14 -> 1(无卷标但后接 2)：ordinal_reset
	entries := []diagnose.Entry{
		{ID: "e1", Kind: libricore.NodeHeading, Title: "第10章", Ordinal: new(10), Level: libricore.LevelChapter, HasTitleLine: true, Runes: 2000, BodyRunes: 1995, HasBodyRunes: true},
		{ID: "e2", Kind: libricore.NodeHeading, Title: "第1000章 误切", Ordinal: new(1000), Level: libricore.LevelChapter, HasTitleLine: true, Runes: 2000, BodyRunes: 1990, HasBodyRunes: true},
		{ID: "e3", Kind: libricore.NodeHeading, Title: "第11章", Ordinal: new(11), Level: libricore.LevelChapter, HasTitleLine: true, Runes: 2000, BodyRunes: 1995, HasBodyRunes: true},
		{ID: "e4", Kind: libricore.NodeHeading, Title: "第12章 破局", Ordinal: new(12), Level: libricore.LevelChapter, HasTitleLine: true, Runes: 2000, BodyRunes: 1992, HasBodyRunes: true},
		{ID: "e5", Kind: libricore.NodeHeading, Title: "第12章 重号", Ordinal: new(12), Level: libricore.LevelChapter, HasTitleLine: true, Runes: 2000, BodyRunes: 1992, HasBodyRunes: true},
		{ID: "e6", Kind: libricore.NodeHeading, Title: "第12章（下）", Ordinal: new(12), Level: libricore.LevelChapter, HasTitleLine: true, Runes: 2000, BodyRunes: 1992, HasBodyRunes: true},
		{ID: "e7", Kind: libricore.NodeHeading, Title: "第14章 跃进", Ordinal: new(14), Level: libricore.LevelChapter, HasTitleLine: true, Runes: 2000, BodyRunes: 1992, HasBodyRunes: true},
		{ID: "e8", Kind: libricore.NodeHeading, Title: "第1章 新篇", Ordinal: new(1), Level: libricore.LevelChapter, HasTitleLine: true, Runes: 2000, BodyRunes: 1992, HasBodyRunes: true},
		{ID: "e9", Kind: libricore.NodeHeading, Title: "第2章 续篇", Ordinal: new(2), Level: libricore.LevelChapter, HasTitleLine: true, Runes: 2000, BodyRunes: 1992, HasBodyRunes: true},
	}

	rep := diagnose.Analyze(context.Background(), diagnose.Input{Entries: entries})

	gaps := findDiags(rep.Diagnostics, libricore.DiagOutlineOrdinalGap)
	if len(gaps) != 1 || gaps[0].Params["missing"] != "13" {
		t.Fatalf("expected sole ordinal_gap for missing 13 (no cascade from 1000), got %+v", gaps)
	}
	dups := findDiags(rep.Diagnostics, libricore.DiagOutlineDuplicateOrdinal)
	if len(dups) != 1 || dups[0].NodeID != "e5" {
		t.Fatalf("expected sole duplicate_ordinal on e5 (e6 is legal part marker), got %+v", dups)
	}
	resets := findDiags(rep.Diagnostics, libricore.DiagOutlineOrdinalReset)
	if len(resets) != 1 || resets[0].NodeID != "e8" {
		t.Fatalf("expected ordinal_reset on e8, got %+v", resets)
	}
	susp := findDiags(rep.Diagnostics, libricore.DiagOutlineSuspiciousTitle)
	if len(susp) != 1 || susp[0].NodeID != "e2" {
		t.Fatalf("expected sandwiched outlier e2 flagged as suspicious_title, got %+v", susp)
	}
}

func TestBookLevelTOCFrontMatterAndProseSuspiciousChecks(t *testing.T) {
	// 1. 超大前言 + 开篇缺号 + TOC 聚簇抑制刷屏 + 强规则正文长句误切 + 隔章重名 + 卷级缺号。
	entries := []diagnose.Entry{
		{ID: "fm", Kind: libricore.NodeFrontMatter, Level: libricore.LevelChapter, Runes: 12000, BodyRunes: 12000, HasBodyRunes: true},
		{ID: "v1", Kind: libricore.NodeHeading, Title: "第一卷 启程", Ordinal: new(1), Level: libricore.LevelVolume, HasTitleLine: true, Runes: 20, BodyRunes: 12, HasBodyRunes: true},
	}
	// 连续 6 个极短目录项 -> 聚合为 1 条 toc_cluster，不刷屏 6 条 tiny_chapter。
	for i := 1; i <= 6; i++ {
		entries = append(entries, diagnose.Entry{
			ID:           "toc" + strconv.Itoa(i),
			Kind:         libricore.NodeHeading,
			Title:        "目录项 " + strconv.Itoa(i),
			Level:        libricore.LevelChapter,
			HasTitleLine: true,
			Runes:        10,
			BodyRunes:    0,
			HasBodyRunes: true,
		})
	}
	entries = append(entries,
		diagnose.Entry{ID: "ch3", Kind: libricore.NodeHeading, Title: "第3章 迷雾", Ordinal: new(3), Level: libricore.LevelChapter, HasTitleLine: true, Runes: 2500, BodyRunes: 2490, HasBodyRunes: true},
		diagnose.Entry{ID: "prose", Kind: libricore.NodeHeading, Title: "第4章 那个夜晚，他站在窗前，看着远处的大海，久久没有说话。", Ordinal: new(4), Level: libricore.LevelChapter, HasTitleLine: true, Runes: 2200, BodyRunes: 2170, HasBodyRunes: true},
		diagnose.Entry{ID: "ch5", Kind: libricore.NodeHeading, Title: "第5章 破晓", Ordinal: new(5), Level: libricore.LevelChapter, HasTitleLine: true, Runes: 2600, BodyRunes: 2590, HasBodyRunes: true},
		diagnose.Entry{ID: "dup3", Kind: libricore.NodeHeading, Title: "第3章 迷雾", Ordinal: new(6), Level: libricore.LevelChapter, HasTitleLine: true, Runes: 2400, BodyRunes: 2390, HasBodyRunes: true},
		diagnose.Entry{ID: "v3", Kind: libricore.NodeHeading, Title: "第三卷 终焉", Ordinal: new(3), Level: libricore.LevelVolume, HasTitleLine: true, Runes: 20, BodyRunes: 12, HasBodyRunes: true},
	)

	rep := diagnose.Analyze(context.Background(), diagnose.Input{Entries: entries})
	if rep.Style != libricore.StyleVolumeChapter {
		t.Fatalf("Style = %s, want volume_chapter", rep.Style)
	}
	for _, want := range []string{
		libricore.DiagOutlineOversizedFrontMatter,
		libricore.DiagOutlineTOCCluster,
		libricore.DiagOutlineSuspiciousTitle,
		libricore.DiagOutlineDuplicateTitle,
		libricore.DiagOutlineOrdinalGap, // 第一卷 -> 第三卷（缺第二卷）
	} {
		if !hasDiagCode(rep.Diagnostics, want) {
			t.Errorf("missing expected diagnostic %s in %+v", want, rep.Diagnostics)
		}
	}
	if tiny := findDiags(rep.Diagnostics, libricore.DiagOutlineTinyChapter); len(tiny) != 0 {
		t.Fatalf("expected TOC cluster members to suppress tiny_chapter spam, got %+v", tiny)
	}
}

func TestSparseAndDenseBookHealthAndAuthorNoteHead(t *testing.T) {
	// 1. 仅 2 个大章总字数 60,000 -> sparse_headings + 两个 oversized（小样本阈值 > 12,000）
	sparse := diagnose.Analyze(context.Background(), diagnose.Input{
		Entries: []diagnose.Entry{
			{ID: "s1", Kind: libricore.NodeHeading, Title: "第01章", Ordinal: new(1), Level: libricore.LevelChapter, HasTitleLine: true, Runes: 42514, BodyRunes: 42510, HasBodyRunes: true},
			{ID: "s2", Kind: libricore.NodeHeading, Title: "第02章", Ordinal: new(2), Level: libricore.LevelChapter, HasTitleLine: true, Runes: 14549, BodyRunes: 14545, HasBodyRunes: true},
		},
		RuleSummary: libricore.RuleSummary{
			Winner:   libricore.RuleScore{RuleID: "builtin:cn-chapter", Total: 0.42},
			RunnerUp: &libricore.RuleScore{RuleID: "builtin:cn-number-title", Total: 0.39},
		},
	})
	if !hasDiagCode(sparse.Diagnostics, libricore.DiagOutlineSparseHeadings) {
		t.Fatalf("expected sparse_headings for 2-chapter 57k book, got %+v", sparse.Diagnostics)
	}
	if len(findDiags(sparse.Diagnostics, libricore.DiagOutlineOversized)) != 2 {
		t.Fatalf("expected both chapters flagged oversized in small-sample book, got %+v", sparse.Diagnostics)
	}

	// 2. 20 个极短章 -> dense_headings
	denseEntries := make([]diagnose.Entry, 20)
	for i := range denseEntries {
		denseEntries[i] = diagnose.Entry{
			ID:           "d" + strconv.Itoa(i),
			Kind:         libricore.NodeHeading,
			Title:        "第" + strconv.Itoa(i+1) + "章",
			Ordinal:      new(i + 1),
			Level:        libricore.LevelChapter,
			HasTitleLine: true,
			Runes:        600,
			BodyRunes:    590,
			HasBodyRunes: true,
		}
		if i < 12 {
			denseEntries[i].Runes = 180
			denseEntries[i].BodyRunes = 170
		}
	}
	dense := diagnose.Analyze(context.Background(), diagnose.Input{Entries: denseEntries})
	if !hasDiagCode(dense.Diagnostics, libricore.DiagOutlineDenseHeadings) {
		t.Fatalf("expected dense_headings, got %+v", dense.Diagnostics)
	}

	// 3. 正文感言启发式验证
	head := "各位读者大家好，我今天发烧请假一天，明天恢复更新，谢谢大家月票支持！"
	if !diagnose.IsAuthorNoteHead(head, 80) {
		t.Fatal("expected IsAuthorNoteHead to detect author leave note")
	}
	if diagnose.IsAuthorNoteHead(head, diagnose.AuthorNoteMaxBodyRunes+1) {
		t.Fatal("expected IsAuthorNoteHead to ignore body exceeding max runes")
	}
}

func TestHighContaminationZeroBlankProbeAndQuotedTitles(t *testing.T) {
	// 1. 6 章中有 2 章超大（33% 污染，超出 IQR 25% 崩溃点）-> MAD 仍应同时检出 42,514 与 14,549。
	zeroBlankBody := strings.Join([]string{
		"　　第一段正文内容展开故事开端。",
		"　　第二段继续描写人物行动。",
		"一、初入江湖",
		"　　第三段无空行紧跟正文。",
		"　　第四段描写夜间风声。",
		"　　第五段人物继续前行。",
		"　　第六段铺垫伏笔。",
		"　　第七段过渡场景。",
		"二、风云骤起",
		"　　第八段进入冲突。",
		"★第02章 附篇",
		"　　第九段放宽强规则无缺口命中。",
	}, "\n")
	entries := []diagnose.Entry{
		{ID: "c1", Kind: libricore.NodeHeading, Title: "第01章 “夜袭”", Ordinal: new(1), Level: libricore.LevelChapter, HasTitleLine: true, Runes: 42514, BodyRunes: 42505, HasBodyRunes: true},
		{ID: "c2", Kind: libricore.NodeHeading, Title: "第02章 “暗影”计划", Ordinal: new(2), Level: libricore.LevelChapter, HasTitleLine: true, Runes: 14549, BodyRunes: 14540, HasBodyRunes: true},
		{ID: "c3", Kind: libricore.NodeHeading, Title: "第03章 “你们快跑，不要管我！”他大喊道", Ordinal: new(3), Level: libricore.LevelChapter, HasTitleLine: true, Runes: 3000, BodyRunes: 2980, HasBodyRunes: true},
		{ID: "c4", Kind: libricore.NodeHeading, Title: "第04章 黎明", Ordinal: new(4), Level: libricore.LevelChapter, HasTitleLine: true, Runes: 3100, BodyRunes: 3090, HasBodyRunes: true},
		{ID: "c5", Kind: libricore.NodeHeading, Title: "第05章 归途", Ordinal: new(5), Level: libricore.LevelChapter, HasTitleLine: true, Runes: 2950, BodyRunes: 2940, HasBodyRunes: true},
		{ID: "c6", Kind: libricore.NodeHeading, Title: "第06章 终局", Ordinal: new(6), Level: libricore.LevelChapter, HasTitleLine: true, Runes: 3050, BodyRunes: 3040, HasBodyRunes: true},
	}
	opener := func(_ context.Context, e diagnose.Entry) (io.ReadCloser, error) {
		if e.ID == "c1" {
			return io.NopCloser(strings.NewReader(zeroBlankBody)), nil
		}
		return io.NopCloser(strings.NewReader("")), nil
	}
	rep := diagnose.Analyze(context.Background(), diagnose.Input{Entries: entries, OpenContent: opener})

	oversized := findDiags(rep.Diagnostics, libricore.DiagOutlineOversized)
	if len(oversized) != 2 {
		t.Fatalf("expected BOTH c1(42514) and c2(14549) flagged oversized under 33%% contamination, got %+v", oversized)
	}
	var c1Diag libricore.Diagnostic
	for _, d := range oversized {
		if d.NodeID == "c1" {
			c1Diag = d
		}
	}
	if len(c1Diag.Candidates) < 3 {
		t.Fatalf("expected zero-blank ordered sequence + non-gap relaxed hit in c1 candidates, got %+v", c1Diag.Candidates)
	}

	// 短引号标题 c1/c2 不应被误判 suspicious_title，而对话长句 c3 必须命中。
	susp := findDiags(rep.Diagnostics, libricore.DiagOutlineSuspiciousTitle)
	if len(susp) != 1 || susp[0].NodeID != "c3" {
		t.Fatalf("expected only dialogue title c3 flagged suspicious_title, got %+v", susp)
	}
}

func TestVolumeContinuousNumberingBareTitleScopeTOCActionAndLowScoreConverge(t *testing.T) {
	// 1. 跨卷连续编号：第一卷 第1..2章 -> 第二卷 第4..5章，应检出跨卷缺失第 3 章。
	cont := diagnose.Analyze(context.Background(), diagnose.Input{
		Entries: []diagnose.Entry{
			{ID: "v1", Kind: libricore.NodeHeading, Title: "第一卷", Ordinal: new(1), Level: libricore.LevelVolume, HasTitleLine: true, Runes: 10},
			{ID: "c1", Kind: libricore.NodeHeading, Title: "第一章 启程", Ordinal: new(1), Level: libricore.LevelChapter, HasTitleLine: true, Runes: 3000, BodyRunes: 2990, HasBodyRunes: true},
			{ID: "c2", Kind: libricore.NodeHeading, Title: "第二章 暗流", Ordinal: new(2), Level: libricore.LevelChapter, HasTitleLine: true, Runes: 3000, BodyRunes: 2990, HasBodyRunes: true},
			{ID: "v2", Kind: libricore.NodeHeading, Title: "第二卷", Ordinal: new(2), Level: libricore.LevelVolume, HasTitleLine: true, Runes: 10},
			{ID: "c4", Kind: libricore.NodeHeading, Title: "第四章 破局", Ordinal: new(4), Level: libricore.LevelChapter, HasTitleLine: true, Runes: 3000, BodyRunes: 2990, HasBodyRunes: true},
			{ID: "c5", Kind: libricore.NodeHeading, Title: "第五章 尾声", Ordinal: new(5), Level: libricore.LevelChapter, HasTitleLine: true, Runes: 3000, BodyRunes: 2990, HasBodyRunes: true},
		},
	})
	gaps := findDiags(cont.Diagnostics, libricore.DiagOutlineOrdinalGap)
	if len(gaps) != 1 || gaps[0].Params["missing"] != "3" {
		t.Fatalf("expected cross-volume missing chapter 3, got %+v", gaps)
	}

	// 2. 分卷归 1 重编号 + 裸序号标题 + 嵌入式目录簇隔离 + 手动修复后过期 low_structure_score 自动收敛。
	entries := make([]diagnose.Entry, 0, 16)
	for i := 1; i <= 5; i++ {
		entries = append(entries, diagnose.Entry{
			ID: "toc" + strconv.Itoa(i), Kind: libricore.NodeHeading,
			Title: "第" + strconv.Itoa(i) + "章", Ordinal: new(i), Level: libricore.LevelChapter,
			HasTitleLine: true, Runes: 5, BodyRunes: 0, HasBodyRunes: true,
		})
	}
	entries = append(entries,
		diagnose.Entry{ID: "v1", Kind: libricore.NodeHeading, Title: "第一卷", Ordinal: new(1), Level: libricore.LevelVolume, HasTitleLine: true, Runes: 10},
		diagnose.Entry{ID: "a1", Kind: libricore.NodeHeading, Title: "第1章", Ordinal: new(1), Level: libricore.LevelChapter, HasTitleLine: true, Runes: 3000, BodyRunes: 2995, HasBodyRunes: true, Edited: true},
		diagnose.Entry{ID: "a2", Kind: libricore.NodeHeading, Title: "第2章", Ordinal: new(2), Level: libricore.LevelChapter, HasTitleLine: true, Runes: 3000, BodyRunes: 2995, HasBodyRunes: true},
		diagnose.Entry{ID: "a3", Kind: libricore.NodeHeading, Title: "第3章", Ordinal: new(3), Level: libricore.LevelChapter, HasTitleLine: true, Runes: 3000, BodyRunes: 2995, HasBodyRunes: true},
		diagnose.Entry{ID: "v2", Kind: libricore.NodeHeading, Title: "第二卷", Ordinal: new(2), Level: libricore.LevelVolume, HasTitleLine: true, Runes: 10},
		diagnose.Entry{ID: "b1", Kind: libricore.NodeHeading, Title: "第1章", Ordinal: new(1), Level: libricore.LevelChapter, HasTitleLine: true, Runes: 3000, BodyRunes: 2995, HasBodyRunes: true},
		diagnose.Entry{ID: "b2", Kind: libricore.NodeHeading, Title: "第2章", Ordinal: new(2), Level: libricore.LevelChapter, HasTitleLine: true, Runes: 3000, BodyRunes: 2995, HasBodyRunes: true},
	)
	rep := diagnose.Analyze(context.Background(), diagnose.Input{
		Entries: entries,
		BaseDiagnostics: []libricore.Diagnostic{{
			Code: libricore.DiagOutlineLowStructureScore, Severity: libricore.SeverityWarning, Line: -1,
			Params: map[string]string{"rule": "builtin:cn-chapter", "score": "0.35"},
		}},
	})
	tocs := findDiags(rep.Diagnostics, libricore.DiagOutlineTOCCluster)
	if len(tocs) != 1 || len(tocs[0].Actions) != 1 || len(tocs[0].Actions[0].ChapterIDs) != 5 {
		t.Fatalf("expected toc_cluster with 5-chapter batch delete action, got %+v", tocs)
	}
	if hasDiagCode(rep.Diagnostics, libricore.DiagOutlineDuplicateTitle) {
		t.Fatalf("expected TOC stubs & cross-volume bare titles NOT to trigger duplicate_title, got %+v", rep.Diagnostics)
	}
	if hasDiagCode(rep.Diagnostics, libricore.DiagOutlineOrdinalReset) {
		t.Fatalf("expected TOC stubs & cross-volume reset NOT to trigger ordinal_reset, got %+v", rep.Diagnostics)
	}
	if hasDiagCode(rep.Diagnostics, libricore.DiagOutlineLowStructureScore) {
		t.Fatalf("expected stale low_structure_score to auto-converge after manual fix into healthy outline, got %+v", rep.Diagnostics)
	}

	// 3. 统一出口动作收口：单章书即使触发正文感言也不发射会清空全书的 delete_chapter 或首章 attach_previous。
	singleNote := diagnose.Analyze(context.Background(), diagnose.Input{
		Entries: []diagnose.Entry{{
			ID: "only", Kind: libricore.NodeHeading, Title: "第一章 通知", Ordinal: new(1),
			Level: libricore.LevelChapter, HasTitleLine: true, Runes: 80, BodyRunes: 75, HasBodyRunes: true,
		}},
		OpenContent: func(_ context.Context, _ diagnose.Entry) (io.ReadCloser, error) {
			return io.NopCloser(strings.NewReader("各位读者大家好，我今天请假一天，明天恢复更新，谢谢大家！")), nil
		},
	})
	for _, d := range singleNote.Diagnostics {
		if len(d.Actions) != 0 {
			t.Fatalf("single-chapter book must sanitize away unsafe delete/attach actions, got %+v", d)
		}
	}
}

func TestIncrementalProbeReuseCustomRuleAndSpecialRelaxedExclusion(t *testing.T) {
	// 1. 放宽探针必须排除 builtin:special，不能把「维持秩序」「这是尾声」等普通中文短句误判为漏切章节。
	proseWithSpecialSuffix := strings.Join([]string{
		strings.Repeat("夜风吹过长街，灯火摇曳。", 20),
		"维持秩序",
		strings.Repeat("人群逐渐散去，街道恢复平静。", 20),
		"一切就序",
		strings.Repeat("他合上手中的卷宗，缓缓起身。", 20),
		"这是尾声",
		"回到前言",
	}, "\n")
	specialRep := diagnose.Analyze(context.Background(), diagnose.Input{
		Entries: []diagnose.Entry{
			{ID: "c1", Kind: libricore.NodeHeading, Title: "第一章 启程", Ordinal: new(1), Level: libricore.LevelChapter, HasTitleLine: true, Runes: 45000},
			{ID: "c2", Kind: libricore.NodeHeading, Title: "第二章 归途", Ordinal: new(2), Level: libricore.LevelChapter, HasTitleLine: true, Runes: 3000},
		},
		OpenContent: func(_ context.Context, _ diagnose.Entry) (io.ReadCloser, error) {
			return io.NopCloser(strings.NewReader(proseWithSpecialSuffix)), nil
		},
	})
	oversized := findDiags(specialRep.Diagnostics, libricore.DiagOutlineOversized)
	if len(oversized) != 1 || len(oversized[0].Candidates) != 0 {
		t.Fatalf("special#relaxed must not match ordinary prose endings, got %+v", oversized)
	}

	// 2. 自定义规则通过 ExtraProbeRules 参与正文探针，并验证增量模式下未改动章免磁盘重扫复用快照。
	customRule, err := outline.CompileCustomProbeRule(libricore.CustomRuleSpec{
		Syntax:  libricore.RuleSyntaxTemplate,
		Pattern: "幕*",
		Level:   libricore.LevelChapter,
	})
	if err != nil {
		t.Fatalf("CompileCustomProbeRule: %v", err)
	}
	entries := []diagnose.Entry{
		{ID: "big-1", Kind: libricore.NodeHeading, Title: "幕1 序幕", Ordinal: new(1), Level: libricore.LevelChapter, HasTitleLine: true, Runes: 45000},
		{ID: "big-2", Kind: libricore.NodeHeading, Title: "幕3 暗涌", Ordinal: new(3), Level: libricore.LevelChapter, HasTitleLine: true, Runes: 45000},
		{ID: "normal", Kind: libricore.NodeHeading, Title: "幕4 终局", Ordinal: new(4), Level: libricore.LevelChapter, HasTitleLine: true, Runes: 3000},
	}
	bodies := map[string]string{
		"big-1": "首段正文内容。\n幕2 隐藏章节\n后续正文内容。",
		"big-2": "另一段正文。\n幕3.5 补充情节\n正文结尾。",
	}
	openedIDs := make(map[string]int)
	opener := func(_ context.Context, e diagnose.Entry) (io.ReadCloser, error) {
		openedIDs[e.ID]++
		return io.NopCloser(strings.NewReader(bodies[e.ID])), nil
	}

	fullRep := diagnose.Analyze(context.Background(), diagnose.Input{
		Entries:         entries,
		OpenContent:     opener,
		ExtraProbeRules: []*outline.CompiledRule{customRule},
	})
	if openedIDs["big-1"] != 1 || openedIDs["big-2"] != 1 {
		t.Fatalf("expected full probe to open both oversized chapters once, got %+v", openedIDs)
	}
	preserved := make(map[string]diagnose.PreservedProbe)
	for _, d := range findDiags(fullRep.Diagnostics, libricore.DiagOutlineOversized) {
		preserved[d.NodeID] = diagnose.PreservedProbe{Candidates: d.Candidates, Actions: d.Actions}
	}
	if len(preserved["big-1"].Candidates) == 0 || preserved["big-1"].Candidates[0].Text != "幕2 隐藏章节" {
		t.Fatalf("expected custom probe rule to find 幕2 隐藏章节, got %+v", preserved["big-1"])
	}

	// 增量模式仅重探 normal（正文修改）时，big-1 与 big-2 必须零磁盘读取并完整保留候选与拆章动作。
	clear(openedIDs)
	incRep := diagnose.Analyze(context.Background(), diagnose.Input{
		Entries:         entries,
		OpenContent:     opener,
		ExtraProbeRules: []*outline.CompiledRule{customRule},
		PreservedProbes: preserved,
		BodyCheckIDs:    map[string]struct{}{"normal": {}},
	})
	if openedIDs["big-1"] != 0 || openedIDs["big-2"] != 0 {
		t.Fatalf("incremental mode must reuse preserved probes without reopening untouched oversized chapters, got %+v", openedIDs)
	}
	incBig := findDiags(incRep.Diagnostics, libricore.DiagOutlineOversized)
	if len(incBig) != 2 || len(incBig[0].Candidates) != 1 || len(incBig[0].Actions) != 1 {
		t.Fatalf("expected preserved candidates and split actions retained, got %+v", incBig)
	}
}

func TestPartMarkerBoundaryAndDuplicateVolumeTitles(t *testing.T) {
	// 1. 正常副标题词尾（月下/天下/雨中/山上）与上一章（下）不得静默吞掉真实重复序号；
	// 合法分部续章（第10章上 / 第10章（下） / 第10.5章）保持放行。
	if outline.HasPartMarker("第10章 月下") || outline.HasPartMarker("第10章 天下") || outline.HasPartMarker("第10章 雨中") {
		t.Fatal("HasPartMarker must not match ordinary subtitle endings without boundary")
	}
	if !outline.HasPartMarker("第10章上") || !outline.HasPartMarker("第10章 下") || !outline.HasPartMarker("第10章（下）") {
		t.Fatal("HasPartMarker must accept valid chapter part markers")
	}

	rep := diagnose.Analyze(context.Background(), diagnose.Input{
		Entries: []diagnose.Entry{
			{ID: "v1a", Kind: libricore.NodeHeading, Title: "第一卷", Ordinal: new(1), Level: libricore.LevelVolume, HasTitleLine: true, Runes: 10},
			{ID: "c10a", Kind: libricore.NodeHeading, Title: "第10章 月下", Ordinal: new(10), Level: libricore.LevelChapter, HasTitleLine: true, Runes: 3000, BodyRunes: 2990, HasBodyRunes: true},
			{ID: "c10dup1", Kind: libricore.NodeHeading, Title: "第10章 决战", Ordinal: new(10), Level: libricore.LevelChapter, HasTitleLine: true, Runes: 3000, BodyRunes: 2990, HasBodyRunes: true},
			{ID: "c10part", Kind: libricore.NodeHeading, Title: "第10章（下）", Ordinal: new(10), Level: libricore.LevelChapter, HasTitleLine: true, Runes: 3000, BodyRunes: 2990, HasBodyRunes: true},
			{ID: "c10dup2", Kind: libricore.NodeHeading, Title: "第10章 天下", Ordinal: new(10), Level: libricore.LevelChapter, HasTitleLine: true, Runes: 3000, BodyRunes: 2990, HasBodyRunes: true},
			{ID: "c10dec", Kind: libricore.NodeHeading, Title: "第10.5章 番外", Ordinal: new(10), Level: libricore.LevelChapter, HasTitleLine: true, Runes: 3000, BodyRunes: 2990, HasBodyRunes: true},
			{ID: "c11", Kind: libricore.NodeHeading, Title: "第11章 启程", Ordinal: new(11), Level: libricore.LevelChapter, HasTitleLine: true, Runes: 3000, BodyRunes: 2990, HasBodyRunes: true},
			{ID: "v1b", Kind: libricore.NodeHeading, Title: "第一卷", Ordinal: new(1), Level: libricore.LevelVolume, HasTitleLine: true, Runes: 10},
		},
	})
	dupOrds := findDiags(rep.Diagnostics, libricore.DiagOutlineDuplicateOrdinal)
	if len(dupOrds) != 2 || dupOrds[0].NodeID != "c10dup1" || dupOrds[1].NodeID != "c10dup2" {
		t.Fatalf("expected duplicate_ordinal for c10dup1 and c10dup2 only, got %+v", dupOrds)
	}
	dupTitles := findDiags(rep.Diagnostics, libricore.DiagOutlineDuplicateTitle)
	if len(dupTitles) != 1 || dupTitles[0].NodeID != "v1b" {
		t.Fatalf("expected duplicate bare volume title v1b flagged, got %+v", dupTitles)
	}
}
