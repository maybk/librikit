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
	"librikit/libricore/merge"
	"librikit/libricore/pipeline"
)

func writeSampleBook(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatalf("write sample book: %v", err)
	}
	return p
}

const sampleNovelText = "第一章 起风\n第一行正文\n第二行正文\n\n第二章 远行\n远行第一段\n广告：欢迎访问测试站点\n远行第二段\n\n第三章 归途\n归途第一段\n归途第二段\n"

func TestImportReadEditAndDeleteLifecycle(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	extDir := t.TempDir()
	srcPath := writeSampleBook(t, extDir, "《山海行》作者：陈默.txt", sampleNovelText)

	mgr := NewManager(root)
	if err := mgr.BootstrapRecover(t.Context()); err != nil {
		t.Fatalf("BootstrapRecover: %v", err)
	}

	defaultRec := libricore.DefaultRecipe().Recognition
	state, err := mgr.ImportFile(t.Context(), srcPath, storage.BookMetadataPatch{}, "", defaultRec, nil)
	if err != nil {
		t.Fatalf("ImportFile: %v", err)
	}
	if state.Book.Name != "山海行" || state.Book.Author != "陈默" {
		t.Fatalf("unexpected parsed metadata: name=%q author=%q", state.Book.Name, state.Book.Author)
	}
	if len(state.Outline.Chapters) != 3 {
		t.Fatalf("expected 3 chapters, got %d", len(state.Outline.Chapters))
	}
	firstCh := state.Outline.Chapters[0]
	if !firstCh.HasTitleLine || !strings.Contains(firstCh.Title, "起风") {
		t.Fatalf("unexpected first chapter: %+v", firstCh)
	}

	// 验证标题与正文严格分离：chapters/<id>.txt 中不包含标题行。
	win, err := mgr.ReadChapterWindow(state.Book.ID, firstCh.ID, 0, 10, 4096)
	if err != nil {
		t.Fatalf("ReadChapterWindow: %v", err)
	}
	if len(win.Lines) == 0 || strings.Contains(win.Lines[0], "第一章") {
		t.Fatalf("chapter body should not include heading line: %+v", win.Lines)
	}
	if win.Lines[0] != "第一行正文" {
		t.Fatalf("expected first body line '第一行正文', got %q", win.Lines[0])
	}

	// 分页读取验证。
	winPage1, err := mgr.ReadChapterWindow(state.Book.ID, firstCh.ID, 0, 1, 4096)
	if err != nil {
		t.Fatalf("ReadChapterWindow page1: %v", err)
	}
	if !winPage1.Truncated || winPage1.NextLine != 1 || len(winPage1.Lines) != 1 {
		t.Fatalf("unexpected page1 window: %+v", winPage1)
	}
	winPage2, err := mgr.ReadChapterWindow(state.Book.ID, firstCh.ID, 1, 5, 4096)
	if err != nil {
		t.Fatalf("ReadChapterWindow page2: %v", err)
	}
	if !winPage2.HasPrev || winPage2.StartLine != 1 || winPage2.Lines[0] != "第二行正文" {
		t.Fatalf("unexpected page2 window: %+v", winPage2)
	}

	// 编辑正文并保存，确认外部原件丝毫未动。
	editContent, err := mgr.ReadChapterForEdit(state.Book.ID, firstCh.ID)
	if err != nil {
		t.Fatalf("ReadChapterForEdit: %v", err)
	}
	if !strings.Contains(editContent.Text, "第一行正文") {
		t.Fatalf("unexpected edit text: %q", editContent.Text)
	}
	newTitle := "第一章 新风起"
	updated, err := mgr.SaveChapterContent(state.Book.ID, firstCh.ID, &newTitle, "修订后的正文\n第二行")
	if err != nil {
		t.Fatalf("SaveChapterContent: %v", err)
	}
	if updated.Book.Revision <= state.Book.Revision {
		t.Fatalf("expected revision bump, got %d <= %d", updated.Book.Revision, state.Book.Revision)
	}
	if !updated.Outline.Chapters[0].Edited || updated.Outline.Chapters[0].Title != newTitle {
		t.Fatalf("expected edited flag and updated title: %+v", updated.Outline.Chapters[0])
	}
	if updated.Book.Stats.EditedChapters != 1 {
		t.Fatalf("expected EditedChapters=1, got %d", updated.Book.Stats.EditedChapters)
	}

	// 元数据更新与目录列表排序验证。
	metaBook, err := mgr.UpdateBookMeta(state.Book.ID, storage.BookMetadataPatch{
		Name:   "山海行·修订版",
		Author: "沈知行",
		Genre:  "玄幻",
	})
	if err != nil {
		t.Fatalf("UpdateBookMeta: %v", err)
	}
	if metaBook.Name != "山海行·修订版" || metaBook.Genre != "玄幻" {
		t.Fatalf("unexpected updated book meta: %+v", metaBook)
	}
	list, err := mgr.ListBooks()
	if err != nil || len(list) != 1 || list[0].ID != state.Book.ID {
		t.Fatalf("ListBooks unexpected: list=%+v err=%v", list, err)
	}

	// 删除受管书籍后，受管目录消失但外部原文件保持完好。
	if err := mgr.DeleteBook(state.Book.ID); err != nil {
		t.Fatalf("DeleteBook: %v", err)
	}
	if _, err := os.Stat(srcPath); err != nil {
		t.Fatalf("external original file must remain untouched: %v", err)
	}
	listAfter, err := mgr.ListBooks()
	if err != nil || len(listAfter) != 0 {
		t.Fatalf("expected empty library after delete, got %+v err=%v", listAfter, err)
	}
}

