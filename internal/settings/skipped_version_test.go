package settings

import (
	"os"
	"strings"
	"testing"

	"librikit/internal/storage"
)

func TestSkippedUpdateVersionNormalizationAndProcessLocalRevision(t *testing.T) {
	root := t.TempDir()
	store := NewStore(root)

	initial, err := store.Get()
	if err != nil {
		t.Fatalf("initial Get: %v", err)
	}
	if initial.Revision != 0 || initial.SkippedUpdateVersion != "" {
		t.Fatalf("unexpected initial settings: rev=%d skipped=%q", initial.Revision, initial.SkippedUpdateVersion)
	}

	rawSkip := " v0.2.0-rc.1+build "
	saved, err := store.Update(Patch{SkippedUpdateVersion: &rawSkip})
	if err != nil {
		t.Fatalf("Update(skip): %v", err)
	}
	if saved.SkippedUpdateVersion != "0.2.0-rc.1+build" || saved.Revision != 1 {
		t.Fatalf("unexpected saved settings: rev=%d skipped=%q", saved.Revision, saved.SkippedUpdateVersion)
	}

	for _, invalid := range []string{"../evil", "not-a-version", strings.Repeat("1", 40), "0.2.0?x=1"} {
		v := invalid
		res, patchErr := store.Update(Patch{SkippedUpdateVersion: &v})
		if patchErr != nil {
			t.Fatalf("Update(%q): %v", invalid, patchErr)
		}
		if res.SkippedUpdateVersion != "" {
			t.Fatalf("expected invalid skipped version %q to normalize to empty, got %q", invalid, res.SkippedUpdateVersion)
		}
	}

	valid := "0.3.0"
	saved2, err := store.Update(Patch{SkippedUpdateVersion: &valid})
	if err != nil {
		t.Fatalf("Update(0.3.0): %v", err)
	}
	if saved2.Revision <= saved.Revision {
		t.Fatalf("expected strictly increasing revision, got %d <= %d", saved2.Revision, saved.Revision)
	}

	diskRaw, err := os.ReadFile(storage.SettingsPath(root))
	if err != nil {
		t.Fatalf("read settings.json: %v", err)
	}
	if strings.Contains(string(diskRaw), `"revision"`) {
		t.Fatalf("settings.json must not persist process-local revision: %s", string(diskRaw))
	}
	if !strings.Contains(string(diskRaw), `"skippedUpdateVersion": "0.3.0"`) {
		t.Fatalf("settings.json must persist skippedUpdateVersion: %s", string(diskRaw))
	}

	reloaded, err := store.Get()
	if err != nil {
		t.Fatalf("Get after update: %v", err)
	}
	if reloaded.Revision != saved2.Revision || reloaded.SkippedUpdateVersion != "0.3.0" {
		t.Fatalf("cached settings mismatch: %+v", reloaded)
	}
}
