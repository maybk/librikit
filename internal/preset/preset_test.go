package preset_test

import (
	"os"
	"path/filepath"
	"testing"

	"librikit/internal/apperr"
	"librikit/internal/preset"
	"librikit/internal/storage"
	"librikit/libricore"
)

func TestPresetCRUDRestoreDefaultsAndBrokenRefs(t *testing.T) {
	store := preset.NewStore(t.TempDir())

	// 内置规则只读，允许改启用状态但不允许改 pattern。
	bRule, err := store.Get("builtin:cn-chapter")
	if err != nil {
		t.Fatalf("get builtin rule: %v", err)
	}
	bRule.Enabled = false
	if updated, err := store.Save(bRule); err != nil || updated.Enabled {
		t.Fatalf("toggle builtin enabled failed: updated=%+v err=%v", updated, err)
	}
	bRule.Pattern = "^hack$"
	if _, err := store.Save(bRule); err == nil {
		t.Fatal("expected modifying builtin pattern to be rejected")
	}

	// 新建用户命名模板与引用它的配方。
	nItem, err := store.Save(preset.Item{
		Kind:     preset.KindNaming,
		Name:     "我的命名",
		Template: "{index:3}_{title}",
		Enabled:  true,
	})
	if err != nil {
		t.Fatalf("save naming preset: %v", err)
	}
	rec := libricore.DefaultRecipe()
	rec.Output.Naming = libricore.NamingSpec{PresetID: nItem.ID}
	rItem, err := store.Save(preset.Item{
		Kind:        preset.KindRecipe,
		Name:        "我的配方",
		Enabled:     true,
		Recognition: &rec.Recognition,
		Clean:       &rec.Clean,
		Split:       &rec.Split,
		Output:      &rec.Output,
	})
	if err != nil {
		t.Fatalf("save recipe preset: %v", err)
	}

	// 恢复默认只重置内置覆盖，不影响用户预设。
	if err := store.RestoreDefaults(); err != nil {
		t.Fatalf("RestoreDefaults: %v", err)
	}
	restored, _ := store.Get("builtin:cn-chapter")
	if !restored.Enabled {
		t.Fatal("expected builtin rule enabled restored to true")
	}
	if _, err := store.Get(rItem.ID); err != nil {
		t.Fatalf("user recipe should survive RestoreDefaults: %v", err)
	}

	// 删除被配方引用的命名模板后，配方自动标出 brokenRefs。
	if err := store.Delete(nItem.ID); err != nil {
		t.Fatalf("delete naming preset: %v", err)
	}
	rechecked, err := store.Get(rItem.ID)
	if err != nil || len(rechecked.BrokenRefs) != 1 || rechecked.BrokenRefs[0] != nItem.ID {
		t.Fatalf("expected broken ref %s, got %+v err=%v", nItem.ID, rechecked.BrokenRefs, err)
	}
}