func TestReadChapterForEditOversizeRejected(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	extDir := t.TempDir()
	bigBody := strings.Repeat("这是一段很长的测试正文内容用于验证编辑模式体积上限拦截。\n", 10_500)
	srcPath := writeSampleBook(t, extDir, "巨章.txt", "第一章 巨章\n"+bigBody)

	mgr := NewManager(root)
	defaultRec := libricore.DefaultRecipe().Recognition
	state, err := mgr.ImportFile(t.Context(), srcPath, storage.BookMetadataPatch{}, "", defaultRec, nil)
	if err != nil {
		t.Fatalf("ImportFile: %v", err)
	}
	_, err = mgr.ReadChapterForEdit(state.Book.ID, state.Outline.Chapters[0].ID)
	if err == nil {
		t.Fatal("expected oversize chapter to be rejected for edit")
	}
	if code := apperr.CodeOf(err); code != apperr.CodeChapterTooLargeToEdit {
		t.Fatalf("expected %s, got %s (%v)", apperr.CodeChapterTooLargeToEdit, code, err)
	}
}

func TestImportPathsAndMerged(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	extDir := t.TempDir()
	subDir := filepath.Join(extDir, "nested")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatalf("mkdir nested: %v", err)
	}
	p1 := writeSampleBook(t, extDir, "第一册.txt", "第一章 开篇\n内容甲\n")
	_ = writeSampleBook(t, subDir, "第二册.md", "# 第二章 续篇\n内容乙\n")
	p3 := writeSampleBook(t, extDir, "第三册.txt", "第二章 续篇\n内容丙\n")

	mgr := NewManager(root)
	res, err := mgr.ImportPaths(t.Context(), []string{p1, subDir}, libricore.DefaultRecipe().Recognition, nil)
	if err != nil {
		t.Fatalf("ImportPaths: %v", err)
	}
	if len(res.Imported) != 2 || len(res.Failed) != 0 {
		t.Fatalf("expected 2 imported and 0 failed, got %+v", res)
	}

	merged, err := mgr.ImportMerged(
		t.Context(),
		"合集测试",
		[]merge.InputFile{{Path: p1, Title: "第一册"}, {Path: p3, Title: "第三册"}},
		merge.Options{Name: "合集测试", HeadingMode: merge.HeadingNone},
		libricore.DefaultRecipe().Recognition,
		nil,
	)
	if err != nil {
		t.Fatalf("ImportMerged: %v", err)
	}
	if !merged.Book.Source.IsMerged || merged.Book.Name != "合集测试" || len(merged.Outline.Chapters) < 2 {
		t.Fatalf("unexpected merged book: %+v chapters=%d", merged.Book, len(merged.Outline.Chapters))
	}
}

