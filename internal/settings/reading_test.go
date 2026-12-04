package settings

import (
	"os"
	"path/filepath"
	"testing"

	"librikit/internal/apperr"
	"librikit/internal/storage"
)

func TestReadingSettingsPatchRoundTripAndNormalize(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	store := NewStore(root)

	// 兼容旧版未包含 reading 字段的 settings.json，应自动补齐默认值。
	settingsPath := storage.SettingsPath(root)
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0o700); err != nil {
		t.Fatal(err)
	}
	legacy := `{"language":"zh-CN","closeAction":"tray","defaultOutput":{"mode":"beside"},"conflict":"rename","defaultRecipe":"builtin:default","taskConcurrency":2,"theme":"light","accent":"kit","autoCheckUpdate":true,"debugLogging":false}`
	if err := os.WriteFile(settingsPath, []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	loaded, err := store.Get()
	if err != nil {
		t.Fatalf("load legacy settings: %v", err)
	}
	if loaded.Reading != DefaultReadingSettings() {
		t.Fatalf("legacy reading = %+v, want %+v", loaded.Reading, DefaultReadingSettings())
	}

	// 仅更新单个子字段，其余子字段保持不变。
	theme := ReadingThemeLinen
	fontSize := 19
	indent := true
	updated, err := store.Update(Patch{
		Reading: &ReadingSettingsPatch{
			Theme:           &theme,
			FontSize:        &fontSize,
			FirstLineIndent: &indent,
		},
	})
	if err != nil {
		t.Fatalf("update reading patch 1: %v", err)
	}
	if updated.Reading.Theme != ReadingThemeLinen || updated.Reading.FontSize != 19 || !updated.Reading.FirstLineIndent {
		t.Fatalf("unexpected reading patch 1 result: %+v", updated.Reading)
	}
	if updated.Reading.FontFamily != ReadingFontSans || updated.Reading.LineHeight != ReadingLineStandard || updated.Reading.ContentWidth != ReadingWidthStandard {
		t.Fatalf("untouched fields changed unexpectedly: %+v", updated.Reading)
	}

	fontFamily := ReadingFontSerif
	lineHeight := ReadingLineRelaxed
	width := ReadingWidthNarrow
	pinned := true
	updated, err = store.Update(Patch{
		Reading: &ReadingSettingsPatch{
			FontFamily:         &fontFamily,
			LineHeight:         &lineHeight,
			ContentWidth:       &width,
			FocusOutlinePinned: &pinned,
		},
	})
	if err != nil {
		t.Fatalf("update reading patch 2: %v", err)
	}

	reloaded, err := NewStore(root).Get()
	if err != nil {
		t.Fatalf("reload settings: %v", err)
	}
	if reloaded.Reading != updated.Reading {
		t.Fatalf("reloaded reading = %+v, want %+v", reloaded.Reading, updated.Reading)
	}
}

func TestReadingSettingsValidationRejectsInvalidFields(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	store := NewStore(root)

	badTheme := "wood"
	if _, err := store.Update(Patch{Reading: &ReadingSettingsPatch{Theme: &badTheme}}); apperr.ReasonOf(err) != apperr.ReasonInvalidReading {
		t.Fatalf("invalid theme err = %v, want ReasonInvalidReading", err)
	}

	badFont := "comic"
	if _, err := store.Update(Patch{Reading: &ReadingSettingsPatch{FontFamily: &badFont}}); apperr.ReasonOf(err) != apperr.ReasonInvalidReading {
		t.Fatalf("invalid font err = %v, want ReasonInvalidReading", err)
	}

	for _, size := range []int{13, 25, -1} {
		sz := size
		if _, err := store.Update(Patch{Reading: &ReadingSettingsPatch{FontSize: &sz}}); apperr.ReasonOf(err) != apperr.ReasonInvalidReading {
			t.Fatalf("invalid fontSize %d err = %v, want ReasonInvalidReading", size, err)
		}
	}

	badLine := "loose"
	if _, err := store.Update(Patch{Reading: &ReadingSettingsPatch{LineHeight: &badLine}}); apperr.ReasonOf(err) != apperr.ReasonInvalidReading {
		t.Fatalf("invalid lineHeight err = %v, want ReasonInvalidReading", err)
	}

	badWidth := "ultra"
	if _, err := store.Update(Patch{Reading: &ReadingSettingsPatch{ContentWidth: &badWidth}}); apperr.ReasonOf(err) != apperr.ReasonInvalidReading {
		t.Fatalf("invalid contentWidth err = %v, want ReasonInvalidReading", err)
	}
}
