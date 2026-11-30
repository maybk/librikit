package storage

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"uuid"
)

func TestDirectoryReplacementCommitAndRecovery(t *testing.T) {
	parent := t.TempDir()
	target := filepath.Join(parent, "book-1")
	if err := os.MkdirAll(target, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "marker.txt"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}

	staged := filepath.Join(parent, ".book-1.staged-abc")
	if err := os.MkdirAll(staged, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(staged, "marker.txt"), []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}

	tx, err := NewDirectoryReplacement(staged, target)
	if err != nil {
		t.Fatalf("NewDirectoryReplacement: %v", err)
	}
	if err := tx.Commit(); err != nil {
		t.Fatalf("Commit: %v", err)
	}
	got, err := os.ReadFile(filepath.Join(target, "marker.txt"))
	if err != nil || string(got) != "new" {
		t.Fatalf("marker after commit = (%q, %v), want new", string(got), err)
	}
	if _, err := os.Stat(replacementJournalPath(target)); !os.IsNotExist(err) {
		t.Fatalf("expected journal removed after commit, stat err = %v", err)
	}
}

func TestRecoverDirectoryReplacementScenarios(t *testing.T) {
	t.Run("rollback when backed up before publish", func(t *testing.T) {
		parent := t.TempDir()
		target := filepath.Join(parent, "book-rb")
		staged := filepath.Join(parent, ".book-rb.staged-1")
		backup := target + ".backup-" + uuid.NewV7().String()
		if err := os.MkdirAll(staged, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(backup, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(backup, "data.txt"), []byte("original"), 0o600); err != nil {
			t.Fatal(err)
		}
		writeTestJournal(t, target, replacementJournal{
			Version: replacementJournalVersion,
			Stage:   "backed_up",
			Target:  target,
			Staged:  staged,
			Backup:  backup,
		})

		if err := RecoverAllDirectoryReplacements(parent); err != nil {
			t.Fatalf("RecoverAllDirectoryReplacements: %v", err)
		}
		raw, err := os.ReadFile(filepath.Join(target, "data.txt"))
		if err != nil || string(raw) != "original" {
			t.Fatalf("expected rollback to original, got (%q, %v)", string(raw), err)
		}
		if _, err := os.Stat(staged); !os.IsNotExist(err) {
			t.Fatalf("expected staged cleaned, err = %v", err)
		}
	})

	t.Run("finalize when published with leftover backup", func(t *testing.T) {
		parent := t.TempDir()
		target := filepath.Join(parent, "book-pub")
		staged := filepath.Join(parent, ".book-pub.staged-2")
		backup := target + ".backup-" + uuid.NewV7().String()
		if err := os.MkdirAll(target, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(target, "data.txt"), []byte("published"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(backup, 0o700); err != nil {
			t.Fatal(err)
		}
		writeTestJournal(t, target, replacementJournal{
			Version: replacementJournalVersion,
			Stage:   "published",
			Target:  target,
			Staged:  staged,
			Backup:  backup,
		})

		if err := RecoverDirectoryReplacement(target); err != nil {
			t.Fatalf("RecoverDirectoryReplacement: %v", err)
		}
		raw, err := os.ReadFile(filepath.Join(target, "data.txt"))
		if err != nil || string(raw) != "published" {
			t.Fatalf("expected published retained, got (%q, %v)", string(raw), err)
		}
		if _, err := os.Stat(backup); !os.IsNotExist(err) {
			t.Fatalf("expected backup removed, err = %v", err)
		}
	})

	t.Run("reject out-of-bounds journal and symlink target", func(t *testing.T) {
		parent := t.TempDir()
		target := filepath.Join(parent, "book-bad")
		writeTestJournal(t, target, replacementJournal{
			Version: replacementJournalVersion,
			Stage:   "prepared",
			Target:  target,
			Staged:  filepath.Join(filepath.Dir(parent), ".book-bad.staged-escape"),
			Backup:  target + ".backup-" + uuid.NewV7().String(),
		})
		if err := RecoverDirectoryReplacement(target); err == nil {
			t.Fatal("expected error for out-of-bounds staged path")
		}

		if runtime.GOOS != "windows" {
			realDir := filepath.Join(parent, "real")
			linkTarget := filepath.Join(parent, "book-link")
			staged := filepath.Join(parent, ".book-link.staged-1")
			if err := os.MkdirAll(realDir, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(staged, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(realDir, linkTarget); err != nil {
				t.Fatal(err)
			}
			if _, err := NewDirectoryReplacement(staged, linkTarget); err == nil {
				t.Fatal("expected error when target is symlink")
			}
		}
	})
}

func writeTestJournal(t *testing.T, target string, j replacementJournal) {
	t.Helper()
	raw, err := json.Marshal(j)
	if err != nil {
		t.Fatal(err)
	}
	if err := WritePrivateFile(replacementJournalPath(target), append(raw, '\n')); err != nil {
		t.Fatal(err)
	}
}
