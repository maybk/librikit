package library_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"librikit/internal/library"
	"librikit/internal/storage"
	"librikit/libricore"
	"librikit/libricore/clean"
)

func buildSyntheticNovelFile(tb testing.TB, dir string, chapters int, adEvery int) string {
	tb.Helper()
	var sb strings.Builder
	sb.Grow(chapters * 2200)
	para := strings.Repeat("山河远阔，长夜未央，星辰大海，归帆渐近，清风拂过万里山峦。", 10)
	for i := 1; i <= chapters; i++ {
		fmt.Fprintf(&sb, "第%d章 星海征程%d\n", i, i)
		for p := range 3 {
			fmt.Fprintf(&sb, "    %s（第%d段）\n", para, p+1)
		}
		if adEvery > 0 && i%adEvery == 0 {
			sb.WriteString("兄弟们求月票求订阅！\n")
		}
		sb.WriteString("\n")
	}
	src := filepath.Join(dir, fmt.Sprintf("novel_%d.txt", chapters))
	if err := os.WriteFile(src, []byte(sb.String()), 0o600); err != nil {
		tb.Fatal(err)
	}
	return src
}

func TestLargeBookImportCleanAndFrozenSnapshotIsolation(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	extDir := t.TempDir()
	mgr := library.NewManager(root, "")

	src := buildSyntheticNovelFile(t, extDir, 600, 120)
	state, err := mgr.ImportFile(ctx, src, storage.BookMetadataPatch{}, "", libricore.DefaultRecipe().Recognition, nil)
	if err != nil {
		t.Fatalf("ImportFile: %v", err)
	}
	if len(state.Outline.Chapters) != 600 {
		t.Fatalf("imported chapters = %d, want 600", len(state.Outline.Chapters))
	}

	// 空清洗规则应立即零扫描返回。
	emptyRep, err := mgr.PreviewClean(ctx, state.Book.ID, libricore.CleanSpec{})
	if err != nil || emptyRep.Changed || emptyRep.ChangedChapters != 0 {
		t.Fatalf("empty PreviewClean = (%+v, %v)", emptyRep, err)
	}

	// 仅 5 章命中广告清洗规则：验证惰性暂存 + 未变更章硬链接 + 变更章流式落盘的正确性。
	adSpec := libricore.CleanSpec{
		Rules: []libricore.CleanRuleSpec{
			{Ref: clean.RuleAdLines, Enabled: true, Params: map[string]any{"keywords": []string{"求月票"}}},
		},
	}
	afterClean, cleanRep, err := mgr.ApplyClean(ctx, state.Book.ID, adSpec)
	if err != nil {
		t.Fatalf("ApplyClean: %v", err)
	}
	if !cleanRep.Changed || cleanRep.ChangedChapters != 5 {
		t.Fatalf("ApplyClean report = %+v, want changedChapters=5", cleanRep)
	}
	if afterClean.Book.Stats.CleanAppliedCount != 1 {
		t.Fatalf("CleanAppliedCount = %d, want 1", afterClean.Book.Stats.CleanAppliedCount)
	}

	// 验证未变更章与变更章均可正确读取且变更章已移除广告行。
	ch1Win, err := mgr.ReadChapterWindow(state.Book.ID, afterClean.Outline.Chapters[0].ID, 0, 20, 64*1024)
	if err != nil || len(ch1Win.Lines) == 0 {
		t.Fatalf("read unchanged chapter 1: %+v err=%v", ch1Win, err)
	}
	ch120Win, err := mgr.ReadChapterWindow(state.Book.ID, afterClean.Outline.Chapters[119].ID, 0, 20, 64*1024)
	if err != nil {
		t.Fatalf("read cleaned chapter 120: %v", err)
	}
	if strings.Contains(strings.Join(ch120Win.Lines, "\n"), "求月票") {
		t.Fatalf("cleaned chapter 120 still contains ad line: %v", ch120Win.Lines)
	}

	// 冻结导出快照（同卷硬链接）后并发修改正文并删书，快照文件必须依然完整保留编辑前内容。
	snapDir := filepath.Join(storage.SnapshotsDir(root), "snap-test")
	frozen, _, err := mgr.FreezeChaptersInput(ctx, state.Book.ID, extDir, snapDir)
	if err != nil {
		t.Fatalf("FreezeChaptersInput: %v", err)
	}
	defer func() { _ = os.RemoveAll(snapDir) }()

	beforeSnap, err := os.ReadFile(frozen.Chapters[0].BodyPath)
	if err != nil {
		t.Fatalf("read frozen chapter before mutation: %v", err)
	}
	if _, err := mgr.SaveChapterContent(state.Book.ID, afterClean.Outline.Chapters[0].ID, nil, "快照之后的全新编辑内容"); err != nil {
		t.Fatalf("SaveChapterContent after freeze: %v", err)
	}
	if err := mgr.DeleteBook(state.Book.ID); err != nil {
		t.Fatalf("DeleteBook after freeze: %v", err)
	}
	afterSnap, err := os.ReadFile(frozen.Chapters[0].BodyPath)
	if err != nil {
		t.Fatalf("read frozen chapter after delete: %v", err)
	}
	if string(afterSnap) != string(beforeSnap) {
		t.Fatalf("frozen snapshot mutated: got %q, want %q", string(afterSnap), string(beforeSnap))
	}
}

