package library

import (
	"context"
	"errors"
	"strings"
	"testing"

	"librikit/internal/apperr"
	"librikit/internal/storage"
	"librikit/libricore"
)

func TestReplaceBookAllTitlesAndBodyPreservesBaselinesAndReverts(t *testing.T) {
	mgr := NewManager(t.TempDir(), "")
	raw := strings.Join([]string{
		"第一章 林凡初遇（精校）",
		"夜色里，林凡推开木门。",
		"林凡回头望向清溪山。",
		"第二章 风起云涌（精校）",
		"另一段正文没有主角名字。",
		"第三章 林凡破境",
		"林凡握紧长剑，身旁是林凡的旧友。",
	}, "\n") + "\n"
	src := writeTempBook(t, "replace_all.txt", raw)

	imported, err := mgr.ImportFile(context.Background(), src, storage.BookMetadataPatch{}, "UTF-8", libricore.DefaultRecipe().Recognition, nil)
	if err != nil {
		t.Fatalf("ImportFile: %v", err)
	}
	if len(imported.Outline.Chapters) != 3 {
		t.Fatalf("expected 3 chapters, got %d: %+v", len(imported.Outline.Chapters), imported.Outline.Chapters)
	}

	// 1. 全书字面量替换：标题 + 正文一并替换，并保留 $1 字面量不被误解析。
	res, err := mgr.ReplaceBook(context.Background(), imported.Book.ID, BookReplaceRequest{
		Scope:       ReplaceScopeAll,
		Query:       "林凡",
		Replacement: "林帆$1",
	})
	if err != nil {
		t.Fatalf("ReplaceBook(all): %v", err)
	}
	if res.ReplacedMatches != 6 || res.ReplacedChapters != 2 || res.ReplacedTitles != 2 {
		t.Fatalf("unexpected replace stats: %+v", res)
	}
	if len(res.ChangedChapterIDs) != 2 {
		t.Fatalf("expected 2 changed chapter IDs, got %+v", res.ChangedChapterIDs)
	}
	if !res.State.Outline.Chapters[0].Edited || res.State.Outline.Chapters[1].Edited || !res.State.Outline.Chapters[2].Edited {
		t.Fatalf("expected only ch1 and ch3 marked edited: %+v", res.State.Outline.Chapters)
	}
	if res.State.Outline.Chapters[0].Title != "第一章 林帆$1初遇（精校）" {
		t.Fatalf("unexpected replaced title: %q", res.State.Outline.Chapters[0].Title)
	}

	// 验证写时复制基线保留：DiffChapter 可查差异，RevertChapter 可完全还原标题与正文。
	diffRes, err := mgr.DiffChapter(imported.Book.ID, res.State.Outline.Chapters[0].ID)
	if err != nil {
		t.Fatalf("DiffChapter: %v", err)
	}
	if !diffRes.TitleChanged || !diffRes.BodyChanged || len(diffRes.Hunks) == 0 {
		t.Fatalf("expected both title and body diff after ReplaceBook, got %+v", diffRes)
	}

	// 2. 再次全书替换清除标题中的「（精校）」，同时保留 ch1 已有的旧基线不被覆盖。
	res2, err := mgr.ReplaceBook(context.Background(), imported.Book.ID, BookReplaceRequest{
		Scope:       ReplaceScopeAll,
		Query:       "（精校）",
		Replacement: "",
	})
	if err != nil {
		t.Fatalf("ReplaceBook clear tag: %v", err)
	}
	if res2.ReplacedTitles != 2 || res2.State.Outline.Chapters[0].Title != "第一章 林帆$1初遇" || res2.State.Outline.Chapters[1].Title != "第二章 风起云涌" {
		t.Fatalf("unexpected titles after tag strip: %+v", res2)
	}

	reverted, err := mgr.RevertChapter(imported.Book.ID, res2.State.Outline.Chapters[0].ID)
	if err != nil {
		t.Fatalf("RevertChapter: %v", err)
	}
	if reverted.Chapter.Title != "第一章 林凡初遇（精校）" || reverted.Chapter.Edited {
		t.Fatalf("expected ch1 title and edited flag fully reverted, got %+v", reverted.Chapter)
	}
	win, err := mgr.ReadChapterWindow(imported.Book.ID, reverted.Chapter.ID, 0, 10, 4096)
	if err != nil {
		t.Fatalf("ReadChapterWindow: %v", err)
	}
	if len(win.Lines) < 2 || !strings.Contains(win.Lines[0], "林凡推开木门") {
		t.Fatalf("expected ch1 body reverted to original baseline, got %+v", win.Lines)
	}
}

