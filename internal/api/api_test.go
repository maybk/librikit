package api

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"librikit/internal/library"
	"librikit/internal/service"
	"librikit/internal/settings"
	"librikit/internal/storage"
	"librikit/internal/update"
	"librikit/libricore"
	"librikit/libricore/merge"
)

func TestSettingsSystemAndUpdateAPI(t *testing.T) {
	root := t.TempDir()
	svc := service.New(root, "0.1.0", settings.NewStore(root))

	var notified settings.Settings
	settingsAPI := NewSettingsAPI(svc, func(next settings.Settings) {
		notified = next
	})
	initial, err := settingsAPI.Get()
	if err != nil {
		t.Fatalf("Get: %v", err)
	}
	if initial != settings.Default() {
		t.Fatalf("unexpected defaults: %#v", initial)
	}

	lang := settings.LanguageEnUS
	updated, err := settingsAPI.Update(settings.Patch{Language: &lang})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if updated.Language != settings.LanguageEnUS || notified.Language != settings.LanguageEnUS || updated.Revision != 1 {
		t.Fatalf("expected callback with updated language and revision, got %#v / %#v", updated, notified)
	}

	var openedURL string
	openURL := func(raw string) error {
		openedURL = raw
		return nil
	}
	sysAPI := NewSystemAPI(svc, SystemHandlers{
		OpenURL:       openURL,
		PickFiles:     func() ([]string, error) { return []string{"/tmp/book.txt"}, nil },
		PickDirectory: func() (string, error) { return "/tmp/out", nil },
	})
	if info := sysAPI.GetAppInfo(); info.Version != "0.1.0" || info.DataDir != root {
		t.Fatalf("unexpected AppInfo: %#v", info)
	}
	if err := sysAPI.OpenRepository(); err != nil || openedURL != "https://github.com/maybk/librikit" {
		t.Fatalf("OpenRepository = (%v, %q)", err, openedURL)
	}
	files, err := sysAPI.PickFiles()
	if err != nil || len(files) != 1 || files[0] != "/tmp/book.txt" {
		t.Fatalf("PickFiles = (%v, %v)", files, err)
	}
	dir, err := sysAPI.PickDirectory()
	if err != nil || dir != "/tmp/out" {
		t.Fatalf("PickDirectory = (%q, %v)", dir, err)
	}

	openedWindow := false
	updateAPI := NewUpdateAPI(update.NewChecker("0.1.0"), svc, func() {
		openedWindow = true
	}, openURL)
	if state := updateAPI.State(); state.Phase != update.PhaseIdle {
		t.Fatalf("initial update state = %+v, want idle", state)
	}
	updateAPI.OpenWindow()
	if !openedWindow {
		t.Fatal("OpenWindow did not invoke host opener")
	}
	if err := updateAPI.OpenRelease("v0.2.0"); err != nil || openedURL != "https://github.com/maybk/librikit/releases/tag/v0.2.0" {
		t.Fatalf("OpenRelease(v0.2.0) = (%v, %q)", err, openedURL)
	}
	if err := updateAPI.OpenRelease("../evil"); err == nil {
		t.Fatal("expected invalid release tag rejected")
	}
	if updateAPI.Cancel() {
		t.Fatal("Cancel must return false while idle")
	}
}

