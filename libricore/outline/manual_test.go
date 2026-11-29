package outline_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"librikit/libricore"
	"librikit/libricore/outline"
	"librikit/libricore/textio"
)

func openTestDoc(t *testing.T, body string) *textio.Document {
	t.Helper()
	p := filepath.Join(t.TempDir(), "sample.txt")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	doc, err := textio.Open(context.Background(), p, textio.OpenOptions{})
	if err != nil {
		t.Fatalf("textio.Open: %v", err)
	}
	t.Cleanup(func() { _ = doc.Close() })
	return doc
}

func TestApplyManualSplitsOnRecognizedChapters(t *testing.T) {
	body := "第一章 桃园结义\n第一段正文内容。\n隐藏分界：次日议事\n第二段正文内容。\n第二章 讨伐黄巾\n第三段正文内容。\n"
	doc := openTestDoc(t, body)

	base, err := outline.Recognize(context.Background(), doc, libricore.RecognitionSpec{Mode: libricore.RecognitionModeAuto}, outline.RecognizeOptions{})
	if err != nil {
		t.Fatalf("Recognize: %v", err)
	}
	if len(base.Nodes) != 2 {
		t.Fatalf("expected 2 auto chapters, got %d", len(base.Nodes))
	}

	// 行首不可重复拆分。
	if _, err := outline.ValidateManualSplitLine(base, 0); err == nil {
		t.Fatal("expected start line of existing chapter rejected")
	}
	hostID, err := outline.ValidateManualSplitLine(base, 2)
	if err != nil || hostID != base.Nodes[0].ID {
		t.Fatalf("ValidateManualSplitLine(2) = (%q, %v), want %q", hostID, err, base.Nodes[0].ID)
	}

	out, err := outline.ApplyManualSplits(doc, base, []libricore.ManualSplit{
		{Line: 2, Title: "第2节 次日议事", Level: libricore.LevelChapter},
	})
	if err != nil {
		t.Fatalf("ApplyManualSplits: %v", err)
	}
	if err := out.Validate(); err != nil {
		t.Fatalf("Outline.Validate failed: %v", err)
	}
	if len(out.Nodes) != 3 {
		t.Fatalf("expected 3 nodes after manual split, got %d", len(out.Nodes))
	}
	if out.Nodes[0].Range.EndLine != 1 || out.Nodes[1].Range.StartLine != 2 || out.Nodes[1].Range.EndLine != 3 {
		t.Fatalf("unexpected split ranges: n0=%+v n1=%+v", out.Nodes[0].Range, out.Nodes[1].Range)
	}
	if out.Nodes[1].ID != outline.ManualSplitNodeID(2) || out.Nodes[1].RuleID != outline.RuleIDManualSplit {
		t.Fatalf("unexpected manual node metadata: %+v", out.Nodes[1])
	}
	if out.Nodes[0].Runes+out.Nodes[1].Runes != base.Nodes[0].Runes {
		t.Fatalf("rune sum mismatch: %d + %d != %d", out.Nodes[0].Runes, out.Nodes[1].Runes, base.Nodes[0].Runes)
	}
}

func TestApplyManualSplitsConvertsFullTextToFrontMatterAndHeadings(t *testing.T) {
	body := "引言部分文字。\n未标注的首段故事。\n真正的第二段标题\n第二段正文内容。\n"
	doc := openTestDoc(t, body)

	base, err := outline.Recognize(context.Background(), doc, libricore.RecognitionSpec{Mode: libricore.RecognitionModeAuto}, outline.RecognizeOptions{})
	if err != nil {
		t.Fatalf("Recognize: %v", err)
	}
	if len(base.Nodes) != 1 || base.Nodes[0].Kind != libricore.NodeFullText {
		t.Fatalf("expected single full_text node, got %+v", base.Nodes)
	}

	out, err := outline.ApplyManualSplits(doc, base, []libricore.ManualSplit{
		{Line: 2, Level: libricore.LevelChapter},
	})
	if err != nil {
		t.Fatalf("ApplyManualSplits: %v", err)
	}
	if len(out.Nodes) != 2 {
		t.Fatalf("expected 2 nodes, got %d", len(out.Nodes))
	}
	if out.Nodes[0].Kind != libricore.NodeFrontMatter || out.Nodes[1].Kind != libricore.NodeHeading {
		t.Fatalf("unexpected kinds after splitting full_text: %q, %q", out.Nodes[0].Kind, out.Nodes[1].Kind)
	}
	if out.Nodes[1].Title.Display != "真正的第二段标题" {
		t.Fatalf("expected auto-extracted title from line 2, got %q", out.Nodes[1].Title.Display)
	}
	for _, d := range out.Diagnostics {
		if d.Code == libricore.DiagOutlineNoHeading {
			t.Fatal("expected outline.no_heading diagnostic cleared after splitting full_text")
		}
	}
}
