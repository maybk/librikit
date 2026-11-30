package session_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"librikit/internal/library"
	"librikit/internal/session"
	"librikit/internal/storage"
	"librikit/libricore"
)

func importSampleBook(t *testing.T, lib *library.Manager, dir, name string) library.BookState {
	t.Helper()
	p := filepath.Join(dir, name)
	body := "第一章 启程\n山河远阔，长夜未央。\n\n第二章 归途\n星辰大海，归帆渐近。\n"
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	state, err := lib.ImportFile(context.Background(), p, storage.BookMetadataPatch{}, "", libricore.DefaultRecipe().Recognition, nil)
	if err != nil {
		t.Fatalf("ImportFile %s: %v", name, err)
	}
	return state
}

func TestSessionPreviewPlanOutputAndRevisionInvalidation(t *testing.T) {
	root := t.TempDir()
	extDir := t.TempDir()
	outDir := filepath.Join(t.TempDir(), "exports")
	lib := library.NewManager(root)
	mgr := session.NewManager(lib, storage.CacheDir(root))
	defer mgr.CloseAll()

	state := importSampleBook(t, lib, extDir, "a.txt")
	recipe := libricore.DefaultRecipe()
	recipe.Split = libricore.SplitSpec{Mode: libricore.SplitModePerChapter, Level: libricore.LevelChapter}
	recipe.Output.Location = libricore.OutputLocation{Mode: libricore.OutputLocationCustom, Path: outDir}

	planRes, err := mgr.PreviewPlan(context.Background(), state.Book.ID, recipe, nil, outDir)
	if err != nil || planRes.Plan == nil || len(planRes.Plan.Files) != 2 {
		t.Fatalf("PreviewPlan failed: res=%+v err=%v", planRes, err)
	}
	if planRes.BookRevision != state.Book.Revision {
		t.Fatalf("BookRevision = %d, want %d", planRes.BookRevision, state.Book.Revision)
	}

	outPrev, err := mgr.PreviewOutput(context.Background(), state.Book.ID, recipe, nil, outDir, 1, false, 64*1024)
	if err != nil || !strings.Contains(outPrev.Text, "山河远阔") {
		t.Fatalf("PreviewOutput failed: %+v err=%v", outPrev, err)
	}

	// 编辑第一章正文后，revision 推进，下一次预览必须自动重装并反映最新正文。
	updated, err := lib.SaveChapterContent(state.Book.ID, state.Outline.Chapters[0].ID, nil, "全新的星海序章正文")
	if err != nil {
		t.Fatalf("SaveChapterContent: %v", err)
	}
	outAfterEdit, err := mgr.PreviewOutput(context.Background(), state.Book.ID, recipe, nil, outDir, 1, false, 64*1024)
	if err != nil || !strings.Contains(outAfterEdit.Text, "全新的星海序章正文") {
		t.Fatalf("PreviewOutput after edit did not refresh: %+v err=%v", outAfterEdit, err)
	}
	planAfterEdit, err := mgr.PreviewPlan(context.Background(), state.Book.ID, recipe, nil, outDir)
	if err != nil || planAfterEdit.BookRevision != updated.Book.Revision {
		t.Fatalf("PreviewPlan after edit revision mismatch: got=%d want=%d err=%v", planAfterEdit.BookRevision, updated.Book.Revision, err)
	}

	// 预检正常放行；空过滤阻断必须拒绝。
	if err := mgr.PreflightExport(context.Background(), state.Book.ID, recipe, nil, outDir); err != nil {
		t.Fatalf("PreflightExport expected nil, got %v", err)
	}
	blockedRecipe := recipe
	blockedRecipe.Filter = &libricore.FilterSpec{
		Operator: libricore.FilterOperatorAND,
		Conditions: []libricore.FilterCondition{
			{Match: libricore.FilterMatchContains, Scope: libricore.FilterScopeAll, Keyword: "绝不存在的词"},
		},
	}
	if err := mgr.PreflightExport(context.Background(), state.Book.ID, blockedRecipe, nil, outDir); err == nil {
		t.Fatal("PreflightExport must reject empty filter")
	}
}
