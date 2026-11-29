package session_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"librikit/internal/session"
	"librikit/libricore"
)

func writeBookFile(t *testing.T, dir, name string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	body := "第一章 启程\n　　山河远阔，长夜未央。\n\n第二章 归途\n　　星辰大海，归帆渐近。\n"
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestSessionLRUEvictionRevisionAndEditPreservation(t *testing.T) {
	dir := t.TempDir()
	mgr := session.NewManager(filepath.Join(dir, "cache"))
	defer mgr.CloseAll()

	spec := libricore.RecognitionSpec{Mode: libricore.RecognitionModeAuto}
	s1, err := mgr.Open(context.Background(), writeBookFile(t, dir, "a.txt"), "", spec, nil)
	if err != nil || s1.Revision != 1 {
		t.Fatalf("open s1 failed: rev=%d err=%v", s1.Revision, err)
	}

	// 设置节点处置和标题改写，并验证修订号单调递增。
	excl := libricore.DispositionExclude
	s1b, err := mgr.SetDispositions(s1.ID, map[string]libricore.Disposition{s1.Outline.Nodes[1].ID: excl})
	if err != nil || s1b.Revision != 2 {
		t.Fatalf("SetDispositions failed: rev=%d err=%v", s1b.Revision, err)
	}
	customTitle := "第二章 新标题"
	s1c, err := mgr.EditNode(s1.ID, s1.Outline.Nodes[1].ID, &customTitle, nil)
	if err != nil || s1c.Revision != 3 {
		t.Fatalf("EditNode failed: rev=%d err=%v", s1c.Revision, err)
	}

	// 重新识别后，按标题行号自动保留用户编辑。
	s1d, err := mgr.Recognize(context.Background(), s1.ID, spec, nil)
	if err != nil || s1d.Revision != 4 || s1d.DroppedEdits != 0 {
		t.Fatalf("Recognize failed: rev=%d dropped=%d err=%v", s1d.Revision, s1d.DroppedEdits, err)
	}
	if ed := s1d.Edits[s1d.Outline.Nodes[1].ID]; ed.TitleOverride == nil || *ed.TitleOverride != customTitle {
		t.Fatalf("expected title override preserved across Recognize, got %+v", ed)
	}

	// 继续打开 3 个新会话触发 LRU=3 淘汰最旧的 s1。
	for _, fn := range []string{"b.txt", "c.txt", "d.txt"} {
		if _, err := mgr.Open(context.Background(), writeBookFile(t, dir, fn), "", spec, nil); err != nil {
			t.Fatal(err)
		}
	}
	if _, _, err := mgr.ReadRange(s1.ID, s1.Outline.Content, 1024); err == nil {
		t.Fatal("expected oldest session s1 to be evicted by LRU capacity=3")
	}
}

func TestSessionManualSplitWindowAndOutputPreview(t *testing.T) {
	dir := t.TempDir()
	mgr := session.NewManager(filepath.Join(dir, "cache"))
	defer mgr.CloseAll()

	p := filepath.Join(dir, "manual.txt")
	body := "第一章 启程\n第一行正文。\n手工拆点 新篇章\n第二行正文。\n第二章 归途\n第三行正文。\n"
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}

	spec := libricore.RecognitionSpec{Mode: libricore.RecognitionModeAuto}
	snap, err := mgr.Open(context.Background(), p, "", spec, nil)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if len(snap.Outline.Nodes) != 2 {
		t.Fatalf("expected 2 initial chapters, got %d", len(snap.Outline.Nodes))
	}

	// ReadWindow 按行分页读取正常。
	win, err := mgr.ReadWindow(snap.ID, snap.Outline.Nodes[0].Range, snap.Outline.Nodes[0].Range.StartLine, 2, 4096)
	if err != nil || !win.Truncated || win.NextLine != 2 {
		t.Fatalf("unexpected ReadWindow result: %+v err=%v", win, err)
	}

	// AddManualSplit 新增一章并随 ExecutePayload 透传。
	afterAdd, err := mgr.AddManualSplit(snap.ID, 2, "新篇章", libricore.LevelChapter)
	if err != nil || len(afterAdd.Outline.Nodes) != 3 || len(afterAdd.ManualSplits) != 1 {
		t.Fatalf("AddManualSplit failed: nodes=%d splits=%d err=%v", len(afterAdd.Outline.Nodes), len(afterAdd.ManualSplits), err)
	}

	recipe := libricore.DefaultRecipe()
	recipe.Split = libricore.SplitSpec{Mode: libricore.SplitModePerChapter, Level: libricore.LevelChapter}
	recipe.Output.Location = libricore.OutputLocation{Mode: libricore.OutputLocationCustom, Path: filepath.Join(dir, "out")}

	payload, err := mgr.BuildExecutePayload(snap.ID, recipe)
	if err != nil || len(payload.ManualSplits) != 1 || payload.ManualSplits[0].Line != 2 {
		t.Fatalf("expected ExecutePayload to include manual split, got %+v err=%v", payload.ManualSplits, err)
	}

	outPrev, err := mgr.PreviewOutput(context.Background(), snap.ID, recipe, nil, 2, false, 64*1024)
	if err != nil || outPrev.FirstTitle != "新篇章" {
		t.Fatalf("PreviewOutput failed: %+v err=%v", outPrev, err)
	}

	// RemoveManualSplit 撤销后恢复为 2 章。
	afterRemove, err := mgr.RemoveManualSplit(snap.ID, 2)
	if err != nil || len(afterRemove.Outline.Nodes) != 2 || len(afterRemove.ManualSplits) != 0 {
		t.Fatalf("RemoveManualSplit failed: nodes=%d splits=%d err=%v", len(afterRemove.Outline.Nodes), len(afterRemove.ManualSplits), err)
	}
}
