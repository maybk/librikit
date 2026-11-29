package textio_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"librikit/libricore"
	"librikit/libricore/textio"
)

func TestDocumentReadWindowPaginationAndAlignment(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "long.txt")

	var sb strings.Builder
	for i := range 25 {
		fmt.Fprintf(&sb, "第%02d行 内容片段 ABCDEFGHIJ\n", i+1)
	}
	if err := os.WriteFile(path, []byte(sb.String()), 0o600); err != nil {
		t.Fatal(err)
	}

	doc, err := textio.Open(context.Background(), path, textio.OpenOptions{})
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = doc.Close() }()

	rng := doc.ContentRange()

	// 按行数分页续读，验证每页整行对齐、无缝衔接与 HasPrev/Truncated/NextLine 语义。
	w1, err := doc.ReadWindow(rng, rng.StartLine, 10, textio.MaxWindowBytes)
	if err != nil {
		t.Fatalf("ReadWindow page 1: %v", err)
	}
	if w1.StartLine != 0 || w1.EndLine != 9 || w1.TotalLines != 25 || w1.HasPrev || !w1.Truncated || w1.NextLine != 10 {
		t.Fatalf("unexpected page 1 metadata: %+v", w1)
	}
	if got := strings.Split(w1.Text, "\n"); len(got) != 10 || !strings.HasPrefix(got[0], "第01行") || !strings.HasPrefix(got[9], "第10行") {
		t.Fatalf("unexpected page 1 lines: len=%d first=%q last=%q", len(got), got[0], got[len(got)-1])
	}

	w2, err := doc.ReadWindow(rng, w1.NextLine, 10, textio.MaxWindowBytes)
	if err != nil {
		t.Fatalf("ReadWindow page 2: %v", err)
	}
	if w2.StartLine != 10 || w2.EndLine != 19 || !w2.HasPrev || !w2.Truncated || w2.NextLine != 20 {
		t.Fatalf("unexpected page 2 metadata: %+v", w2)
	}

	w3, err := doc.ReadWindow(rng, w2.NextLine, 10, textio.MaxWindowBytes)
	if err != nil {
		t.Fatalf("ReadWindow page 3: %v", err)
	}
	if w3.StartLine != 20 || w3.EndLine != 24 || !w3.HasPrev || w3.Truncated || w3.NextLine != -1 {
		t.Fatalf("unexpected page 3 metadata: %+v", w3)
	}
	if got := strings.Split(w3.Text, "\n"); len(got) != 5 || !strings.HasPrefix(got[4], "第25行") {
		t.Fatalf("unexpected page 3 lines: %v", got)
	}

	// 按字节上限截断时必须在整行边界截断（不拦腰截断半行）。
	smallByteWin, err := doc.ReadWindow(rng, 0, 100, 80)
	if err != nil {
		t.Fatalf("ReadWindow byte-limited: %v", err)
	}
	if !smallByteWin.Truncated || smallByteWin.NextLine != smallByteWin.EndLine+1 {
		t.Fatalf("expected clean line-aligned byte truncation, got %+v", smallByteWin)
	}
	for ln := range strings.SplitSeq(smallByteWin.Text, "\n") {
		if !strings.HasSuffix(ln, "ABCDEFGHIJ") {
			t.Fatalf("expected full unbroken line on byte truncation, got %q", ln)
		}
	}

	// 空区间安全返回空窗口。
	emptyWin, err := doc.ReadWindow(libricore.Range{}, 0, 10, 1024)
	if err != nil || emptyWin.NextLine != -1 || emptyWin.Text != "" {
		t.Fatalf("unexpected empty range window: %+v err=%v", emptyWin, err)
	}
}

func TestPreviewHeadUTF8GB18030AndLargeTruncated(t *testing.T) {
	dir := t.TempDir()

	// 1. 小型 UTF-8 文件精确统计行数并无截断。
	utf8Path := filepath.Join(dir, "small.txt")
	if err := os.WriteFile(utf8Path, []byte("第一行\r\n第二行\r\n第三行\r\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	res, err := textio.PreviewHead(context.Background(), utf8Path, "", 80, 16*1024)
	if err != nil {
		t.Fatalf("PreviewHead UTF-8: %v", err)
	}
	if res.TotalLines != 3 || res.Truncated || res.Encoding.Charset != textio.CharsetUTF8 || res.Text != "第一行\n第二行\n第三行" {
		t.Fatalf("unexpected UTF-8 PreviewHead: %+v", res)
	}

	// 2. GB18030 文件自动识别并解码，手动强制 UTF-8 应返回解码错误。
	enc, _, err := textio.DecoderFor(textio.CharsetGB18030)
	if err != nil {
		t.Fatalf("DecoderFor GB18030: %v", err)
	}
	gbBytes, err := enc.NewEncoder().Bytes([]byte("第一章 桃园结义\n正文内容。\n"))
	if err != nil {
		t.Fatalf("encode GB18030: %v", err)
	}
	gbPath := filepath.Join(dir, "gb.txt")
	if err := os.WriteFile(gbPath, gbBytes, 0o600); err != nil {
		t.Fatal(err)
	}
	gbPrev, err := textio.PreviewHead(context.Background(), gbPath, "", 80, 16*1024)
	if err != nil {
		t.Fatalf("PreviewHead GB18030: %v", err)
	}
	if gbPrev.Encoding.Charset != textio.CharsetGB18030 || !strings.Contains(gbPrev.Text, "桃园结义") {
		t.Fatalf("unexpected GB18030 PreviewHead: %+v", gbPrev)
	}
	if _, err := textio.PreviewHead(context.Background(), gbPath, textio.CharsetUTF8, 80, 16*1024); err == nil {
		t.Fatal("expected UTF-8 manual override on GB18030 file to fail")
	}

	// 3. 大于单次采样预算（> 64 KB）的文件只读前段且不产生临时文件。
	largePath := filepath.Join(dir, "large.txt")
	var big strings.Builder
	for i := range 2500 {
		fmt.Fprintf(&big, "第%04d行 足够长的文本内容用于触发前段采样边界测试。\n", i+1)
	}
	if err := os.WriteFile(largePath, []byte(big.String()), 0o600); err != nil {
		t.Fatal(err)
	}
	largePrev, err := textio.PreviewHead(context.Background(), largePath, "", 20, 4096)
	if err != nil {
		t.Fatalf("PreviewHead large: %v", err)
	}
	if !largePrev.Truncated || largePrev.TotalLines != 0 || len(strings.Split(largePrev.Text, "\n")) != 20 {
		t.Fatalf("unexpected large PreviewHead: total=%d truncated=%v lines=%d",
			largePrev.TotalLines, largePrev.Truncated, len(strings.Split(largePrev.Text, "\n")))
	}
}
