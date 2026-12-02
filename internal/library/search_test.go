package library_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"librikit/internal/apperr"
	"librikit/internal/library"
	"librikit/internal/storage"
	"librikit/libricore"
)

func importSearchFixture(t *testing.T, body string) (*library.Manager, library.BookState) {
	t.Helper()
	root := t.TempDir()
	extDir := t.TempDir()
	src := filepath.Join(extDir, "search_sample.txt")
	if err := os.WriteFile(src, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	mgr := library.NewManager(root, "search-test")
	state, err := mgr.ImportFile(
		context.Background(),
		src,
		storage.BookMetadataPatch{Name: "搜索测试书"},
		"UTF-8",
		libricore.DefaultRecipe().Recognition,
		nil,
	)
	if err != nil {
		t.Fatalf("ImportFile: %v", err)
	}
	return mgr, state
}

func TestSearchBookLiteralsTitlesCaseAndMultipleMatches(t *testing.T) {
	raw := strings.Join([]string{
		"第一章 星辰大海",
		"    星辰照耀着星辰古道，Hero 与 hero 同行。",
		"    普通段落无命中。",
		"第二章 归途",
		"    远处可见星辰微光，İSTANBUL 与 istanbul 并立，Café 与 café 相遇，𠀀星辰𠀀。",
		"第三章 废稿",
		"    这里也有星辰但即将移入回收站。",
	}, "\n") + "\n"

	mgr, state := importSearchFixture(t, raw)
	if len(state.Outline.Chapters) != 3 {
		t.Fatalf("chapters = %d, want 3", len(state.Outline.Chapters))
	}

	// 将第三章移入回收站，验证搜索结果自动排除回收站章节。
	afterDel, err := mgr.DeleteChapters(state.Book.ID, []string{state.Outline.Chapters[2].ID})
	if err != nil {
		t.Fatalf("DeleteChapters: %v", err)
	}

	// 1. 中文关键字：命中标题 + 同行多次命中 + 扩展区生僻汉字周边不乱码。
	res, err := mgr.SearchBook(context.Background(), state.Book.ID, library.BookSearchRequest{
		Query: "星辰",
	})
	if err != nil {
		t.Fatalf("SearchBook(星辰): %v", err)
	}
	if res.BookRevision != afterDel.Book.Revision {
		t.Fatalf("BookRevision = %d, want %d", res.BookRevision, afterDel.Book.Revision)
	}
	if res.MatchedChapters != 2 || res.TotalMatches != 5 || res.ReturnedMatches != 5 || res.Truncated {
		t.Fatalf("unexpected search summary: %+v", res)
	}
	g0 := res.Groups[0]
	if len(g0.Matches) != 3 || !g0.Matches[0].InTitle || g0.Matches[0].Line != -1 {
		t.Fatalf("expected title hit first in ch0: %+v", g0.Matches)
	}
	if g0.Matches[1].Line != 0 || g0.Matches[1].MatchCol != 0 || g0.Matches[2].Line != 0 || g0.Matches[2].MatchCol != 1 {
		t.Fatalf("expected two hits on line 0 with MatchCol 0,1: %+v", g0.Matches[1:])
	}
	g1 := res.Groups[1]
	if len(g1.Matches) != 2 || g1.Matches[1].Match != "星辰" || !strings.Contains(g1.Matches[1].Before, "𠀀") || !strings.Contains(g1.Matches[1].After, "𠀀") {
		t.Fatalf("expected surrogate-pair CJK surrounding text intact: %+v", g1.Matches)
	}
	// 验证增补平面字符（UTF-16 代理对占 2 码元）之后的 Start/End 精确对应前端 string.slice 偏移。
	line1 := "    远处可见星辰微光，İSTANBUL 与 istanbul 并立，Café 与 café 相遇，𠀀星辰𠀀。"
	wantUTF16Start := 0
	for _, r := range line1[:strings.LastIndex(line1, "星辰")] {
		if r > 0xffff {
			wantUTF16Start += 2
		} else {
			wantUTF16Start++
		}
	}
	if g1.Matches[1].Start != wantUTF16Start || g1.Matches[1].End != wantUTF16Start+2 {
		t.Fatalf("UTF-16 span = [%d,%d), want [%d,%d)", g1.Matches[1].Start, g1.Matches[1].End, wantUTF16Start, wantUTF16Start+2)
	}

	// 2. ASCII 区分与忽略大小写。
	ciRes, err := mgr.SearchBook(context.Background(), state.Book.ID, library.BookSearchRequest{
		Query:     "hero",
		MatchCase: false,
	})
	if err != nil || ciRes.TotalMatches != 2 {
		t.Fatalf("case-insensitive hero = (%+v, %v), want 2", ciRes, err)
	}
	if ciRes.Groups[0].Matches[0].Match != "Hero" || ciRes.Groups[0].Matches[1].Match != "hero" {
		t.Fatalf("expected original casing preserved: %+v", ciRes.Groups[0].Matches)
	}

	csRes, err := mgr.SearchBook(context.Background(), state.Book.ID, library.BookSearchRequest{
		Query:     "hero",
		MatchCase: true,
	})
	if err != nil || csRes.TotalMatches != 1 {
		t.Fatalf("case-sensitive hero = (%+v, %v), want 1", csRes, err)
	}

	// 3. 非 ASCII 忽略大小写（含字节长度变化字符 İ 与重音字符 é），不得漏匹配或越界。
	uniRes, err := mgr.SearchBook(context.Background(), state.Book.ID, library.BookSearchRequest{
		Query:     "İSTANBUL",
		MatchCase: false,
	})
	if err != nil || uniRes.TotalMatches < 1 {
		t.Fatalf("unicode fold search = (%+v, %v)", uniRes, err)
	}
	accentRes, err := mgr.SearchBook(context.Background(), state.Book.ID, library.BookSearchRequest{
		Query:     "café",
		MatchCase: false,
	})
	if err != nil || accentRes.TotalMatches != 2 {
		t.Fatalf("accent fold search = (%+v, %v), want 2", accentRes, err)
	}
}

func TestSearchBookRegexValidationZeroWidthAndErrors(t *testing.T) {
	raw := "第一章 启程\n    foo123 与 BAR456 同在。\n"
	mgr, state := importSearchFixture(t, raw)

	// 多分支正则忽略大小写。
	res, err := mgr.SearchBook(context.Background(), state.Book.ID, library.BookSearchRequest{
		Query:     `foo\d+|bar\d+`,
		Regex:     true,
		MatchCase: false,
	})
	if err != nil || res.TotalMatches != 2 {
		t.Fatalf("regex alternation = (%+v, %v), want 2", res, err)
	}

	// 零宽正则（如 ^ 或 a*）必须正常返回且不死循环。
	zeroRes, err := mgr.SearchBook(context.Background(), state.Book.ID, library.BookSearchRequest{
		Query: "^",
		Regex: true,
	})
	if err != nil || zeroRes.TotalMatches != 0 {
		t.Fatalf("zero-width regex = (%+v, %v), want 0 matches", zeroRes, err)
	}

	// 非法正则（含括号逃逸注入）返回 CodeRuleInvalidRegex。
	for _, bad := range []string{"[unclosed", "a)(b"} {
		_, err = mgr.SearchBook(context.Background(), state.Book.ID, library.BookSearchRequest{
			Query:     bad,
			Regex:     true,
			MatchCase: false,
		})
		if apperr.CodeOf(err) != apperr.CodeRuleInvalidRegex {
			t.Fatalf("invalid regex %q code = %q, want %q (err=%v)", bad, apperr.CodeOf(err), apperr.CodeRuleInvalidRegex, err)
		}
	}

	// 超长查询拦截。
	_, err = mgr.SearchBook(context.Background(), state.Book.ID, library.BookSearchRequest{
		Query: strings.Repeat("a", library.MaxSearchQueryBytes+1),
	})
	if apperr.CodeOf(err) != apperr.CodeRuleTooLong {
		t.Fatalf("too long query code = %q, want %q", apperr.CodeOf(err), apperr.CodeRuleTooLong)
	}

	// 空查询不报错且返回空分组。
	emptyRes, err := mgr.SearchBook(context.Background(), state.Book.ID, library.BookSearchRequest{Query: ""})
	if err != nil || len(emptyRes.Groups) != 0 || emptyRes.TotalMatches != 0 {
		t.Fatalf("empty query = (%+v, %v)", emptyRes, err)
	}
}

func TestSearchBookQuotaPerChapterSingleChapterAndLongLine(t *testing.T) {
	var sb strings.Builder
	sb.WriteString("第一章 高频章\n")
	for i := range 80 {
		fmt.Fprintf(&sb, "第%d行 命中锚点\n", i+1)
	}
	sb.WriteString("第二章 后续章\n")
	// 构造超过 64 KiB 的超长无换行行，验证不会触发 bufio.Scanner 限制。
	sb.WriteString(strings.Repeat("甲", 25_000))
	sb.WriteString("命中锚点")
	sb.WriteString(strings.Repeat("乙", 25_000))
	sb.WriteString("\n")

	mgr, state := importSearchFixture(t, sb.String())
	if len(state.Outline.Chapters) != 2 {
		t.Fatalf("chapters = %d, want 2", len(state.Outline.Chapters))
	}

	// 全书模式：第一章上限 50 条，但不得饿死第二章，且 Truncated=true。
	fullRes, err := mgr.SearchBook(context.Background(), state.Book.ID, library.BookSearchRequest{
		Query:      "命中锚点",
		MaxMatches: 100,
	})
	if err != nil {
		t.Fatalf("full search: %v", err)
	}
	if fullRes.MatchedChapters != 2 || len(fullRes.Groups) != 2 {
		t.Fatalf("expected both chapters matched, got %+v", fullRes)
	}
	if len(fullRes.Groups[0].Matches) != library.DefaultSearchMaxPerChapter || fullRes.Groups[0].TotalInBook != 80 {
		t.Fatalf("ch0 quota mismatch: returned=%d total=%d", len(fullRes.Groups[0].Matches), fullRes.Groups[0].TotalInBook)
	}
	if len(fullRes.Groups[1].Matches) != 1 || !fullRes.Truncated {
		t.Fatalf("expected ch1 match and truncated=true: %+v", fullRes)
	}
	// 验证超长行裁剪片段带有省略号且长度有界。
	longHit := fullRes.Groups[1].Matches[0]
	if !strings.HasPrefix(longHit.Before, "…") || !strings.HasSuffix(longHit.After, "…") {
		t.Fatalf("expected clipped snippet with ellipsis: %+v", longHit)
	}

	// 单章模式（供超大单章 Mod+F 兜底）：解除单章 50 条配额限制，拿到全部 80 条。
	ch0Res, err := mgr.SearchBook(context.Background(), state.Book.ID, library.BookSearchRequest{
		Query:      "命中锚点",
		ChapterID:  state.Outline.Chapters[0].ID,
		MaxMatches: 200,
	})
	if err != nil {
		t.Fatalf("single chapter search: %v", err)
	}
	if ch0Res.ReturnedMatches != 80 || ch0Res.TotalMatches != 80 || ch0Res.Truncated {
		t.Fatalf("single chapter search = %+v, want 80 untrucated", ch0Res)
	}

	// 已取消 context 立即返回 CodeCanceled。
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = mgr.SearchBook(canceledCtx, state.Book.ID, library.BookSearchRequest{Query: "命中锚点"})
	if apperr.CodeOf(err) != apperr.CodeCanceled {
		t.Fatalf("canceled code = %q, want %q", apperr.CodeOf(err), apperr.CodeCanceled)
	}
}

func TestReadChapterWindowLargeAndExactLineCountBoundaries(t *testing.T) {
	// 构造 1200 行无尾换行与有尾换行测试，校验零分配跳过与截断后精确 TotalLines。
	var lines []string
	lines = append(lines, "第一章 长章边界测试")
	for i := range 1200 {
		lines = append(lines, fmt.Sprintf("正文第 %04d 行内容", i+1))
	}
	raw := strings.Join(lines, "\n") // 无尾换行

	mgr, state := importSearchFixture(t, raw)
	chID := state.Outline.Chapters[0].ID

	// 1. 默认大窗口一次完整读出 1200 行（不再在 400/500 行截断）。
	fullWin, err := mgr.ReadChapterWindow(state.Book.ID, chID, 0, library.MaxReadWindowLines, library.MaxReadWindowBytes)
	if err != nil {
		t.Fatalf("ReadChapterWindow full: %v", err)
	}
	if fullWin.Truncated || fullWin.HasPrev || len(fullWin.Lines) != 1200 || fullWin.TotalLines != 1200 {
		t.Fatalf("fullWin = len:%d total:%d trunc:%v hasPrev:%v", len(fullWin.Lines), fullWin.TotalLines, fullWin.Truncated, fullWin.HasPrev)
	}

	// 2. 从中间偏移读局部窗口并截断，验证跳过前序行与快速计数 TotalLines 一致。
	midWin, err := mgr.ReadChapterWindow(state.Book.ID, chID, 500, 100, library.MaxReadWindowBytes)
	if err != nil {
		t.Fatalf("ReadChapterWindow mid: %v", err)
	}
	if !midWin.HasPrev || !midWin.Truncated || midWin.StartLine != 500 || midWin.EndLine != 599 || midWin.NextLine != 600 || midWin.TotalLines != 1200 {
		t.Fatalf("midWin unexpected: start=%d end=%d next=%d total=%d hasPrev=%v trunc=%v",
			midWin.StartLine, midWin.EndLine, midWin.NextLine, midWin.TotalLines, midWin.HasPrev, midWin.Truncated)
	}
	if midWin.Lines[0] != "正文第 0501 行内容" || midWin.Lines[99] != "正文第 0600 行内容" {
		t.Fatalf("midWin boundary lines mismatch: first=%q last=%q", midWin.Lines[0], midWin.Lines[99])
	}

	// 3. 保存带显式尾换行内容，验证截断计数不会多算幽灵空行。
	withTrailingLF := "第一行\n第二行\n第三行\n"
	if _, err := mgr.SaveChapterContent(state.Book.ID, chID, nil, withTrailingLF); err != nil {
		t.Fatalf("SaveChapterContent: %v", err)
	}
	lfWin, err := mgr.ReadChapterWindow(state.Book.ID, chID, 0, 1, 4096)
	if err != nil {
		t.Fatalf("ReadChapterWindow trailing LF: %v", err)
	}
	if lfWin.TotalLines != 3 || !lfWin.Truncated || lfWin.NextLine != 1 {
		t.Fatalf("trailing LF win = %+v, want total=3 truncated=true", lfWin)
	}
}