func TestWorkbenchAPIPreviewPlanReturnsDomainBlockingInResult(t *testing.T) {
	root := t.TempDir()
	extDir := t.TempDir()
	svc := service.New(root, "0.1.0", settings.NewStore(root))
	t.Cleanup(func() { _ = svc.Shutdown(t.Context()) })

	srcPath := filepath.Join(extDir, "sample.txt")
	if err := os.WriteFile(srcPath, []byte("第一章 开始\n这是一段普通正文。\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	wbAPI := NewWorkbenchAPI(svc, nil)
	imported, err := wbAPI.ImportBook(srcPath, storage.BookMetadataPatch{}, "")
	if err != nil {
		t.Fatalf("ImportBook failed: %v", err)
	}

	recipe := libricore.DefaultRecipe()
	recipe.Output.Location = libricore.OutputLocation{Mode: libricore.OutputLocationCustom, Path: filepath.Join(t.TempDir(), "out")}
	recipe.Filter = &libricore.FilterSpec{
		Operator: libricore.FilterOperatorAND,
		Conditions: []libricore.FilterCondition{
			{Match: libricore.FilterMatchContains, Scope: libricore.FilterScopeAll, Keyword: "绝不存在的词"},
		},
	}

	// PreviewPlan 遇到领域阻断（过滤 0 命中）应返回 (res, nil) 并填充本地化 PlanError。
	blocked, err := wbAPI.PreviewPlan(imported.Book.ID, recipe)
	if err != nil {
		t.Fatalf("PreviewPlan should return nil RPC error on domain block, got: %v", err)
	}
	if blocked.Plan != nil || blocked.PlanError == "" {
		t.Fatalf("expected blocked plan with localized planError, got %+v", blocked)
	}

	// ExecuteExport 仍必须严格拒绝阻断状态提交。
	if _, execErr := wbAPI.ExecuteExport(imported.Book.ID, recipe); execErr == nil {
		t.Fatal("ExecuteExport must reject blocked plan")
	}
}

func TestWorkbenchChapterWorkflowAndMergeAPI(t *testing.T) {
	root := t.TempDir()
	extDir := t.TempDir()
	svc := service.New(root, "0.1.0", settings.NewStore(root))
	t.Cleanup(func() { _ = svc.Shutdown(t.Context()) })

	srcPath := filepath.Join(extDir, "classic.txt")
	content := "第一章 开篇\n正文一。\n手工分界 第二段\n正文二。\n"
	if err := os.WriteFile(srcPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	wbAPI := NewWorkbenchAPI(svc, nil)
	imported, err := wbAPI.ImportBook(srcPath, storage.BookMetadataPatch{}, "")
	if err != nil {
		t.Fatalf("ImportBook: %v", err)
	}
	ch0 := imported.Outline.Chapters[0]

	win, err := wbAPI.ReadChapterWindow(imported.Book.ID, ch0.ID, 0, 2, 1024)
	if err != nil || !win.Truncated || win.NextLine != 2 {
		t.Fatalf("ReadChapterWindow: %+v err=%v", win, err)
	}

	searchRes, err := wbAPI.SearchBook(imported.Book.ID, library.BookSearchRequest{Query: "正文"})
	if err != nil || searchRes.TotalMatches < 2 || len(searchRes.Groups) != 1 {
		t.Fatalf("SearchBook: %+v err=%v", searchRes, err)
	}
	repRes, err := wbAPI.ReplaceBook(imported.Book.ID, library.BookReplaceRequest{
		Scope:       library.ReplaceScopeAll,
		Query:       "正文一",
		Replacement: "首段一",
	})
	if err != nil || repRes.ReplacedMatches != 1 || repRes.ReplacedChapters != 1 {
		t.Fatalf("ReplaceBook: %+v err=%v", repRes, err)
	}

	splitRes, err := wbAPI.SplitChapter(imported.Book.ID, ch0.ID, 1, "第二段", libricore.LevelChapter)
	if err != nil || len(splitRes.State.Outline.Chapters) != 2 {
		t.Fatalf("SplitChapter: chapters=%d err=%v", len(splitRes.State.Outline.Chapters), err)
	}

	recipe := libricore.DefaultRecipe()
	recipe.Split = libricore.SplitSpec{Mode: libricore.SplitModePerChapter, Level: libricore.LevelChapter}
	recipe.Output.Location = libricore.OutputLocation{Mode: libricore.OutputLocationCustom, Path: filepath.Join(t.TempDir(), "out")}

	outPrev, err := wbAPI.PreviewOutput(imported.Book.ID, recipe, 2, false, 64*1024)
	if err != nil || outPrev.FirstTitle != "第二段" || !strings.Contains(outPrev.Text, "正文二。") {
		t.Fatalf("PreviewOutput: %+v err=%v", outPrev, err)
	}

	afterDel, err := wbAPI.DeleteChapters(imported.Book.ID, []string{splitRes.NewChapterID})
	if err != nil || len(afterDel.Outline.Chapters) != 1 || len(afterDel.Outline.Trash) != 1 {
		t.Fatalf("DeleteChapters: %+v err=%v", afterDel.Outline, err)
	}
	afterRestore, err := wbAPI.RestoreChapters(imported.Book.ID, []string{splitRes.NewChapterID})
	if err != nil || len(afterRestore.Outline.Chapters) != 2 {
		t.Fatalf("RestoreChapters: %+v err=%v", afterRestore.Outline, err)
	}

	mergeAPI := NewMergeAPI(svc)
	filePrev, err := mergeAPI.PreviewFile(srcPath, "")
	if err != nil || filePrev.TotalLines != 4 || filePrev.Name != "classic.txt" {
		t.Fatalf("MergeAPI.PreviewFile: %+v err=%v", filePrev, err)
	}
	merged, err := mergeAPI.ImportMerged(service.MergeOpenRequest{
		Name:    "合并样书",
		Files:   []merge.InputFile{{Path: srcPath}},
		Options: merge.Options{Name: "合并样书"},
	})
	if err != nil || !merged.Book.Source.IsMerged {
		t.Fatalf("MergeAPI.ImportMerged: %+v err=%v", merged, err)
	}

	presetAPI := NewPresetAPI(svc)
	rules := presetAPI.List("rule")
	if len(rules) < 2 {
		t.Fatalf("expected at least 2 builtin rules, got %d", len(rules))
	}
	reordered, err := presetAPI.Reorder("rule", []string{rules[1].ID, rules[0].ID})
	if err != nil || len(reordered) != len(rules) || reordered[0].ID != rules[1].ID || reordered[1].ID != rules[0].ID {
		t.Fatalf("PresetAPI.Reorder unexpected: len=%d err=%v", len(reordered), err)
	}
	if _, err := presetAPI.Reorder("bad-kind", nil); err == nil {
		t.Fatal("expected PresetAPI.Reorder to reject invalid kind")
	}
}
