package api

import (
	"os"
	"path/filepath"
	"testing"

	"librikit/internal/service"
	"librikit/internal/settings"
	"librikit/internal/update"
	"librikit/libricore"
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

func TestWorkbenchAPIPreviewPlanReturnsDomainBlockingInSnapshot(t *testing.T) {
	root := t.TempDir()
	svc := service.New(root, "0.1.0", settings.NewStore(root))
	t.Cleanup(func() { _ = svc.Shutdown(t.Context()) })

	srcPath := filepath.Join(root, "sample.txt")
	if err := os.WriteFile(srcPath, []byte("第一章 开始\n这是一段普通正文。\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	wbAPI := NewWorkbenchAPI(svc, nil)
	snap, err := wbAPI.Open(srcPath, "")
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}

	recipe := libricore.DefaultRecipe()
	recipe.Filter = &libricore.FilterSpec{
		Operator: libricore.FilterOperatorAND,
		Conditions: []libricore.FilterCondition{
			{Match: libricore.FilterMatchContains, Scope: libricore.FilterScopeAll, Keyword: "绝不存在的词"},
		},
	}

	// PreviewPlan 遇到领域阻断（过滤 0 命中）应返回 (snap, nil) 并填充本地化 PlanError，不丢失快照。
	blocked, err := wbAPI.PreviewPlan(snap.ID, recipe)
	if err != nil {
		t.Fatalf("PreviewPlan should return nil RPC error on domain block, got: %v", err)
	}
	if blocked.Plan != nil || blocked.PlanError == "" || blocked.Revision <= snap.Revision {
		t.Fatalf("expected blocked snapshot with localized planError, got %+v", blocked)
	}

	// Execute 仍必须严格拒绝阻断状态提交。
	if _, execErr := wbAPI.Execute(snap.ID, recipe); execErr == nil {
		t.Fatal("Execute must reject blocked plan")
	}
}

func TestWorkbenchAndMergeNewPreviewAPIs(t *testing.T) {
	root := t.TempDir()
	svc := service.New(root, "0.1.0", settings.NewStore(root))
	t.Cleanup(func() { _ = svc.Shutdown(t.Context()) })

	srcPath := filepath.Join(root, "classic.txt")
	content := "第一章 开篇\n正文一。\n手工分界 第二段\n正文二。\n"
	if err := os.WriteFile(srcPath, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	wbAPI := NewWorkbenchAPI(svc, nil)
	snap, err := wbAPI.Open(srcPath, "")
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	win, err := wbAPI.ReadWindow(snap.ID, snap.Outline.Nodes[0].Range, 0, 2, 1024)
	if err != nil || !win.Truncated || win.NextLine != 2 {
		t.Fatalf("ReadWindow: %+v err=%v", win, err)
	}

	withSplit, err := wbAPI.AddManualSplit(snap.ID, 2, "第二段", libricore.LevelChapter)
	if err != nil || len(withSplit.Outline.Nodes) != 2 {
		t.Fatalf("AddManualSplit: nodes=%d err=%v", len(withSplit.Outline.Nodes), err)
	}

	recipe := libricore.DefaultRecipe()
	recipe.Split = libricore.SplitSpec{Mode: libricore.SplitModePerChapter, Level: libricore.LevelChapter}
	recipe.Output.Location = libricore.OutputLocation{Mode: libricore.OutputLocationCustom, Path: filepath.Join(root, "out")}

	outPrev, err := wbAPI.PreviewOutput(snap.ID, recipe, 2, false, 64*1024)
	if err != nil || outPrev.FirstTitle != "第二段" {
		t.Fatalf("PreviewOutput: %+v err=%v", outPrev, err)
	}

	afterUndo, err := wbAPI.RemoveManualSplit(snap.ID, 2)
	if err != nil || len(afterUndo.Outline.Nodes) != 1 {
		t.Fatalf("RemoveManualSplit: nodes=%d err=%v", len(afterUndo.Outline.Nodes), err)
	}

	mergeAPI := NewMergeAPI(svc)
	filePrev, err := mergeAPI.PreviewFile(srcPath, "")
	if err != nil || filePrev.TotalLines != 4 || filePrev.Name != "classic.txt" {
		t.Fatalf("MergeAPI.PreviewFile: %+v err=%v", filePrev, err)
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
