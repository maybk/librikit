package outline_test

import (
	"testing"

	"librikit/libricore"
	"librikit/libricore/outline"
)

func hasAuditDiag(diags []libricore.Diagnostic, code string) bool {
	for _, d := range diags {
		if d.Code == code {
			return true
		}
	}
	return false
}

func TestAuditFullTextAndStyleDetection(t *testing.T) {
	full := outline.Audit([]outline.AuditEntry{
		{ID: "c1", Kind: libricore.NodeFullText, Level: libricore.LevelChapter, Line: -1, Runes: 500},
	}, outline.AuditOptions{})
	if full.Style != libricore.StyleFlat {
		t.Fatalf("expected flat style, got %s", full.Style)
	}
	if len(full.Diagnostics) != 1 || full.Diagnostics[0].Code != libricore.DiagOutlineNoHeading {
		t.Fatalf("expected single no_heading diagnostic, got %+v", full.Diagnostics)
	}

	volStyle := outline.Audit([]outline.AuditEntry{
		{ID: "v1", Kind: libricore.NodeHeading, Title: "第一卷 启程", Level: libricore.LevelVolume, HasTitleLine: true, Line: -1, Runes: 6, BodyRunes: 0, HasBodyRunes: true},
		{ID: "c1", Kind: libricore.NodeHeading, Title: "第一章 初遇", Ordinal: new(1), Level: libricore.LevelChapter, HasTitleLine: true, Line: -1, Runes: 200, BodyRunes: 195, HasBodyRunes: true},
	}, outline.AuditOptions{})
	if volStyle.Style != libricore.StyleVolumeChapter {
		t.Fatalf("expected volume_chapter style, got %s", volStyle.Style)
	}
	if len(volStyle.Diagnostics) != 0 {
		t.Fatalf("volume container with empty body should not emit diagnostics, got %+v", volStyle.Diagnostics)
	}
}

func TestAuditAllStructuralDiagnosticsAndBoundaries(t *testing.T) {
	entries := []outline.AuditEntry{
		// 卷 -> 节 触发 level_jump；空卷自身不报 tiny_chapter
		{ID: "v1", Kind: libricore.NodeHeading, Title: "第一卷", Level: libricore.LevelVolume, HasTitleLine: true, Line: -1, Runes: 3, BodyRunes: 0, HasBodyRunes: true},
		{ID: "s1", Kind: libricore.NodeHeading, Title: "第一节 序幕", Level: libricore.LevelSection, HasTitleLine: true, Line: -1, Runes: 300, BodyRunes: 294, HasBodyRunes: true},
		// 第 1 章 -> 第 3 章触发 ordinal_gap (缺 2)
		{ID: "c1", Kind: libricore.NodeHeading, Title: "第1章 起步", RawTitle: "第1章 起步", Ordinal: new(1), Level: libricore.LevelChapter, HasTitleLine: true, Line: -1, Runes: 1200, BodyRunes: 1194, HasBodyRunes: true},
		{ID: "c3", Kind: libricore.NodeHeading, Title: "第3章 远行", RawTitle: "第3章 远行", Ordinal: new(3), Level: libricore.LevelChapter, HasTitleLine: true, Line: -1, Runes: 1200, BodyRunes: 1194, HasBodyRunes: true},
		// 夹在第 3 章与第 4 章之间且骨架不一致的章，触发 suspicious_title + ordinal_reorder(3->2)
		{ID: "cs", Kind: libricore.NodeHeading, Title: "2、路上闲谈", RawTitle: "2、路上闲谈", Ordinal: new(2), Level: libricore.LevelChapter, HasTitleLine: true, Line: -1, Runes: 300, BodyRunes: 294, HasBodyRunes: true},
		{ID: "c4", Kind: libricore.NodeHeading, Title: "第4章 归来", RawTitle: "第4章 归来", Ordinal: new(4), Level: libricore.LevelChapter, HasTitleLine: true, Line: -1, Runes: 1200, BodyRunes: 1194, HasBodyRunes: true},
		// 相邻重名 + 空章（含空格标题，BodyRunes 应精确为 0）
		{ID: "c4dup", Kind: libricore.NodeHeading, Title: "第4章 归来", RawTitle: "第4章 归来", Ordinal: new(4), Level: libricore.LevelChapter, HasTitleLine: true, Line: -1, Runes: 6, BodyRunes: 0, HasBodyRunes: true},
		// 超大章 (>50000)
		{ID: "c5", Kind: libricore.NodeHeading, Title: "第5章 长卷", RawTitle: "第5章 长卷", Ordinal: new(5), Level: libricore.LevelChapter, HasTitleLine: true, Line: -1, Runes: 60000, BodyRunes: 59994, HasBodyRunes: true},
		// 作者感言标题关键词
		{ID: "c6", Kind: libricore.NodeHeading, Title: "上架感言", Level: libricore.LevelChapter, HasTitleLine: true, Line: -1, Runes: 200, BodyRunes: 196, HasBodyRunes: true},
	}

	res := outline.Audit(entries, outline.AuditOptions{DefaultRuleID: "builtin:cn-chapter"})
	wantCodes := []string{
		libricore.DiagOutlineLevelJump,
		libricore.DiagOutlineOrdinalGap,
		libricore.DiagOutlineOrdinalReorder,
		libricore.DiagOutlineSuspiciousTitle,
		libricore.DiagOutlineDuplicateTitle,
		libricore.DiagOutlineTinyChapter,
		libricore.DiagOutlineOversized,
		libricore.DiagOutlineAuthorNote,
	}
	for _, code := range wantCodes {
		if !hasAuditDiag(res.Diagnostics, code) {
			t.Errorf("missing expected diagnostic %s in %+v", code, res.Diagnostics)
		}
	}

	for _, d := range res.Diagnostics {
		if d.Line != -1 {
			t.Errorf("expected Line=-1 for managed audit entry, got %+v", d)
		}
		if d.Code == libricore.DiagOutlineTinyChapter && d.Params["runes"] != "0" {
			t.Errorf("expected exact 0 body runes for empty chapter with space in title, got %+v", d.Params)
		}
	}
}