func TestReplaceBookChapterAndMatchScopeRegexAndGuards(t *testing.T) {
	mgr := NewManager(t.TempDir(), "")
	raw := strings.Join([]string{
		"第一章",
		"清溪宗的弟子在清溪宗山下聚集，价格 100。",
		"第二章 宗门",
		"清溪宗与清溪宗的约定。",
	}, "\n")
	src := writeTempBook(t, "replace_scoped.txt", raw)
	imported, err := mgr.ImportFile(context.Background(), src, storage.BookMetadataPatch{}, "UTF-8", libricore.RecognitionSpec{Mode: libricore.RecognitionModeAuto}, nil)
	if err != nil {
		t.Fatalf("ImportFile: %v", err)
	}
	ch0 := imported.Outline.Chapters[0].ID
	ch1 := imported.Outline.Chapters[1].ID

	// 1. 单条替换：仅替换第 0 章第 0 行第 1 个（matchCol=1）匹配，第 0 个保留不动。
	singleRes, err := mgr.ReplaceBook(context.Background(), imported.Book.ID, BookReplaceRequest{
		Scope:            ReplaceScopeMatch,
		Query:            "清溪宗",
		Replacement:      "清溪门",
		ChapterID:        ch0,
		Line:             0,
		InTitle:          false,
		MatchCol:         1,
		ExpectedRevision: imported.Book.Revision,
	})
	if err != nil {
		t.Fatalf("ReplaceBook(match): %v", err)
	}
	if singleRes.ReplacedMatches != 1 || singleRes.ReplacedChapters != 1 {
		t.Fatalf("unexpected single match replace result: %+v", singleRes)
	}
	win0, err := mgr.ReadChapterWindow(imported.Book.ID, ch0, 0, 5, 4096)
	if err != nil {
		t.Fatalf("ReadChapterWindow ch0: %v", err)
	}
	if want := "清溪宗的弟子在清溪门山下聚集，价格 100。"; win0.Lines[0] != want {
		t.Fatalf("ch0 line 0 = %q, want %q", win0.Lines[0], want)
	}

	// 2. 过期修订号单条替换必须返回 CodeConflict。
	_, err = mgr.ReplaceBook(context.Background(), imported.Book.ID, BookReplaceRequest{
		Scope:            ReplaceScopeMatch,
		Query:            "清溪宗",
		Replacement:      "清溪门",
		ChapterID:        ch0,
		Line:             0,
		MatchCol:         0,
		ExpectedRevision: imported.Book.Revision, // stale!
	})
	if !errors.Is(err, &apperr.Error{Code: apperr.CodeBookRevisionConflict}) {
		t.Fatalf("expected CodeBookRevisionConflict on stale revision, got %v", err)
	}

	// 3. 单章正则捕获组替换（仅影响 ch1，不动 ch0）。
	chRes, err := mgr.ReplaceBook(context.Background(), imported.Book.ID, BookReplaceRequest{
		Scope:       ReplaceScopeChapter,
		Query:       `(清溪)(宗)`,
		Replacement: "$1门",
		Regex:       true,
		ChapterID:   ch1,
	})
	if err != nil {
		t.Fatalf("ReplaceBook(chapter regex): %v", err)
	}
	if chRes.ReplacedMatches != 2 {
		t.Fatalf("expected 2 regex replacements in ch1, got %+v", chRes)
	}
	win1, err := mgr.ReadChapterWindow(imported.Book.ID, ch1, 0, 5, 4096)
	if err != nil {
		t.Fatalf("ReadChapterWindow ch1: %v", err)
	}
	if want := "清溪门与清溪门的约定。"; win1.Lines[0] != want {
		t.Fatalf("ch1 line 0 = %q, want %q", win1.Lines[0], want)
	}

	// 4. 空标题防误删护栏：把裸标题「第一章」替换为空字符串时自动跳过并计数。
	emptyTitleRes, err := mgr.ReplaceBook(context.Background(), imported.Book.ID, BookReplaceRequest{
		Scope:       ReplaceScopeAll,
		Query:       "第一章",
		Replacement: "",
	})
	if err != nil {
		t.Fatalf("ReplaceBook(empty title guard): %v", err)
	}
	if emptyTitleRes.SkippedEmptyTitles != 1 || emptyTitleRes.State.Outline.Chapters[0].Title != "第一章" {
		t.Fatalf("expected bare title preserved and skippedEmptyTitles=1, got %+v", emptyTitleRes)
	}
}

