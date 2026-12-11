package library

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"librikit/internal/apperr"
	"librikit/internal/storage"
	"librikit/libricore"
)

func hasBookDiag(diags []libricore.Diagnostic, code string) bool {
	for _, d := range diags {
		if d.Code == code {
			return true
		}
	}
	return false
}

func assertNoDanglingOrSourceLines(t *testing.T, state BookState) {
	t.Helper()
	valid := make(map[string]ChapterEntry, len(state.Outline.Chapters))
	for _, ch := range state.Outline.Chapters {
		valid[ch.ID] = ch
	}
	for _, d := range state.Book.Diagnostics {
		var ch ChapterEntry
		hasNode := false
		if d.NodeID != "" {
			var ok bool
			ch, ok = valid[d.NodeID]
			if !ok {
				t.Fatalf("dangling diagnostic nodeId %q not in active outline: %+v", d.NodeID, d)
			}
			hasNode = true
		}
		if len(d.Candidates) == 0 {
			if d.Line != -1 {
				t.Fatalf("managed diagnostic without chapter candidates must normalize Line=-1, got %+v", d)
			}
			continue
		}
		if !hasNode || d.Line < 0 || d.Line >= ch.Lines {
			t.Fatalf("managed diagnostic candidate anchor line out of chapter range [0,%d): %+v", ch.Lines, d)
		}
		for _, c := range d.Candidates {
			if c.Line < 0 || c.Line >= ch.Lines {
				t.Fatalf("candidate line %d out of chapter range [0,%d): %+v", c.Line, ch.Lines, d)
			}
		}
	}
}

func writeTempBook(t *testing.T, name, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
		t.Fatalf("write temp book: %v", err)
	}
	return p
}

func TestDiagnosticsRefreshOnMergeAttachDeleteRestore(t *testing.T) {
	mgr := NewManager(t.TempDir(), "")
	body := strings.Repeat("这是足够长的一段正常故事正文内容，包含人物对话与场景描写。", 6)
	raw := strings.Join([]string{
		"第一章 起航",
		body,
		"第二章 空目录",
		"",
		"第三章 继续前行",
		body,
		"1、一段像正文标题的误判句",
		body,
		"第四章 抵达港口",
		body,
	}, "\n")
	src := writeTempBook(t, "merge_refresh.txt", raw)

	state, err := mgr.ImportFile(context.Background(), src, storage.BookMetadataPatch{}, "UTF-8", libricore.RecognitionSpec{Mode: libricore.RecognitionModeAuto}, nil)
	if err != nil {
		t.Fatalf("ImportFile: %v", err)
	}
	assertNoDanglingOrSourceLines(t, state)
	if !hasBookDiag(state.Book.Diagnostics, libricore.DiagOutlineTinyChapter) {
		t.Fatalf("expected tiny_chapter on empty chapter, got %+v", state.Book.Diagnostics)
	}

	var emptyChID string
	for _, ch := range state.Outline.Chapters {
		if strings.Contains(ch.Title, "空目录") {
			emptyChID = ch.ID
			break
		}
	}
	if emptyChID == "" {
		t.Fatalf("expected to locate empty chapter in %+v", state.Outline.Chapters)
	}

	// 将空目录章并入上一章后，tiny_chapter 诊断应立即消失，且不残留指向旧章节的悬空诊断。
	attached, _, err := mgr.AttachChapter(state.Book.ID, emptyChID, "previous")
	if err != nil {
		t.Fatalf("AttachChapter: %v", err)
	}
	assertNoDanglingOrSourceLines(t, attached)
	if hasBookDiag(attached.Book.Diagnostics, libricore.DiagOutlineTinyChapter) {
		t.Fatalf("tiny_chapter should clear after attaching empty chapter, got %+v", attached.Book.Diagnostics)
	}

	// 删除一个会制造跳号/重名或告警的章节入回收站，再恢复，验证实时重算闭环。
	var ch3ID string
	for _, ch := range attached.Outline.Chapters {
		if strings.Contains(ch.Title, "第三章") {
			ch3ID = ch.ID
			break
		}
	}
	if ch3ID == "" {
		t.Fatalf("expected chapter 3 in %+v", attached.Outline.Chapters)
	}
	afterDel, err := mgr.DeleteChapters(state.Book.ID, []string{ch3ID})
	if err != nil {
		t.Fatalf("DeleteChapters: %v", err)
	}
	assertNoDanglingOrSourceLines(t, afterDel)
	if !hasBookDiag(afterDel.Book.Diagnostics, libricore.DiagOutlineOrdinalGap) {
		t.Fatalf("deleting chapter 3 should surface ordinal_gap, got %+v", afterDel.Book.Diagnostics)
	}

	afterRestore, err := mgr.RestoreChapters(state.Book.ID, []string{ch3ID})
	if err != nil {
		t.Fatalf("RestoreChapters: %v", err)
	}
	assertNoDanglingOrSourceLines(t, afterRestore)
	for _, d := range afterRestore.Book.Diagnostics {
		if d.Code == libricore.DiagOutlineOrdinalGap && d.Params["missing"] == "3" {
			t.Fatalf("restoring chapter 3 should clear missing-3 ordinal_gap, got %+v", afterRestore.Book.Diagnostics)
		}
	}
}

