package diff_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"librikit/libricore/diff"
)

func TestCompareIdenticalAndLineEndingNormalization(t *testing.T) {
	res := diff.Compare("第一行\r\n第二行\r\n", "第一行\n第二行\n", diff.Options{})
	if res.Changed || len(res.Hunks) != 0 || res.AddedLines != 0 || res.DeletedLines != 0 {
		t.Fatalf("expected no diff after LF normalization, got %+v", res)
	}
}

func TestCompareChineseInlineSpansAndMultiHunkRevert(t *testing.T) {
	oldLines := []string{
		"第一段保持不变。",
		"第二段保持不变。",
		"清晨的薄雾还未散尽，远山映出一道淡青色的轮廓。",
		"第四段保持不变。",
		"第五段保持不变。",
		"第六段保持不变。",
		"第七段保持不变。",
		"第八段保持不变。",
		"第九段保持不变。",
		"第十段保持不变。",
		"原稿结尾在这里。",
	}
	newLines := []string{
		"第一段保持不变。",
		"第二段保持不变。",
		"清晨的薄雾已经散尽，远山映出一道淡青色的轮廓。",
		"第四段保持不变。",
		"第五段保持不变。",
		"第六段保持不变。",
		"第七段保持不变。",
		"第八段保持不变。",
		"第九段保持不变。",
		"第十段保持不变。",
		"原稿结尾在这里。",
		"新增的后记一行。",
	}
	oldText := strings.Join(oldLines, "\n")
	newText := strings.Join(newLines, "\n")

	res := diff.Compare(oldText, newText, diff.Options{})
	if !res.Changed || len(res.Hunks) != 2 {
		t.Fatalf("expected 2 hunks, got %+v", res)
	}
	if res.AddedLines != 2 || res.DeletedLines != 1 {
		t.Fatalf("unexpected counts: added=%d deleted=%d", res.AddedLines, res.DeletedLines)
	}

	// 验证第一块中的中文行内字符高亮精确标出修改文字。
	var delLine, insLine *diff.Line
	for i := range res.Hunks[0].Lines {
		ln := &res.Hunks[0].Lines[i]
		if ln.Op == diff.OpDelete {
			delLine = ln
		} else if ln.Op == diff.OpInsert {
			insLine = ln
		}
	}
	if delLine == nil || insLine == nil || len(delLine.Spans) == 0 || len(insLine.Spans) == 0 {
		t.Fatalf("expected inline spans on paired Chinese edit, got del=%+v ins=%+v", delLine, insLine)
	}
	if !containsSpan(delLine.Spans, diff.OpDelete, "还未") || !containsSpan(insLine.Spans, diff.OpInsert, "已经") {
		t.Fatalf("unexpected Chinese inline spans: del=%+v ins=%+v", delLine.Spans, insLine.Spans)
	}

	// 先撤回第 2 块（后记），再撤回剩余第 1 块，最终应与原稿逐字节一致。
	afterSecond, err := diff.RevertHunk(oldText, newText, 1, diff.Options{})
	if err != nil {
		t.Fatalf("RevertHunk(1): %v", err)
	}
	mid := diff.Compare(oldText, afterSecond, diff.Options{})
	if !mid.Changed || len(mid.Hunks) != 1 {
		t.Fatalf("expected 1 hunk remaining, got %+v", mid)
	}

	afterAll, err := diff.RevertHunk(oldText, afterSecond, 0, diff.Options{})
	if err != nil {
		t.Fatalf("RevertHunk(0): %v", err)
	}
	if afterAll != oldText {
		t.Fatalf("reverted text mismatch:\ngot:  %q\nwant: %q", afterAll, oldText)
	}
}

func TestRevertHunkBoundaryCases(t *testing.T) {
	// 空原稿 -> 非空新稿，撤回后回到空字符串。
	got, err := diff.RevertHunk("", "新增一行\n新增二行", 0, diff.Options{})
	if err != nil || got != "" {
		t.Fatalf("pure insert revert = (%q, %v), want empty", got, err)
	}

	// 非空原稿 -> 空新稿，撤回后回到原稿。
	got, err = diff.RevertHunk("原稿一行\n原稿二行", "", 0, diff.Options{})
	if err != nil || got != "原稿一行\n原稿二行" {
		t.Fatalf("pure delete revert = (%q, %v)", got, err)
	}

	// 末尾空行差异精确往返。
	got, err = diff.RevertHunk("正文\n", "正文", 0, diff.Options{})
	if err != nil || got != "正文\n" {
		t.Fatalf("trailing LF revert = (%q, %v)", got, err)
	}

	// 越界索引返回 ErrInvalidHunkIndex。
	if _, err := diff.RevertHunk("a", "b", 2, diff.Options{}); !errors.Is(err, diff.ErrInvalidHunkIndex) {
		t.Fatalf("expected ErrInvalidHunkIndex, got %v", err)
	}
}

func TestCompareTruncatesSafelyPastMaxEditDistance(t *testing.T) {
	oldLines := make([]string, 80)
	newLines := make([]string, 80)
	for i := range 80 {
		oldLines[i] = fmt.Sprintf("old-%d", i)
		newLines[i] = fmt.Sprintf("new-%d", i)
	}
	oldText := strings.Join(oldLines, "\n")
	newText := strings.Join(newLines, "\n")

	res := diff.Compare(oldText, newText, diff.Options{ContextLines: 2, MaxEditDistance: 20})
	if !res.Changed || !res.Truncated || len(res.Hunks) != 1 {
		t.Fatalf("expected truncated single replacement hunk, got %+v", res)
	}
	reverted, err := diff.RevertHunk(oldText, newText, 0, diff.Options{ContextLines: 2, MaxEditDistance: 20})
	if err != nil || reverted != oldText {
		t.Fatalf("truncated revert failed: err=%v equal=%v", err, reverted == oldText)
	}
}

func containsSpan(spans []diff.InlineSpan, op diff.Op, sub string) bool {
	for _, s := range spans {
		if s.Op == op && strings.Contains(s.Text, sub) {
			return true
		}
	}
	return false
}