func TestSplitMergeAndAttachNoDataLoss(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	extDir := t.TempDir()
	srcPath := writeSampleBook(t, extDir, "结构测试.txt", "第一章 上半\n甲段\n乙段\n丙段\n丁段\n")

	mgr := NewManager(root)
	defaultRec := libricore.DefaultRecipe().Recognition
	state, err := mgr.ImportFile(t.Context(), srcPath, storage.BookMetadataPatch{}, "", defaultRec, nil)
	if err != nil {
		t.Fatalf("ImportFile: %v", err)
	}
	ch0 := state.Outline.Chapters[0]

	// 1) 自定义标题拆章：锚点行“丙段”必须完整保留在新章正文首行，不丢字。
	afterSplit, newID, err := mgr.SplitChapter(state.Book.ID, ch0.ID, 2, "第二章 自定义标题", libricore.LevelChapter)
	if err != nil {
		t.Fatalf("SplitChapter custom title: %v", err)
	}
	if len(afterSplit.Outline.Chapters) != 2 {
		t.Fatalf("expected 2 chapters after split, got %d", len(afterSplit.Outline.Chapters))
	}
	rightEdit, err := mgr.ReadChapterForEdit(state.Book.ID, newID)
	if err != nil {
		t.Fatalf("ReadChapterForEdit right: %v", err)
	}
	if !strings.HasPrefix(rightEdit.Text, "丙段\n丁段") {
		t.Fatalf("custom-title split must preserve anchor line, got %q", rightEdit.Text)
	}

	// 2) 空标题拆章：锚点行“丁段”直接成为新章标题，不再重复出现在正文首行。
	afterSplit2, newID2, err := mgr.SplitChapter(state.Book.ID, newID, 1, "", libricore.LevelChapter)
	if err != nil {
		t.Fatalf("SplitChapter anchor-as-title: %v", err)
	}
	if len(afterSplit2.Outline.Chapters) != 3 || afterSplit2.Outline.Chapters[2].Title != "丁段" {
		t.Fatalf("unexpected 3rd chapter title: %+v", afterSplit2.Outline.Chapters)
	}
	rightEdit2, err := mgr.ReadChapterForEdit(state.Book.ID, newID2)
	if err != nil {
		t.Fatalf("ReadChapterForEdit 3rd: %v", err)
	}
	if rightEdit2.Text != "" {
		t.Fatalf("expected empty body after stripping anchor line as title, got %q", rightEdit2.Text)
	}

	// 3) Attach previous：并入上一章时，被并入章的标题“丁段”必须回到宿主正文中，不丢字。
	afterAttach, hostID, err := mgr.AttachChapter(state.Book.ID, newID2, "previous")
	if err != nil {
		t.Fatalf("AttachChapter previous: %v", err)
	}
	if len(afterAttach.Outline.Chapters) != 2 || hostID != newID {
		t.Fatalf("unexpected state after attach: count=%d host=%s", len(afterAttach.Outline.Chapters), hostID)
	}
	hostContent, err := mgr.ReadChapterForEdit(state.Book.ID, hostID)
	if err != nil {
		t.Fatalf("ReadChapterForEdit host: %v", err)
	}
	if !strings.Contains(hostContent.Text, "丙段") || !strings.Contains(hostContent.Text, "丁段") {
		t.Fatalf("attach previous lost text: %q", hostContent.Text)
	}

	// 4) 首章不能并入上一章。
	if _, _, err := mgr.AttachChapter(state.Book.ID, ch0.ID, "previous"); apperr.CodeOf(err) != apperr.CodePlanDanglingAttach {
		t.Fatalf("expected dangling attach error, got %v", err)
	}

	// 5) MergeChapters 将全部两章合并为一章。
	afterMerge, mergedID, err := mgr.MergeChapters(state.Book.ID, []string{ch0.ID, hostID}, "合并总章")
	if err != nil {
		t.Fatalf("MergeChapters: %v", err)
	}
	if len(afterMerge.Outline.Chapters) != 1 || mergedID != ch0.ID || afterMerge.Outline.Chapters[0].Title != "合并总章" {
		t.Fatalf("unexpected merged state: %+v", afterMerge.Outline.Chapters)
	}
	mergedContent, err := mgr.ReadChapterForEdit(state.Book.ID, mergedID)
	if err != nil {
		t.Fatalf("ReadChapterForEdit merged: %v", err)
	}
	if !strings.Contains(mergedContent.Text, "第二章 自定义标题") || !strings.Contains(mergedContent.Text, "丙段") {
		t.Fatalf("merge must preserve non-host heading and body: %q", mergedContent.Text)
	}
}

