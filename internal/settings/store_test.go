package settings

import (
	"os"
	"path/filepath"
	"testing"

	"librikit/internal/apperr"
	"librikit/internal/storage"
)

func TestStoreDefaultsAndUpdateRoundTrip(t *testing.T) {
	root := t.TempDir()
	store := NewStore(root)

	got, err := store.Get()
	if err != nil {
		t.Fatalf("Get defaults: %v", err)
	}
	if got != Default() {
		t.Fatalf("got %#v, want %#v", got, Default())
	}

	lang := LanguageEnUS
	closeAct := CloseActionQuit
	conc := 4
	theme := ThemeDark
	accent := AccentPine
	auto := false
	debug := true
	customDir := t.TempDir()
	updated, err := store.Update(Patch{
		Language:        &lang,
		CloseAction:     &closeAct,
		DefaultOutput:   &DefaultOutput{Mode: OutputModeCustom, Path: customDir},
		TaskConcurrency: &conc,
		Theme:           &theme,
		Accent:          &accent,
		AutoCheckUpdate: &auto,
		DebugLogging:    &debug,
	})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	if updated.Language != LanguageEnUS || updated.CloseAction != CloseActionQuit || updated.TaskConcurrency != 4 || updated.DefaultOutput.Path != customDir {
		t.Fatalf("unexpected updated settings: %#v", updated)
	}

	reloaded, err := NewStore(root).Get()
	if err != nil {
		t.Fatalf("reload Get: %v", err)
	}
	want := updated
	want.Revision = 0
	if reloaded != want {
		t.Fatalf("reloaded %#v != updated %#v", reloaded, want)
	}
}

func TestStoreRejectsInvalidValuesAndBacksUpCorruptFile(t *testing.T) {
	root := t.TempDir()
	store := NewStore(root)

	badConc := 9
	if _, err := store.Update(Patch{TaskConcurrency: &badConc}); apperr.ReasonOf(err) != apperr.ReasonInvalidTaskConcurrency {
		t.Fatalf("expected ReasonInvalidTaskConcurrency, got %v", err)
	}
	badAccent := "violet"
	if _, err := store.Update(Patch{Accent: &badAccent}); apperr.ReasonOf(err) != apperr.ReasonInvalidAccent {
		t.Fatalf("expected ReasonInvalidAccent, got %v", err)
	}
	inkAccent := AccentInk
	if updated, err := store.Update(Patch{Accent: &inkAccent}); err != nil || updated.Accent != AccentInk {
		t.Fatalf("expected AccentInk to persist, got %#v err=%v", updated, err)
	}
	if _, err := store.Update(Patch{DefaultOutput: &DefaultOutput{Mode: OutputModeCustom, Path: "relative"}}); apperr.ReasonOf(err) != apperr.ReasonInvalidOutputPath {
		t.Fatalf("expected ReasonInvalidOutputPath, got %v", err)
	}

	settingsPath := storage.SettingsPath(root)
	if err := os.MkdirAll(filepath.Dir(settingsPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(settingsPath, []byte("{corrupt"), 0o600); err != nil {
		t.Fatal(err)
	}

	corruptStore := NewStore(root)
	got, err := corruptStore.Get()
	if err == nil {
		t.Fatal("expected error when loading corrupt settings.json")
	}
	if got != Default() {
		t.Fatalf("expected fallback to Default(), got %#v", got)
	}
	backup := corruptStore.CorruptBackupPath()
	if backup == "" {
		t.Fatal("expected corrupt settings file to be backed up")
	}
	if _, statErr := os.Stat(backup); statErr != nil {
		t.Fatalf("expected backup file %q to exist: %v", backup, statErr)
	}
}