func TestReplaceBookAllWithTrashedBaselineRevertToOriginalAndCanceled(t *testing.T) {
	mgr := NewManager(t.TempDir(), "")
	raw := strings.Join([]string{
		"第一章 初雪",
		"风雪漫天，故人未归。",
		"第二章 晴昼",
		"风雪已停，故人重逢。",
	}, "\n") + "\n"
	src := writeTempBook(t, "replace_edge.txt", raw)
	imported, err := mgr.ImportFile(context.Background(), src, storage.BookMetadataPatch{}, "UTF-8", libricore.DefaultRecipe().Recognition, nil)
	if err != nil {
		t.Fatalf("ImportFile: %v", err)
	}
	ch0 := imported.Outline.Chapters[0].ID

	// 1. 先编辑第一章生成基线，再将其移入回收站（测试回收站基线已硬链接时全书替换不会触发 EEXIST）。
	if _, err := mgr.SaveChapterContent(imported.Book.ID, ch0, nil, "风雪漫天，故人已归。"); err != nil {
		t.Fatalf("SaveChapterContent: %v", err)
	}
	if _, err := mgr.DeleteChapters(imported.Book.ID, []string{ch0}); err != nil {
		t.Fatalf("DeleteChapters: %v", err)
	}

	// 2. 全书替换仅作用于活跃章节，同时保留回收站章节及其基线不报错。
	allRes, err := mgr.ReplaceBook(context.Background(), imported.Book.ID, BookReplaceRequest{
		Scope:       ReplaceScopeAll,
		Query:       "故人",
		Replacement: "旧友",
	})
	if err != nil {
		t.Fatalf("ReplaceBook(all with trashed baseline): %v", err)
	}
	if allRes.ReplacedChapters != 1 || allRes.ReplacedMatches != 1 {
		t.Fatalf("unexpected active replace counts: %+v", allRes)
	}

	// 3. 再次反向替换回原文：活跃章自动清除 Edited 标记与冗余基线。
	backRes, err := mgr.ReplaceBook(context.Background(), imported.Book.ID, BookReplaceRequest{
		Scope:       ReplaceScopeAll,
		Query:       "旧友",
		Replacement: "故人",
	})
	if err != nil {
		t.Fatalf("ReplaceBook(revert to original): %v", err)
	}
	if backRes.State.Outline.Chapters[0].Edited {
		t.Fatalf("expected active chapter edited=false after replacing back to original")
	}

	// 4. 恢复回收站第一章后，其历史改动基线依然完好可对比。
	if _, err := mgr.RestoreChapters(imported.Book.ID, []string{ch0}); err != nil {
		t.Fatalf("RestoreChapters: %v", err)
	}
	diffRes, err := mgr.DiffChapter(imported.Book.ID, ch0)
	if err != nil {
		t.Fatalf("DiffChapter restored trashed chapter: %v", err)
	}
	if !diffRes.BodyChanged || !diffRes.CanRevert {
		t.Fatalf("expected trashed chapter baseline preserved, got %+v", diffRes)
	}

	// 5. 已取消上下文立刻返回 CodeCanceled 且不修改书库。
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = mgr.ReplaceBook(canceledCtx, imported.Book.ID, BookReplaceRequest{
		Scope:       ReplaceScopeAll,
		Query:       "故人",
		Replacement: "新朋",
	})
	if !errors.Is(err, &apperr.Error{Code: apperr.CodeCanceled}) {
		t.Fatalf("expected CodeCanceled, got %v", err)
	}
}