func TestDeleteRestoreAndTrashLifecycle(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	extDir := t.TempDir()
	srcPath := writeSampleBook(t, extDir, "回收站测试.txt", sampleNovelText)

	mgr := NewManager(root)
	defaultRec := libricore.DefaultRecipe().Recognition
	state, err := mgr.ImportFile(t.Context(), srcPath, storage.BookMetadataPatch{}, "", defaultRec, nil)
	if err != nil {
		t.Fatalf("ImportFile: %v", err)
	}
	id0, id1, id2 := state.Outline.Chapters[0].ID, state.Outline.Chapters[1].ID, state.Outline.Chapters[2].ID

	// 不能一次性删光全部章节。
	if _, err := mgr.DeleteChapters(state.Book.ID, []string{id0, id1, id2}); apperr.CodeOf(err) != apperr.CodeLastChapterProtected {
		t.Fatalf("expected %s, got %v", apperr.CodeLastChapterProtected, err)
	}

	// 删除中间章节（index=1）。
	afterDel, err := mgr.DeleteChapters(state.Book.ID, []string{id1})
	if err != nil {
		t.Fatalf("DeleteChapters: %v", err)
	}
	if len(afterDel.Outline.Chapters) != 2 || len(afterDel.Outline.Trash) != 1 || afterDel.Outline.Trash[0].OriginalIndex != 1 {
		t.Fatalf("unexpected state after delete: chapters=%d trash=%+v", len(afterDel.Outline.Chapters), afterDel.Outline.Trash)
	}

	// 恢复中间章节，应回到原索引 1 且正文完好。
	afterRestore, err := mgr.RestoreChapters(state.Book.ID, []string{id1})
	if err != nil {
		t.Fatalf("RestoreChapters: %v", err)
	}
	if len(afterRestore.Outline.Chapters) != 3 || afterRestore.Outline.Chapters[1].ID != id1 || len(afterRestore.Outline.Trash) != 0 {
		t.Fatalf("restore did not place chapter back at original index: %+v", afterRestore.Outline)
	}
	restoredBody, err := mgr.ReadChapterForEdit(state.Book.ID, id1)
	if err != nil || !strings.Contains(restoredBody.Text, "远行第一段") {
		t.Fatalf("restored chapter body corrupted: text=%q err=%v", restoredBody.Text, err)
	}

	// 再次删除并清空回收站。
	if _, err := mgr.DeleteChapters(state.Book.ID, []string{id2}); err != nil {
		t.Fatalf("DeleteChapters id2: %v", err)
	}
	afterEmpty, err := mgr.EmptyTrash(state.Book.ID)
	if err != nil {
		t.Fatalf("EmptyTrash: %v", err)
	}
	if len(afterEmpty.Outline.Trash) != 0 || afterEmpty.Book.Stats.TrashedChapters != 0 {
		t.Fatalf("expected empty trash, got %+v", afterEmpty.Outline.Trash)
	}
}