func TestDiagnosticsRefreshOnSplitRenameLevelBodyCleanAndRevert(t *testing.T) {
	mgr := NewManager(t.TempDir(), "")
	// 1. 全文无标题 -> 行内拆章后应清除 no_heading，且首节点降级为 front_matter。
	plainSrc := writeTempBook(t, "plain.txt", "第一段前言说明内容足够长。\n"+strings.Repeat("正文继续展开。", 20)+"\n故事正式开始\n"+strings.Repeat("更多正文内容。", 20))
	plainState, err := mgr.ImportFile(context.Background(), plainSrc, storage.BookMetadataPatch{}, "UTF-8", libricore.RecognitionSpec{Mode: libricore.RecognitionModeAuto}, nil)
	if err != nil {
		t.Fatalf("ImportFile plain: %v", err)
	}
	if !hasBookDiag(plainState.Book.Diagnostics, libricore.DiagOutlineNoHeading) {
		t.Fatalf("expected no_heading on plain text, got %+v", plainState.Book.Diagnostics)
	}
	splitPlain, _, err := mgr.SplitChapter(plainState.Book.ID, plainState.Outline.Chapters[0].ID, 2, "第一章 正式开始", libricore.LevelChapter)
	if err != nil {
		t.Fatalf("SplitChapter plain: %v", err)
	}
	assertNoDanglingOrSourceLines(t, splitPlain)
	if hasBookDiag(splitPlain.Book.Diagnostics, libricore.DiagOutlineNoHeading) {
		t.Fatalf("no_heading should disappear after splitting plain text, got %+v", splitPlain.Book.Diagnostics)
	}
	if splitPlain.Outline.Chapters[0].Kind != libricore.NodeFrontMatter {
		t.Fatalf("expected first node to downgrade to front_matter, got %s", splitPlain.Outline.Chapters[0].Kind)
	}

	// 2. 超大章(>12000字，内藏未识别第二章，含 Markdown 井号前缀与多余空格) + 缺号(1 -> 3) -> 探针定位后以清理标题拆出第二章，且不重复残留在正文首行。
	normalBody := strings.Repeat("这是正常章节的故事正文内容与对话描述。", 10)
	hugeHalf := strings.Repeat("长篇叙述段落不断推进情节发展与人物命运。\n", 350) // ~7,000 runes per half, ~14,000 total
	gapOversizedRaw := "第一章 开始\n" + hugeHalf + "### 第二章  隐藏章节\n" + hugeHalf + "第三章 结局\n" + normalBody
	gapOversizedSrc := writeTempBook(t, "gap_oversized.txt", gapOversizedRaw)
	customGapSpec := libricore.RecognitionSpec{
		Mode: libricore.RecognitionModeManual,
		Custom: &libricore.CustomRuleSpec{
			Syntax:  "regex",
			Pattern: `^第[一三]章\s+.+$`,
			Level:   libricore.LevelChapter,
		},
	}
	goState, err := mgr.ImportFile(context.Background(), gapOversizedSrc, storage.BookMetadataPatch{}, "UTF-8", customGapSpec, nil)
	if err != nil {
		t.Fatalf("ImportFile gap_oversized: %v", err)
	}
	assertNoDanglingOrSourceLines(t, goState)
	if !hasBookDiag(goState.Book.Diagnostics, libricore.DiagOutlineOversized) ||
		!hasBookDiag(goState.Book.Diagnostics, libricore.DiagOutlineOrdinalGap) {
		t.Fatalf("expected oversized + ordinal_gap before split, got %+v", goState.Book.Diagnostics)
	}
	// 验证正文探针精准定位隐藏的「### 第二章  隐藏章节」（0-based 行号 350），并以清理后标题直接驱动 SplitChapter 收敛告警且不重复残留标题行。
	var splitAction libricore.DiagnosticAction
	for _, d := range goState.Book.Diagnostics {
		if d.Code == libricore.DiagOutlineOversized && len(d.Actions) > 0 && d.Actions[0].Kind == libricore.DiagActionSplitAtLine {
			splitAction = d.Actions[0]
			break
		}
	}
	if splitAction.Line != 350 || splitAction.Title != "第二章 隐藏章节" || splitAction.Level != libricore.LevelChapter {
		t.Fatalf("unexpected content probe split action: %+v in %+v", splitAction, goState.Book.Diagnostics)
	}
	splitOversized, newChID, err := mgr.SplitChapter(goState.Book.ID, goState.Outline.Chapters[0].ID, splitAction.Line, splitAction.Title, splitAction.Level)
	if err != nil {
		t.Fatalf("SplitChapter oversized: %v", err)
	}
	newWin, err := mgr.ReadChapterWindow(goState.Book.ID, newChID, 0, 5, 4096)
	if err != nil {
		t.Fatalf("ReadChapterWindow split chapter: %v", err)
	}
	if len(newWin.Lines) > 0 && strings.Contains(newWin.Lines[0], "隐藏章节") {
		t.Fatalf("split chapter body should consume decorated anchor heading line, got first line %q", newWin.Lines[0])
	}
	assertNoDanglingOrSourceLines(t, splitOversized)
	if hasBookDiag(splitOversized.Book.Diagnostics, libricore.DiagOutlineOversized) {
		t.Fatalf("oversized should clear after splitting into two normal chapters, got %+v", splitOversized.Book.Diagnostics)
	}
	if hasBookDiag(splitOversized.Book.Diagnostics, libricore.DiagOutlineOrdinalGap) {
		t.Fatalf("ordinal_gap should clear after splitting out missing chapter 2, got %+v", splitOversized.Book.Diagnostics)
	}

	// 3. 多类结构诊断联动：改名、调级、正文编辑与还原、全书清洗。
	gapBookRaw := strings.Join([]string{
		"第一章 起步",
		normalBody,
		"第三章 跨越",
		normalBody,
		"第三章 跨越",
		normalBody,
		"番外 上架感言",
		normalBody,
		"第四章 空章",
		"",
	}, "\n")
	src := writeTempBook(t, "multi_diag.txt", gapBookRaw)
	st, err := mgr.ImportFile(context.Background(), src, storage.BookMetadataPatch{}, "UTF-8", libricore.RecognitionSpec{Mode: libricore.RecognitionModeAuto}, nil)
	if err != nil {
		t.Fatalf("ImportFile multi_diag: %v", err)
	}
	assertNoDanglingOrSourceLines(t, st)
	if !hasBookDiag(st.Book.Diagnostics, libricore.DiagOutlineOrdinalGap) ||
		!hasBookDiag(st.Book.Diagnostics, libricore.DiagOutlineDuplicateTitle) ||
		!hasBookDiag(st.Book.Diagnostics, libricore.DiagOutlineAuthorNote) ||
		!hasBookDiag(st.Book.Diagnostics, libricore.DiagOutlineTinyChapter) {
		t.Fatalf("expected gap/duplicate/author_note/tiny diagnostics, got %+v", st.Book.Diagnostics)
	}

	// 把第一个「第三章 跨越」改为「第二章 过渡」，同时消除 ordinal_gap 与 duplicate_title。
	renameTitle := "第二章 过渡"
	mutRename, err := mgr.EditChapterMeta(st.Book.ID, st.Outline.Chapters[1].ID, &renameTitle, nil)
	if err != nil {
		t.Fatalf("EditChapterMeta rename: %v", err)
	}
	if mutRename.Chapter.Ordinal == nil || *mutRename.Chapter.Ordinal != 2 {
		t.Fatalf("expected refreshed ordinal=2, got %+v", mutRename.Chapter.Ordinal)
	}
	if hasBookDiag(mutRename.Book.Diagnostics, libricore.DiagOutlineOrdinalGap) {
		t.Fatalf("ordinal_gap should clear after fixing chapter number, got %+v", mutRename.Book.Diagnostics)
	}
	if hasBookDiag(mutRename.Book.Diagnostics, libricore.DiagOutlineDuplicateTitle) {
		t.Fatalf("duplicate_title should clear after rename, got %+v", mutRename.Book.Diagnostics)
	}

	// 把「上架感言」（正常正文）改为普通标题后，author_note 应实时消失。
	noteFixed := "第三章续 番外旅程"
	mutNote, err := mgr.EditChapterMeta(st.Book.ID, st.Outline.Chapters[3].ID, &noteFixed, nil)
	if err != nil {
		t.Fatalf("EditChapterMeta note: %v", err)
	}
	if hasBookDiag(mutNote.Book.Diagnostics, libricore.DiagOutlineAuthorNote) {
		t.Fatalf("author_note triggered only by title should clear after rename, got %+v", mutNote.Book.Diagnostics)
	}

	// 给空章补写正文 -> tiny_chapter 消失；RevertChapter 还原回空正文 -> tiny_chapter 回归。
	emptyID := st.Outline.Chapters[4].ID
	mutSave, err := mgr.SaveChapterContent(st.Book.ID, emptyID, nil, normalBody)
	if err != nil {
		t.Fatalf("SaveChapterContent: %v", err)
	}
	if hasBookDiag(mutSave.Book.Diagnostics, libricore.DiagOutlineTinyChapter) {
		t.Fatalf("tiny_chapter should clear after filling body, got %+v", mutSave.Book.Diagnostics)
	}
	mutRev, err := mgr.RevertChapter(st.Book.ID, emptyID)
	if err != nil {
		t.Fatalf("RevertChapter: %v", err)
	}
	if !hasBookDiag(mutRev.Book.Diagnostics, libricore.DiagOutlineTinyChapter) {
		t.Fatalf("tiny_chapter should return after reverting body to empty, got %+v", mutRev.Book.Diagnostics)
	}

	// 将空章调级为卷容器 -> tiny_chapter 消失，且 OutlineStyle 升级为 volume_chapter。
	volLevel := libricore.LevelVolume
	mutVol, err := mgr.EditChapterMeta(st.Book.ID, emptyID, nil, &volLevel)
	if err != nil {
		t.Fatalf("EditChapterMeta level: %v", err)
	}
	if hasBookDiag(mutVol.Book.Diagnostics, libricore.DiagOutlineTinyChapter) {
		t.Fatalf("volume container should not report tiny_chapter, got %+v", mutVol.Book.Diagnostics)
	}
	if mutVol.Book.OutlineStyle != libricore.StyleVolumeChapter {
		t.Fatalf("expected OutlineStyle=volume_chapter, got %s", mutVol.Book.OutlineStyle)
	}

	// 全书清洗删除某章全部广告行后，应实时新增 tiny_chapter。
	adSrc := writeTempBook(t, "clean_diag.txt", "第一章 正常\n"+normalBody+"\n第二章 全是广告\n最新章节请访问 www.example.com\n")
	adState, err := mgr.ImportFile(context.Background(), adSrc, storage.BookMetadataPatch{}, "UTF-8", libricore.RecognitionSpec{Mode: libricore.RecognitionModeAuto}, nil)
	if err != nil {
		t.Fatalf("ImportFile ad: %v", err)
	}
	cleanedState, rep, err := mgr.ApplyClean(context.Background(), adState.Book.ID, libricore.CleanSpec{
		Rules: []libricore.CleanRuleSpec{{
			ID:      "del-ad",
			Kind:    "delete-line",
			Pattern: "www.example.com",
			Enabled: true,
		}},
	})
	if err != nil || !rep.Changed {
		t.Fatalf("ApplyClean: changed=%v err=%v", rep.Changed, err)
	}
	assertNoDanglingOrSourceLines(t, cleanedState)
	if !hasBookDiag(cleanedState.Book.Diagnostics, libricore.DiagOutlineTinyChapter) {
		t.Fatalf("cleaning chapter down to empty should emit tiny_chapter, got %+v", cleanedState.Book.Diagnostics)
	}
}