func TestPresetBundleRoundTripAndLegadoImport(t *testing.T) {
	store := preset.NewStore(t.TempDir())

	rule, err := store.Save(preset.Item{
		Kind:    preset.KindRule,
		Name:    "自定义日志章",
		Level:   "chapter",
		Syntax:  libricore.RuleSyntaxTemplate,
		Pattern: "LOG-*",
		Example: "LOG-001 开始",
		Enabled: true,
	})
	if err != nil {
		t.Fatalf("save user rule: %v", err)
	}

	hits, err := preset.TestRule(rule, "前言\nLOG-001 开始\n正文\nLOG-002 继续")
	if err != nil || len(hits) != 2 || hits[1].Ordinal == nil || *hits[1].Ordinal != 2 {
		t.Fatalf("TestRule unexpected: hits=%+v err=%v", hits, err)
	}

	rawBundle, err := store.Export([]string{rule.ID}, false)
	if err != nil {
		t.Fatalf("Export failed: %v", err)
	}
	store2 := preset.NewStore(t.TempDir())
	impRes, err := store2.ConfirmImport(rawBundle, "rename")
	if err != nil || len(impRes.Imported) != 1 || impRes.Imported[0].Pattern != "LOG-*" {
		t.Fatalf("ConfirmImport bundle failed: %+v err=%v", impRes, err)
	}

	// Legado JSON 数组导入：第 1 条自检通过启用，第 2 条示例不匹配则禁用并标 warning。
	legadoJSON := `[
		{"name":"站点A","rule":"^第[0-9]+章.*$","example":"第1章 启程","enable":true,"serialNumber":1},
		{"name":"站点B","rule":"^Chapter [0-9]+$","example":"不匹配的示例","enable":true,"serialNumber":2}
	]`
	prev, err := store2.PreviewImport([]byte(legadoJSON))
	if err != nil || len(prev) != 2 {
		t.Fatalf("PreviewImport legado failed: %+v err=%v", prev, err)
	}
	if !prev[0].Item.Enabled || prev[1].Item.Enabled ||
		prev[1].WarningReason() != apperr.ReasonPresetExampleMismatch {
		t.Fatalf("legado self-check behavior wrong: %+v", prev)
	}
	legRes, err := store2.ConfirmImport([]byte(legadoJSON), "rename")
	if err != nil || len(legRes.Imported) != 2 {
		t.Fatalf("ConfirmImport legado failed: %+v err=%v", legRes, err)
	}
}

func TestPresetSaveRejectsPathTraversalUserID(t *testing.T) {
	store := preset.NewStore(t.TempDir())
	for _, badID := range []string{
		"user:../../escape",
		"user:dir/sub",
		"user:dir\\sub",
		"user:..",
		"other:abc",
	} {
		if _, err := store.Save(preset.Item{
			Kind:     preset.KindNaming,
			ID:       badID,
			Name:     "bad",
			Template: "{name}",
			Enabled:  true,
		}); err == nil {
			t.Fatalf("expected invalid user preset id %q to be rejected", badID)
		}
	}
}