func TestReplaceBookOversizeChapterBaselineDiffAndRevert(t *testing.T) {
	mgr := NewManager(t.TempDir(), "")

	// 构造超过 MaxSaveChapterBytes（4 MiB）但在 maxCleanChapterSize（16 MiB）内的超大单章（如未分章整本）。
	filler := strings.Repeat("云海翻涌松涛阵阵。\n", 180_000) // ~4.8 MiB UTF-8
	raw := "第一章 巨卷\n起笔故人归。\n" + filler + "终章故人散。\n"
	srcPath := writeTempBook(t, "oversize.txt", raw)

	imported, err := mgr.ImportFile(context.Background(), srcPath, storage.BookMetadataPatch{}, "UTF-8", libricore.RecognitionSpec{Mode: "auto"}, nil)
	if err != nil {
		t.Fatalf("ImportFile: %v", err)
	}
	ch := imported.Outline.Chapters[0]
	if ch.Bytes <= MaxSaveChapterBytes {
		t.Fatalf("expected fixture chapter > %d bytes, got %d", MaxSaveChapterBytes, ch.Bytes)
	}

	// 1. 单条与单章替换在 >4 MiB 章节上均能原子创建流式基线，不因 MaxSaveChapterBytes 报 internal。
	matchRes, err := mgr.ReplaceBook(context.Background(), imported.Book.ID, BookReplaceRequest{
		Scope:            ReplaceScopeMatch,
		Query:            "故人",
		Replacement:      "旧友",
		ChapterID:        ch.ID,
		Line:             0,
		MatchCol:         0,
		ExpectedRevision: imported.Book.Revision,
	})
	if err != nil {
		t.Fatalf("ReplaceBook(match on oversize): %v", err)
	}
	if matchRes.ReplacedMatches != 1 || !matchRes.State.Outline.Chapters[0].Edited {
		t.Fatalf("unexpected match replace result: %+v", matchRes)
	}

	chRes, err := mgr.ReplaceBook(context.Background(), imported.Book.ID, BookReplaceRequest{
		Scope:       ReplaceScopeChapter,
		Query:       "故人",
		Replacement: "新朋",
		ChapterID:   ch.ID,
	})
	if err != nil {
		t.Fatalf("ReplaceBook(chapter on oversize): %v", err)
	}
	if chRes.ReplacedMatches != 1 {
		t.Fatalf("expected 1 remaining match replaced, got %+v", chRes)
	}

	// 2. DiffChapter 对超 4 MiB 章节平滑降级：Truncated=true、CanRevert=true、空 Hunks（不抛 internal）。
	diffRes, err := mgr.DiffChapter(imported.Book.ID, ch.ID)
	if err != nil {
		t.Fatalf("DiffChapter(oversize): %v", err)
	}
	if !diffRes.BodyChanged || !diffRes.Truncated || !diffRes.CanRevert || len(diffRes.Hunks) != 0 {
		t.Fatalf("expected graceful oversize diff fallback, got %+v", diffRes)
	}

	// 3. 按块撤回在超 4 MiB 章节上返回结构化超限码而非 internal。
	if _, _, err := mgr.RevertChapterHunk(imported.Book.ID, ch.ID, 0, diffRes.BookRevision); apperr.CodeOf(err) != apperr.CodeChapterTooLargeToEdit {
		t.Fatalf("expected CodeChapterTooLargeToEdit on oversize hunk revert, got %v", err)
	}

	// 4. 整章还原支持完整恢复超 4 MiB 基线并清除 Edited 标记与基线文件。
	reverted, err := mgr.RevertChapter(imported.Book.ID, ch.ID)
	if err != nil {
		t.Fatalf("RevertChapter(oversize): %v", err)
	}
	if reverted.Chapter.Edited || reverted.Chapter.ContentSHA256 != ch.ContentSHA256 {
		t.Fatalf("expected oversize chapter fully restored, got %+v", reverted.Chapter)
	}
	win, err := mgr.ReadChapterWindow(imported.Book.ID, ch.ID, 0, 2, 1024)
	if err != nil {
		t.Fatalf("ReadChapterWindow: %v", err)
	}
	if len(win.Lines) == 0 || win.Lines[0] != "起笔故人归。" {
		t.Fatalf("expected original first line restored, got %v", win.Lines)
	}
}