func TestDeleteBookRefCountedLockNoRace(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	extDir := t.TempDir()
	mgr := library.NewManager(root, "")

	src := buildSyntheticNovelFile(t, extDir, 10, 0)
	state, err := mgr.ImportFile(ctx, src, storage.BookMetadataPatch{}, "", libricore.DefaultRecipe().Recognition, nil)
	if err != nil {
		t.Fatalf("ImportFile: %v", err)
	}

	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 20 {
				_, _ = mgr.GetBookState(state.Book.ID)
			}
		})
	}
	wg.Go(func() {
		_ = mgr.DeleteBook(state.Book.ID)
	})
	wg.Wait()

	if _, err := mgr.GetBookState(state.Book.ID); err == nil {
		t.Fatal("expected deleted book to be missing")
	}
}

func BenchmarkLargeBookImportAndClean(b *testing.B) {
	ctx := context.Background()
	srcDir := b.TempDir()
	src := buildSyntheticNovelFile(b, srcDir, 2000, 100)
	adSpec := libricore.CleanSpec{
		Rules: []libricore.CleanRuleSpec{
			{Ref: clean.RuleAdLines, Enabled: true, Params: map[string]any{"keywords": []string{"求月票"}}},
		},
	}

	b.Run("Import2000Chapters", func(b *testing.B) {
		for range b.N {
			mgr := library.NewManager(b.TempDir(), "")
			state, err := mgr.ImportFile(ctx, src, storage.BookMetadataPatch{}, "", libricore.DefaultRecipe().Recognition, nil)
			if err != nil || len(state.Outline.Chapters) != 2000 {
				b.Fatalf("ImportFile: chapters=%d err=%v", len(state.Outline.Chapters), err)
			}
		}
	})

	b.Run("ApplyClean20ChangedOf2000", func(b *testing.B) {
		for range b.N {
			b.StopTimer()
			mgr := library.NewManager(b.TempDir(), "")
			state, err := mgr.ImportFile(ctx, src, storage.BookMetadataPatch{}, "", libricore.DefaultRecipe().Recognition, nil)
			if err != nil {
				b.Fatal(err)
			}
			b.StartTimer()

			_, rep, err := mgr.ApplyClean(ctx, state.Book.ID, adSpec)
			if err != nil || rep.ChangedChapters != 20 {
				b.Fatalf("ApplyClean: rep=%+v err=%v", rep, err)
			}
		}
	})
}