func TestPresetReorderAtomicAndRollback(t *testing.T) {
	dir := t.TempDir()
	store := preset.NewStore(dir)

	u1, err := store.Save(preset.Item{
		Kind:    preset.KindRule,
		Name:    "自定义规则一",
		Level:   "chapter",
		Syntax:  libricore.RuleSyntaxTemplate,
		Pattern: "SEC-*",
		Enabled: true,
	})
	if err != nil {
		t.Fatalf("save u1: %v", err)
	}
	u2, err := store.Save(preset.Item{
		Kind:    preset.KindRule,
		Name:    "自定义规则二",
		Level:   "chapter",
		Syntax:  libricore.RuleSyntaxTemplate,
		Pattern: "PART-*",
		Enabled: true,
	})
	if err != nil {
		t.Fatalf("save u2: %v", err)
	}

	initial := store.List(preset.KindRule)
	var builtinIDs []string
	for _, item := range initial {
		if item.Builtin {
			builtinIDs = append(builtinIDs, item.ID)
		}
	}
	if len(builtinIDs) < 2 {
		t.Fatalf("expected at least 2 builtin rules, got %d", len(builtinIDs))
	}

	// 将用户规则与内置规则穿插重排，同时夹杂未知/重复 ID 与缺省项：应去重并保留剩余同类别预设相对顺序。
	wantFirst := []string{u2.ID, builtinIDs[1], u1.ID, builtinIDs[0]}
	reordered, err := store.Reorder(preset.KindRule, []string{
		u2.ID,
		"nonexistent:id",
		builtinIDs[1],
		u2.ID,
		u1.ID,
		builtinIDs[0],
	})
	if err != nil {
		t.Fatalf("Reorder failed: %v", err)
	}
	if len(reordered) != len(initial) {
		t.Fatalf("reordered len = %d, want %d", len(reordered), len(initial))
	}
	for i, wantID := range wantFirst {
		if reordered[i].ID != wantID {
			t.Fatalf("reordered[%d].ID = %q, want %q", i, reordered[i].ID, wantID)
		}
	}
	for i, item := range reordered {
		if wantOrder := (i + 1) * 10; item.Order != wantOrder {
			t.Fatalf("reordered[%d].Order = %d, want %d", i, item.Order, wantOrder)
		}
	}

	// 重启加载后内置覆盖表与用户预设文件顺序保持一致。
	reloaded := preset.NewStore(dir).List(preset.KindRule)
	for i := range reordered {
		if reloaded[i].ID != reordered[i].ID || reloaded[i].Order != reordered[i].Order {
			t.Fatalf("reloaded[%d] = (%q,%d), want (%q,%d)", i, reloaded[i].ID, reloaded[i].Order, reordered[i].ID, reordered[i].Order)
		}
	}

	// 非法 kind 返回 preset.invalid。
	if _, err := store.Reorder("invalid-kind", []string{u1.ID}); apperr.CodeOf(err) != apperr.CodePresetInvalid {
		t.Fatalf("expected CodePresetInvalid, got %v", err)
	}

	// 模拟内置覆盖写盘失败（用非空目录占据 config/presets/builtin-overrides.json）：用户预设文件与内存均应完整回滚。
	overridesPath := filepath.Join(storage.PresetsDir(dir), "builtin-overrides.json")
	if err := os.Remove(overridesPath); err != nil {
		t.Fatalf("remove overrides file: %v", err)
	}
	if err := os.Mkdir(overridesPath, 0o700); err != nil {
		t.Fatalf("mkdir overrides blocker: %v", err)
	}
	if err := os.WriteFile(filepath.Join(overridesPath, "keep"), []byte("x"), 0o600); err != nil {
		t.Fatalf("write blocker child: %v", err)
	}

	reversed := make([]string, len(reordered))
	for i := range reordered {
		reversed[i] = reordered[len(reordered)-1-i].ID
	}
	if _, err := store.Reorder(preset.KindRule, reversed); err == nil {
		t.Fatal("expected Reorder to fail when builtin-overrides.json is blocked by a directory")
	}

	afterFail := store.List(preset.KindRule)
	for i := range reordered {
		if afterFail[i].ID != reordered[i].ID || afterFail[i].Order != reordered[i].Order {
			t.Fatalf("memory not rolled back at [%d]: got (%q,%d), want (%q,%d)", i, afterFail[i].ID, afterFail[i].Order, reordered[i].ID, reordered[i].Order)
		}
	}

	// 清理阻断目录后重新读取用户预设文件，确认磁盘上的用户预设顺序也已回滚。
	if err := os.RemoveAll(overridesPath); err != nil {
		t.Fatalf("cleanup blocker: %v", err)
	}
	reloadedUser, err := preset.NewStore(dir).Get(u2.ID)
	if err != nil {
		t.Fatalf("reload u2: %v", err)
	}
	if reloadedUser.Order != reordered[0].Order {
		t.Fatalf("disk user preset order not rolled back: got %d, want %d", reloadedUser.Order, reordered[0].Order)
	}

	// 将内置预设重排回默认顺序时，应清理冗余覆盖条目保持覆盖表精简。
	cleanDir := t.TempDir()
	cleanStore := preset.NewStore(cleanDir)
	defaultRecipes := cleanStore.List(preset.KindRecipe)
	if len(defaultRecipes) >= 2 {
		swapped := []string{defaultRecipes[1].ID, defaultRecipes[0].ID}
		if _, err := cleanStore.Reorder(preset.KindRecipe, swapped); err != nil {
			t.Fatalf("swap builtin recipes: %v", err)
		}
		origIDs := make([]string, len(defaultRecipes))
		for i, item := range defaultRecipes {
			origIDs[i] = item.ID
		}
		if _, err := cleanStore.Reorder(preset.KindRecipe, origIDs); err != nil {
			t.Fatalf("restore builtin recipes order: %v", err)
		}
		raw, err := os.ReadFile(filepath.Join(storage.PresetsDir(cleanDir), "builtin-overrides.json"))
		if err != nil {
			t.Fatalf("read overrides json: %v", err)
		}
		if string(raw) != "{}\n" {
			t.Fatalf("expected pruned empty overrides, got %q", string(raw))
		}
	}
}