func TestOpenBookHealsLegacySourceLinesAndDanglingDiagnostics(t *testing.T) {
	mgr := NewManager(t.TempDir(), "")
	body := strings.Repeat("这是足够长的一段正常故事正文内容，用于验证旧书自愈。", 6)
	src := writeTempBook(t, "legacy_heal.txt", "第一章 启程\n"+body+"\n第二章 归航\n"+body)
	st, err := mgr.ImportFile(context.Background(), src, storage.BookMetadataPatch{}, "UTF-8", libricore.RecognitionSpec{Mode: libricore.RecognitionModeAuto}, nil)
	if err != nil {
		t.Fatalf("ImportFile: %v", err)
	}

	// 模拟历史版本留下的脏 manifest：含原文件绝对行号、悬空 nodeId 与滞后 OutlineStyle。
	dir, err := mgr.bookDir(st.Book.ID)
	if err != nil {
		t.Fatalf("bookDir: %v", err)
	}
	legacy := st.Book
	legacy.OutlineStyle = libricore.StylePartVolumeChapter
	legacy.Diagnostics = []libricore.Diagnostic{
		{Code: libricore.DiagOutlineTinyChapter, Severity: libricore.SeverityInfo, NodeID: "01944000-0000-7000-8000-deadbeef0001", Line: 12840, Params: map[string]string{"runes": "0"}},
		{Code: libricore.DiagOutlineRecovered, Severity: libricore.SeverityInfo, NodeID: st.Outline.Chapters[0].ID, Line: 500, Params: map[string]string{"ordinal": "1"}},
		{Code: libricore.DiagTextIOLowConfidence, Severity: libricore.SeverityWarning, Line: 0, Params: map[string]string{"charset": "GB18030", "confidence": "0.60"}},
	}
	if err := writeJSONPrivate(filepath.Join(dir, manifestFileName), legacy); err != nil {
		t.Fatalf("write legacy manifest: %v", err)
	}

	healed, err := mgr.OpenBook(context.Background(), st.Book.ID)
	if err != nil {
		t.Fatalf("OpenBook: %v", err)
	}
	assertNoDanglingOrSourceLines(t, healed)
	if healed.Book.Revision != st.Book.Revision {
		t.Fatalf("OpenBook healing should not bump content revision: got %d want %d", healed.Book.Revision, st.Book.Revision)
	}
	if healed.Book.OutlineStyle != libricore.StyleFlat {
		t.Fatalf("expected healed OutlineStyle=flat, got %s", healed.Book.OutlineStyle)
	}
	if hasBookDiag(healed.Book.Diagnostics, libricore.DiagOutlineTinyChapter) {
		t.Fatalf("dangling tiny_chapter should be purged on OpenBook, got %+v", healed.Book.Diagnostics)
	}
	if !hasBookDiag(healed.Book.Diagnostics, libricore.DiagOutlineRecovered) || !hasBookDiag(healed.Book.Diagnostics, libricore.DiagTextIOLowConfidence) {
		t.Fatalf("valid recovered and global textio diagnostics should be preserved with Line=-1, got %+v", healed.Book.Diagnostics)
	}
}