func TestAuditSkipsSuspiciousForEditedOrManualSplit(t *testing.T) {
	entries := []outline.AuditEntry{
		{ID: "c1", Kind: libricore.NodeHeading, Title: "第1章 开始", RawTitle: "第1章 开始", Ordinal: new(1), Level: libricore.LevelChapter, HasTitleLine: true, Line: -1, Runes: 1000, BodyRunes: 994, HasBodyRunes: true},
		{ID: "cm", Kind: libricore.NodeHeading, Title: "插曲", RawTitle: "插曲", Level: libricore.LevelChapter, HasTitleLine: true, Line: -1, Runes: 1000, BodyRunes: 998, HasBodyRunes: true, RuleID: outline.RuleIDManualSplit},
		{ID: "c2", Kind: libricore.NodeHeading, Title: "第2章 继续", RawTitle: "第2章 继续", Ordinal: new(2), Level: libricore.LevelChapter, HasTitleLine: true, Line: -1, Runes: 1000, BodyRunes: 994, HasBodyRunes: true},
		{ID: "ce", Kind: libricore.NodeHeading, Title: "自定义标题", RawTitle: "自定义标题", Level: libricore.LevelChapter, HasTitleLine: true, Line: -1, Runes: 1000, BodyRunes: 995, HasBodyRunes: true, Edited: true},
		{ID: "c3", Kind: libricore.NodeHeading, Title: "第3章 终章", RawTitle: "第3章 终章", Ordinal: new(3), Level: libricore.LevelChapter, HasTitleLine: true, Line: -1, Runes: 1000, BodyRunes: 994, HasBodyRunes: true},
	}
	res := outline.Audit(entries, outline.AuditOptions{})
	if hasAuditDiag(res.Diagnostics, libricore.DiagOutlineSuspiciousTitle) {
		t.Fatalf("manual split or edited chapters should not emit suspicious_title, got %+v", res.Diagnostics)
	}
}

func TestAuthorNoteHeadHeuristicShared(t *testing.T) {
	head := "抱歉大家，我今天临时有事，这一章先请假，明天恢复更新谢谢读者们的月票。"
	if !outline.IsAuthorNoteHead(head, 80) {
		t.Fatalf("expected short author note head to be detected")
	}
	if outline.IsAuthorNoteHead(head, outline.AuthorNoteMaxBodyRunes+1) {
		t.Fatalf("long chapter body should not be flagged as author note")
	}
}