func TestReRecognizeImpactAndCleanApply(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	extDir := t.TempDir()
	srcPath := writeSampleBook(t, extDir, "清洗与重识别.txt", sampleNovelText)

	mgr := NewManager(root)
	defaultRec := libricore.DefaultRecipe().Recognition
	state, err := mgr.ImportFile(t.Context(), srcPath, storage.BookMetadataPatch{}, "", defaultRec, nil)
	if err != nil {
		t.Fatalf("ImportFile: %v", err)
	}
	recipe := libricore.DefaultRecipe()
	if err := mgr.SaveBookRecipe(state.Book.ID, recipe); err != nil {
		t.Fatalf("SaveBookRecipe: %v", err)
	}

	// 1) 清洗预览与直接应用到受管书籍。
	cleanSpec := libricore.CleanSpec{
		Rules: []libricore.CleanRuleSpec{
			{
				ID:      "strip-ad",
				Kind:    "delete-line",
				Enabled: true,
				Pattern: "广告：.*",
				Regex:   true,
			},
		},
	}
	previewRep, err := mgr.PreviewClean(t.Context(), state.Book.ID, cleanSpec)
	if err != nil {
		t.Fatalf("PreviewClean: %v", err)
	}
	if !previewRep.Changed || previewRep.ChangedChapters != 1 || len(previewRep.Samples) != 1 {
		t.Fatalf("unexpected clean preview report: %+v", previewRep)
	}
	if previewRep.Samples[0].ChapterID != state.Outline.Chapters[1].ID {
		t.Fatalf("expected sample in chapter 2, got %+v", previewRep.Samples[0])
	}

	afterClean, applyRep, err := mgr.ApplyClean(t.Context(), state.Book.ID, cleanSpec)
	if err != nil {
		t.Fatalf("ApplyClean: %v", err)
	}
	if !applyRep.Changed || afterClean.Book.Stats.CleanAppliedCount != 1 || !afterClean.Outline.Chapters[1].Cleaned {
		t.Fatalf("unexpected apply clean result: stats=%+v ch1=%+v", afterClean.Book.Stats, afterClean.Outline.Chapters[1])
	}
	ch2After, err := mgr.ReadChapterForEdit(state.Book.ID, state.Outline.Chapters[1].ID)
	if err != nil || strings.Contains(ch2After.Text, "广告：") {
		t.Fatalf("cleaned chapter still contains ad: text=%q err=%v", ch2After.Text, err)
	}

	// 二次预览应无新增变更。
	previewAgain, err := mgr.PreviewClean(t.Context(), state.Book.ID, cleanSpec)
	if err != nil || previewAgain.Changed {
		t.Fatalf("expected idempotent clean preview, got changed=%v err=%v", previewAgain.Changed, err)
	}

	// 2) 全书重识别：因已应用过清洗，未确认时必须拦截。
	impact, err := mgr.InspectReRecognizeImpact(state.Book.ID, 0)
	if err != nil || !impact.RequiresConfirm() || impact.CleanAppliedCount != 1 {
		t.Fatalf("unexpected impact: %+v err=%v", impact, err)
	}
	if _, _, err := mgr.ReRecognize(t.Context(), state.Book.ID, "", libricore.DefaultRecipe().Recognition, nil, false); apperr.CodeOf(err) != apperr.CodeResetConfirmationRequired {
		t.Fatalf("expected %s, got %v", apperr.CodeResetConfirmationRequired, err)
	}

	// 确认后通过原子目录替换重切，原广告行恢复且 recipe.json 保留。
	reRecState, _, err := mgr.ReRecognize(t.Context(), state.Book.ID, "", libricore.DefaultRecipe().Recognition, nil, true)
	if err != nil {
		t.Fatalf("ReRecognize confirmed: %v", err)
	}
	if reRecState.Book.SourceRevision != 2 || reRecState.Book.Stats.CleanAppliedCount != 0 {
		t.Fatalf("unexpected re-recognized manifest: %+v", reRecState.Book)
	}
	if _, ok, err := mgr.LoadBookRecipe(state.Book.ID); err != nil || !ok {
		t.Fatalf("recipe.json must survive re-recognize: ok=%v err=%v", ok, err)
	}
}