func TestIncrementalOversizedProbeReuseAndLegacyMigration(t *testing.T) {
	mgr := NewManager(t.TempDir(), "")
	bigFiller := strings.Repeat("云海翻涌松涛阵阵，少年负剑独行于苍茫古道之中。\n", 950)
	normalBody := strings.Repeat("普通章节正文内容。", 40)
	// 手动选中文主规则时，正文内混入的英文标题不会被识别阶段切分，而会由 diagnose 内置探针发现。
	raw := "第一章 巨章\n" + bigFiller + "Chapter 2 Hidden Title\n" + bigFiller + "第二章 正常\n" + normalBody + "\n"
	src := writeTempBook(t, "incremental_probe.txt", raw)

	st, err := mgr.ImportFile(context.Background(), src, storage.BookMetadataPatch{}, "UTF-8", libricore.RecognitionSpec{
		Mode:  libricore.RecognitionModeManual,
		Rules: []string{"builtin:cn-chapter"},
	}, nil)
	if err != nil {
		t.Fatalf("ImportFile: %v", err)
	}
	bigID := st.Outline.Chapters[0].ID
	normalID := st.Outline.Chapters[1].ID

	findOversized := func(diags []libricore.Diagnostic) *libricore.Diagnostic {
		for i := range diags {
			if diags[i].Code == libricore.DiagOutlineOversized && diags[i].NodeID == bigID {
				return &diags[i]
			}
		}
		return nil
	}
	initialOver := findOversized(st.Book.Diagnostics)
	if initialOver == nil || initialOver.Source != libricore.SourceDiagnose || len(initialOver.Candidates) == 0 {
		t.Fatalf("expected import to populate diagnose oversized candidates, got %+v", st.Book.Diagnostics)
	}

	// 1. 编辑另一章正文或仅重命名超大章标题后，超大章探针快照保持完好不丢失。
	saved, err := mgr.SaveChapterContent(st.Book.ID, normalID, nil, normalBody+"\n补充一行。")
	if err != nil {
		t.Fatalf("SaveChapterContent: %v", err)
	}
	afterSave := findOversized(saved.Book.Diagnostics)
	if afterSave == nil || len(afterSave.Candidates) != len(initialOver.Candidates) {
		t.Fatalf("expected oversized candidates preserved across sibling save, got %+v", afterSave)
	}

	renamedTitle := "第一章 巨章改名"
	renamed, err := mgr.EditChapterMeta(st.Book.ID, bigID, &renamedTitle, nil)
	if err != nil {
		t.Fatalf("EditChapterMeta: %v", err)
	}
	afterRename := findOversized(renamed.Book.Diagnostics)
	if afterRename == nil || len(afterRename.Candidates) != len(initialOver.Candidates) {
		t.Fatalf("expected oversized candidates preserved across rename, got %+v", afterRename)
	}

	// 2. 模拟历史旧书 manifest（DiagOutlineOversized 缺失 Source 与 Candidates），OpenBook 自动迁移补探一次。
	dir, err := mgr.bookDir(st.Book.ID)
	if err != nil {
		t.Fatalf("bookDir: %v", err)
	}
	legacy := renamed.Book
	legacy.Diagnostics = []libricore.Diagnostic{{
		Code:     libricore.DiagOutlineOversized,
		Severity: libricore.SeverityWarning,
		NodeID:   bigID,
		Line:     -1,
		Params:   map[string]string{"runes": "45000"},
	}}
	if err := writeJSONPrivate(filepath.Join(dir, manifestFileName), legacy); err != nil {
		t.Fatalf("write legacy manifest: %v", err)
	}
	migrated, err := mgr.OpenBook(context.Background(), st.Book.ID)
	if err != nil {
		t.Fatalf("OpenBook migrate: %v", err)
	}
	migratedOver := findOversized(migrated.Book.Diagnostics)
	if migratedOver == nil || migratedOver.Source != libricore.SourceDiagnose || len(migratedOver.Candidates) == 0 {
		t.Fatalf("expected OpenBook to migrate legacy oversized diagnostic with candidates, got %+v", migrated.Book.Diagnostics)
	}

	// 3. 取消上下文调用 refreshBookDiagnostics / OpenBook 时必须返回 CodeCanceled 且不覆写旧 manifest，
	// 防止不完整探针结果写入负缓存污染后续开书迁移。
	if err := writeJSONPrivate(filepath.Join(dir, manifestFileName), legacy); err != nil {
		t.Fatalf("rewrite legacy manifest: %v", err)
	}
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()

	probeManifest := legacy
	if err := refreshBookDiagnostics(canceledCtx, dir, &probeManifest, migrated.Outline, diagRefreshOptions{}); apperr.CodeOf(err) != apperr.CodeCanceled {
		t.Fatalf("refreshBookDiagnostics canceled code = %q, want %q (err=%v)", apperr.CodeOf(err), apperr.CodeCanceled, err)
	}
	if len(probeManifest.Diagnostics) != 1 || probeManifest.Diagnostics[0].Source != "" {
		t.Fatalf("canceled refreshBookDiagnostics must not mutate manifest diagnostics, got %+v", probeManifest.Diagnostics)
	}

	if _, err := mgr.OpenBook(canceledCtx, st.Book.ID); apperr.CodeOf(err) != apperr.CodeCanceled {
		t.Fatalf("OpenBook canceled code = %q, want %q (err=%v)", apperr.CodeOf(err), apperr.CodeCanceled, err)
	}
	afterCanceledOpen, err := mgr.OpenBook(context.Background(), st.Book.ID)
	if err != nil {
		t.Fatalf("OpenBook after canceled attempt: %v", err)
	}
	reMigrated := findOversized(afterCanceledOpen.Book.Diagnostics)
	if reMigrated == nil || reMigrated.Source != libricore.SourceDiagnose || len(reMigrated.Candidates) == 0 {
		t.Fatalf("expected legacy manifest preserved after canceled OpenBook and migrated on next open, got %+v", afterCanceledOpen.Book.Diagnostics)
	}
}
