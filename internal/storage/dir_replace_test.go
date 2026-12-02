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
	root := t.TempDir()
	booksDir := BooksDir(root)
	journalsDir := JournalsDir(root)
	stagingDir := RunStagingDir(root, "run-commit")

	target := filepath.Join(booksDir, "book-1")
	if err := os.MkdirAll(target, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "marker.txt"), []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}

	staged := filepath.Join(stagingDir, ".book-1.staged-abc")
	if err := os.MkdirAll(staged, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(staged, "marker.txt"), []byte("new"), 0o600); err != nil {
		t.Fatal(err)
	}

	tx, err := NewDirectoryReplacement(staged, target, journalsDir)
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
	if _, err := os.Stat(replacementJournalPath(target, journalsDir)); !os.IsNotExist(err) {
		t.Fatalf("expected journal removed after commit, stat err = %v", err)
	}
	// books/ 下不应留下任何 backup 或 journal 杂物。
	entries, err := os.ReadDir(booksDir)
	if err != nil || len(entries) != 1 || entries[0].Name() != "book-1" {
		t.Fatalf("expected pure books dir with only book-1, got %v (err=%v)", entries, err)
	}
}

func TestRecoverDirectoryReplacementScenarios(t *testing.T) {
	t.Run("rollback when backed up before publish even if tmp removed", func(t *testing.T) {
		root := t.TempDir()
		booksDir := BooksDir(root)
		journalsDir := JournalsDir(root)
		target := filepath.Join(booksDir, "book-rb")
		staged := filepath.Join(RunStagingDir(root, "old-run"), ".book-rb.staged-1")
		backup := filepath.Join(journalsDir, "book-rb.backup-"+uuid.NewV7().String())

		if err := os.MkdirAll(booksDir, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(backup, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(backup, "data.txt"), []byte("original"), 0o600); err != nil {
			t.Fatal(err)
		}
		// 故意不创建 staged（模拟崩溃后 tmp/ 已被手动清空），验证仍可从 journals/ 回滚恢复。
		writeTestJournal(t, target, journalsDir, replacementJournal{
			Version: replacementJournalVersion,
			Stage:   "backed_up",
			Target:  target,
			Staged:  staged,
			Backup:  backup,
		})

		if err := RecoverAllDirectoryReplacements(journalsDir, booksDir); err != nil {
			t.Fatalf("RecoverAllDirectoryReplacements: %v", err)
		}
		raw, err := os.ReadFile(filepath.Join(target, "data.txt"))
		if err != nil || string(raw) != "original" {
			t.Fatalf("expected rollback to original, got (%q, %v)", string(raw), err)
		}
		if _, err := os.Stat(backup); !os.IsNotExist(err) {
			t.Fatalf("expected backup moved back to target, err = %v", err)
		}
	})

	t.Run("finalize when published with leftover backup", func(t *testing.T) {
		root := t.TempDir()
		booksDir := BooksDir(root)
		journalsDir := JournalsDir(root)
		target := filepath.Join(booksDir, "book-pub")
		staged := filepath.Join(RunStagingDir(root, "old-run"), ".book-pub.staged-2")
		backup := filepath.Join(journalsDir, "book-pub.backup-"+uuid.NewV7().String())
		if err := os.MkdirAll(target, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(target, "data.txt"), []byte("published"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(backup, 0o700); err != nil {
			t.Fatal(err)
		}
		writeTestJournal(t, target, journalsDir, replacementJournal{
			Version: replacementJournalVersion,
			Stage:   "published",
			Target:  target,
			Staged:  staged,
			Backup:  backup,
		})

		if err := RecoverDirectoryReplacement(target, journalsDir); err != nil {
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

	t.Run("reject out-of-bounds journal and never delete external staged dir", func(t *testing.T) {
		root := t.TempDir()
		booksDir := BooksDir(root)
		journalsDir := JournalsDir(root)
		target := filepath.Join(booksDir, "book-bad")
		if err := os.MkdirAll(target, 0o700); err != nil {
			t.Fatal(err)
		}

		// 1) Backup 指向 journalsDir 外部时必须严格拒绝。
		outsideBackup := filepath.Join(root, "book-bad.backup-"+uuid.NewV7().String())
		if err := os.MkdirAll(outsideBackup, 0o700); err != nil {
			t.Fatal(err)
		}
		writeTestJournal(t, target, journalsDir, replacementJournal{
			Version: replacementJournalVersion,
			Stage:   "backed_up",
			Target:  target,
			Staged:  filepath.Join(RunStagingDir(root, "r1"), ".book-bad.staged-1"),
			Backup:  outsideBackup,
		})
		if err := RecoverDirectoryReplacement(target, journalsDir); err == nil {
			t.Fatal("expected error for out-of-bounds backup path")
		}
		if _, err := os.Stat(outsideBackup); err != nil {
			t.Fatalf("outside backup directory must not be touched: %v", err)
		}

		// 2) 即使 staged 指向外部任意路径，prepared 恢复也不得删除 staged。
		externalDir := filepath.Join(t.TempDir(), ".book-bad.staged-external")
		if err := os.MkdirAll(externalDir, 0o700); err != nil {
			t.Fatal(err)
		}
		writeTestJournal(t, target, journalsDir, replacementJournal{
			Version: replacementJournalVersion,
			Stage:   "prepared",
			Target:  target,
			Staged:  externalDir,
			Backup:  filepath.Join(journalsDir, "book-bad.backup-"+uuid.NewV7().String()),
		})
		if err := RecoverDirectoryReplacement(target, journalsDir); err != nil {
			t.Fatalf("RecoverDirectoryReplacement prepared: %v", err)
		}
		if _, err := os.Stat(externalDir); err != nil {
			t.Fatalf("recovery must never delete staged directory %q: %v", externalDir, err)
		}

		// 3) 拒绝嵌套/重叠目录与符号链接 target。
		nestedStage := filepath.Join(target, ".book-bad.staged-nested")
		if err := os.MkdirAll(nestedStage, 0o700); err != nil {
			t.Fatal(err)
		}
		if _, err := NewDirectoryReplacement(nestedStage, target, journalsDir); err == nil {
			t.Fatal("expected error for nested staged inside target")
		}

		if runtime.GOOS != "windows" {
			realDir := filepath.Join(root, "real")
			linkTarget := filepath.Join(booksDir, "book-link")
			staged := filepath.Join(RunStagingDir(root, "r2"), ".book-link.staged-1")
			if err := os.MkdirAll(realDir, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(staged, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(realDir, linkTarget); err != nil {
				t.Fatal(err)
			}
			if _, err := NewDirectoryReplacement(staged, linkTarget, journalsDir); err == nil {
				t.Fatal("expected error when target is symlink")
			}
		}
	})
}

func writeTestJournal(t *testing.T, target, journalsDir string, j replacementJournal) {
	t.Helper()
	raw, err := json.Marshal(j)
	if err != nil {
		t.Fatal(err)
	}
	if err := WritePrivateFile(replacementJournalPath(target, journalsDir), append(raw, '\n')); err != nil {
		t.Fatal(err)
	}
}