func TestFreezeChaptersInputIsolationAndSafeOutputDir(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	mgr := NewManager(root)

	// 故意将源文件放在 booksDir 内测试安全输出目录过滤（绝不能回落到 booksDir 内部）。
	if err := os.MkdirAll(mgr.BooksDir(), 0o700); err != nil {
		t.Fatalf("mkdir booksDir: %v", err)
	}
	srcPath := writeSampleBook(t, mgr.BooksDir(), "internal.txt", sampleNovelText)
	fallbackDir := t.TempDir()

	defaultRec := libricore.DefaultRecipe().Recognition
	state, err := mgr.ImportFile(t.Context(), srcPath, storage.BookMetadataPatch{}, "", defaultRec, nil)
	if err != nil {
		t.Fatalf("ImportFile: %v", err)
	}

	snapDir := filepath.Join(t.TempDir(), "snap-1")
	input, _, err := mgr.FreezeChaptersInput(context.Background(), state.Book.ID, fallbackDir, snapDir)
	if err != nil {
		t.Fatalf("FreezeChaptersInput: %v", err)
	}
	if input.OutputBaseDir != fallbackDir {
		t.Fatalf("OutputBaseDir must skip booksDir and fall back to safe dir, got %q", input.OutputBaseDir)
	}

	// 冻结后立即修改甚至删掉某章，验证冻结快照依然完整可供 pipeline.InspectChapters 使用。
	if _, err := mgr.SaveChapterContent(state.Book.ID, state.Outline.Chapters[0].ID, nil, "被改写的新内容"); err != nil {
		t.Fatalf("SaveChapterContent: %v", err)
	}
	if _, err := mgr.DeleteChapters(state.Book.ID, []string{state.Outline.Chapters[2].ID}); err != nil {
		t.Fatalf("DeleteChapters: %v", err)
	}

	sess, err := pipeline.InspectChapters(t.Context(), input)
	if err != nil {
		t.Fatalf("pipeline.InspectChapters on frozen snapshot: %v", err)
	}
	defer func() { _ = sess.Close() }()
	if len(sess.Outline().Nodes) != 3 {
		t.Fatalf("frozen snapshot should still have 3 chapters, got %d", len(sess.Outline().Nodes))
	}
	preview, err := sess.PreviewOutput(t.Context(), libricore.DefaultRecipe(), nil, nil, 1, false, 1024)
	if err != nil {
		t.Fatalf("PreviewOutput: %v", err)
	}
	if !strings.Contains(preview.Text, "第一行正文") || strings.Contains(preview.Text, "被改写的新内容") {
		t.Fatalf("frozen snapshot leaked live mutation: %q", preview.Text)
	}
}

func TestContainsPathBoundaryAndConcurrentCleanRace(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	mgr := NewManager(root)
	if err := mgr.BootstrapRecover(t.Context()); err != nil {
		t.Fatalf("BootstrapRecover: %v", err)
	}

	// 验证 ContainsPath 正确识别自身、子目录、兄弟前缀与符号链接穿越。
	if !mgr.ContainsPath(mgr.BooksDir()) {
		t.Fatal("BooksDir itself must be contained")
	}
	if !mgr.ContainsPath(filepath.Join(mgr.BooksDir(), "nested", "exports")) {
		t.Fatal("nested child under BooksDir must be contained")
	}
	if mgr.ContainsPath(mgr.BooksDir() + "-outside") {
		t.Fatal("sibling prefix dir must not be contained")
	}
	linkPath := filepath.Join(t.TempDir(), "books-link")
	if err := os.Symlink(mgr.BooksDir(), linkPath); err == nil {
		if !mgr.ContainsPath(filepath.Join(linkPath, "out")) {
			t.Fatal("symlink targeting BooksDir must be contained")
		}
	}

	// 并发读写竞态测试：PreviewClean + ListBooks 与 SaveChapterContent / ApplyClean 并行运行。
	srcPath := writeSampleBook(t, t.TempDir(), "race.txt", sampleNovelText)
	state, err := mgr.ImportFile(t.Context(), srcPath, storage.BookMetadataPatch{}, "", libricore.DefaultRecipe().Recognition, nil)
	if err != nil {
		t.Fatalf("ImportFile: %v", err)
	}
	cleanSpec := libricore.CleanSpec{
		Rules: []libricore.CleanRuleSpec{
			{
				ID:      "strip-ad",
				Kind:    "delete-line",
				Enabled: true,
				Pattern: "广告：.*",
				Regex:   true,
			},
		},
	}
	errCh := make(chan error, 64)
	done := make(chan struct{})
	go func() {
		defer close(done)
		for range 8 {
			if _, err := mgr.ListBooks(); err != nil {
				errCh <- err
				return
			}
			if _, err := mgr.PreviewClean(t.Context(), state.Book.ID, cleanSpec); err != nil {
				errCh <- err
				return
			}
		}
	}()
	for i := range 6 {
		body := "并发编辑正文内容\n广告：测试行\n"
		if i%2 == 1 {
			body = "并发编辑正文内容\n无广告版本\n"
		}
		if _, err := mgr.SaveChapterContent(state.Book.ID, state.Outline.Chapters[0].ID, nil, body); err != nil {
			t.Fatalf("SaveChapterContent: %v", err)
		}
		if _, _, err := mgr.ApplyClean(t.Context(), state.Book.ID, cleanSpec); err != nil {
			t.Fatalf("ApplyClean: %v", err)
		}
	}
	<-done
	close(errCh)
	for err := range errCh {
		t.Fatalf("concurrent read failed: %v", err)
	}
}

func TestChapterBaselineDiffRevertAndAutoClearBlueDot(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	mgr := NewManager(root)
	srcPath := writeSampleBook(t, t.TempDir(), "baseline.txt", "第一章 初始标题\n第一段原稿\n第二段原稿\n第三段原稿\n第四段原稿\n第五段原稿\n第六段原稿\n第七段原稿\n第八段原稿\n第九段原稿\n第十段原稿\n")
	state, err := mgr.ImportFile(t.Context(), srcPath, storage.BookMetadataPatch{}, "", libricore.DefaultRecipe().Recognition, nil)
	if err != nil {
		t.Fatalf("ImportFile: %v", err)
	}
	ch := state.Outline.Chapters[0]
	if ch.OriginalSHA256 == "" || ch.OriginalSHA256 != ch.ContentSHA256 || ch.Edited {
		t.Fatalf("expected clean baseline after import: %+v", ch)
	}
	origEdit, err := mgr.ReadChapterForEdit(state.Book.ID, ch.ID)
	if err != nil {
		t.Fatalf("ReadChapterForEdit: %v", err)
	}

	// 1) 编辑正文后应创建 baselines/<id>.txt 且亮起 Edited 标记；改回原稿时自动熄灭蓝点并清理基线文件。
	modifiedBody := strings.Replace(origEdit.Text, "第一段原稿", "第一段修订", 1)
	afterEdit, err := mgr.SaveChapterContent(state.Book.ID, ch.ID, nil, modifiedBody)
	if err != nil || !afterEdit.Outline.Chapters[0].Edited {
		t.Fatalf("expected Edited=true after body edit, got state=%+v err=%v", afterEdit, err)
	}
	basePath := filepath.Join(mgr.BooksDir(), state.Book.ID, baselinesDirName, ch.ID+".txt")
	if _, statErr := os.Stat(basePath); statErr != nil {
		t.Fatalf("expected baseline file created on first edit: %v", statErr)
	}

	restoredByUser, err := mgr.SaveChapterContent(state.Book.ID, ch.ID, nil, origEdit.Text)
	if err != nil || restoredByUser.Outline.Chapters[0].Edited {
		t.Fatalf("expected Edited=false when user restores original body, got ch=%+v err=%v", restoredByUser.Outline.Chapters[0], err)
	}
	if _, statErr := os.Stat(basePath); !os.IsNotExist(statErr) {
		t.Fatalf("expected redundant baseline file cleaned up, stat err=%v", statErr)
	}

	// 2) 同时修改标题与多处正文 -> DiffChapter 返回标题差异与 2 个 Hunk -> 单块撤回与 Revision 乐观锁拦截 -> RevertChapter 全章还原。
	newTitle := "第一章 改后标题"
	twoHunksBody := strings.Replace(origEdit.Text, "第一段原稿", "第一段改写", 1)
	twoHunksBody = strings.Replace(twoHunksBody, "第十段原稿", "第十段改写", 1)
	editedState, err := mgr.SaveChapterContent(state.Book.ID, ch.ID, &newTitle, twoHunksBody)
	if err != nil || !editedState.Outline.Chapters[0].Edited {
		t.Fatalf("SaveChapterContent two hunks: %v", err)
	}

	chDiff, err := mgr.DiffChapter(state.Book.ID, ch.ID)
	if err != nil {
		t.Fatalf("DiffChapter: %v", err)
	}
	if !chDiff.CanRevert || !chDiff.TitleChanged || !chDiff.BodyChanged || len(chDiff.Hunks) != 2 {
		t.Fatalf("unexpected ChapterDiff: %+v", chDiff)
	}

	// 过期版本号必须被乐观锁拒绝。
	if _, _, err := mgr.RevertChapterHunk(state.Book.ID, ch.ID, 0, chDiff.BookRevision-1); apperr.CodeOf(err) != apperr.CodeBookRevisionConflict {
		t.Fatalf("expected %s, got %v", apperr.CodeBookRevisionConflict, err)
	}

	// 撤回第 2 块后应仅剩 1 块且仍保持 Edited=true。
	afterHunkState, afterHunkDiff, err := mgr.RevertChapterHunk(state.Book.ID, ch.ID, 1, chDiff.BookRevision)
	if err != nil {
		t.Fatalf("RevertChapterHunk(1): %v", err)
	}
	if !afterHunkState.Outline.Chapters[0].Edited || len(afterHunkDiff.Hunks) != 1 {
		t.Fatalf("expected 1 remaining hunk, got state=%+v diff=%+v", afterHunkState.Outline.Chapters[0], afterHunkDiff)
	}

	// 整章还原应同时恢复标题与正文、清除蓝点并清理基线文件。
	revertedState, err := mgr.RevertChapter(state.Book.ID, ch.ID)
	if err != nil {
		t.Fatalf("RevertChapter: %v", err)
	}
	revCh := revertedState.Outline.Chapters[0]
	if revCh.Edited || revCh.Title != "第一章 初始标题" || revCh.ContentSHA256 != revCh.OriginalSHA256 {
		t.Fatalf("unexpected reverted chapter: %+v", revCh)
	}
	if _, statErr := os.Stat(basePath); !os.IsNotExist(statErr) {
		t.Fatalf("expected baseline cleaned after RevertChapter, err=%v", statErr)
	}

	// 3) 仅修改标题时 RevertChapter 应不破坏正文且准确恢复标题与字数。
	onlyTitle := "第一章 仅标题修改"
	titledState, err := mgr.EditChapterMeta(state.Book.ID, ch.ID, &onlyTitle, nil)
	if err != nil || !titledState.Outline.Chapters[0].Edited {
		t.Fatalf("EditChapterMeta title-only: state=%+v err=%v", titledState.Outline.Chapters[0], err)
	}
	afterTitleRevert, err := mgr.RevertChapter(state.Book.ID, ch.ID)
	if err != nil {
		t.Fatalf("RevertChapter title-only: %v", err)
	}
	if afterTitleRevert.Outline.Chapters[0].Edited ||
		afterTitleRevert.Outline.Chapters[0].Title != ch.Title ||
		afterTitleRevert.Outline.Chapters[0].Runes != ch.Runes {
		t.Fatalf("unexpected title-only revert: got=%+v want title=%q runes=%d", afterTitleRevert.Outline.Chapters[0], ch.Title, ch.Runes)
	}

	// 4) 若历史章节缺失基线文件，DiffChapter 应平稳返回 CanRevert=false 与空 Hunks 而非报错。
	if _, err := mgr.SaveChapterContent(state.Book.ID, ch.ID, nil, modifiedBody); err != nil {
		t.Fatalf("SaveChapterContent for missing-baseline test: %v", err)
	}
	if err := os.Remove(basePath); err != nil {
		t.Fatalf("remove baseline file: %v", err)
	}
	missingDiff, err := mgr.DiffChapter(state.Book.ID, ch.ID)
	if err != nil {
		t.Fatalf("DiffChapter with missing baseline: %v", err)
	}
	if missingDiff.CanRevert || !missingDiff.BodyChanged || len(missingDiff.Hunks) != 0 {
		t.Fatalf("unexpected missing-baseline diff: %+v", missingDiff)
	}
}
