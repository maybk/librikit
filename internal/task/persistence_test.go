package task

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"librikit/internal/storage"
	"librikit/libricore"
	"librikit/libricore/outline/builtin"
	"librikit/libricore/textio"
)

func TestSubmitRejectsUnwritableIndexAndRollsBackOrphanDetails(t *testing.T) {
	root := t.TempDir()
	m := NewManager(root, "", 1, Hooks{})
	indexPath := storage.TasksIndexPath(root)
	if err := os.MkdirAll(indexPath, 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Submit(SubmitRequest{Name: "book"}); err == nil || len(m.List()) != 0 {
		t.Fatalf("unpersisted tasks were accepted: %v", err)
	}
	entries, err := os.ReadDir(storage.TaskItemsDir(root))
	if err != nil && !os.IsNotExist(err) {
		t.Fatalf("ReadDir items: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("expected failed submit to roll back written detail files, got %d entries", len(entries))
	}
}

func TestSubmitReservesSpaceForIndexGrowth(t *testing.T) {
	root := t.TempDir()
	m := NewManager(root, "", 1, Hooks{})
	if _, err := m.Submit(SubmitRequest{Name: "existing task"}); err != nil {
		t.Fatal(err)
	}
	reqs := make([]SubmitRequest, 64)
	name := strings.Repeat("a", maxSubmittedIndexBytes/len(reqs)+1)
	for i := range reqs {
		reqs[i].Name = name
	}
	if _, err := m.SubmitMany(reqs); err == nil {
		t.Fatal("accepted more task index data than startup can safely budget")
	}
	if restored := NewManager(root, "", 1, Hooks{}).List(); len(restored) != 1 || restored[0].Name != "existing task" {
		t.Fatalf("previous queue was not preserved, recovered %d entries", len(restored))
	}
	items, err := os.ReadDir(storage.TaskItemsDir(root))
	if err != nil || len(items) != 1 {
		t.Fatalf("failed batch submit left orphan detail files: %v, %v", items, err)
	}
}

func TestUnreadableTaskIndexIsNotOverwrittenAndPreservesItems(t *testing.T) {
	root := t.TempDir()
	path := storage.TasksIndexPath(root)
	if err := os.MkdirAll(path, 0o700); err != nil {
		t.Fatal(err)
	}
	itemPath, err := storage.TaskItemPath(root, "keep-me")
	if err != nil {
		t.Fatal(err)
	}
	if err := storage.WritePrivateFile(itemPath, []byte(`{}`+"\n")); err != nil {
		t.Fatal(err)
	}

	m := NewManager(root, "", 1, Hooks{})
	if m.LoadError() == nil {
		t.Fatal("expected load error for non-regular task index path")
	}
	if _, err := m.Submit(SubmitRequest{Name: "new task"}); err == nil {
		t.Fatal("unreadable index was treated as empty")
	}
	if _, err := os.Stat(itemPath); err != nil {
		t.Fatalf("loadErr must not trigger orphan detail cleanup: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		t.Fatalf("unreadable path was modified: %v, %v", info, err)
	}
}

func TestOversizeTaskIndexIsBackedUpAndRecoverable(t *testing.T) {
	root := t.TempDir()
	path := storage.TasksIndexPath(root)
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	truncateErr := f.Truncate(maxIndexFileBytes + 1)
	closeErr := f.Close()
	if truncateErr != nil || closeErr != nil {
		t.Fatalf("test fixture: %v, %v", truncateErr, closeErr)
	}
	// 损坏备份场景应保留 items/ 现场，不误删详情文件。
	itemPath, err := storage.TaskItemPath(root, "preserved-detail")
	if err != nil {
		t.Fatal(err)
	}
	if err := storage.WritePrivateFile(itemPath, []byte(`{}`+"\n")); err != nil {
		t.Fatal(err)
	}

	m := NewManager(root, "", 1, Hooks{})
	if m.LoadError() != nil {
		t.Fatalf("expected oversize index to back up and recover, got %v", m.LoadError())
	}
	if !strings.Contains(m.CorruptBackupPath(), ".oversize-") {
		t.Fatalf("expected oversize backup path, got %q", m.CorruptBackupPath())
	}
	if info, err := os.Stat(m.CorruptBackupPath()); err != nil || info.Size() != maxIndexFileBytes+1 {
		t.Fatalf("backup did not preserve original file: %v, %v", info, err)
	}
	if _, err := os.Stat(itemPath); err != nil {
		t.Fatalf("corrupt backup should keep items directory intact: %v", err)
	}
	if _, err := m.Submit(SubmitRequest{Name: "recovered task"}); err != nil {
		t.Fatalf("manager remained locked after oversize backup: %v", err)
	}
}

func TestQueuedTaskKeepsExecutionSnapshotAcrossRestart(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "book.txt")
	if err := os.WriteFile(source, []byte("第一章 启程\n正文\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	recipe := libricore.DefaultRecipe()
	output := filepath.Join(root, "output")
	recipe.Output.Location = libricore.OutputLocation{Mode: libricore.OutputLocationCustom, Path: output}
	recipe.Output.Naming.Template = "original"
	versions, err := textio.CaptureSourceVersions([]string{source})
	if err != nil {
		t.Fatal(err)
	}
	initial := NewManager(root, "", 1, Hooks{})
	changed := filepath.Join(root, "changed.txt")
	if err := os.WriteFile(changed, []byte("初始文本\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	changedVersions, err := textio.CaptureSourceVersions([]string{changed})
	if err != nil {
		t.Fatal(err)
	}
	for _, req := range []SubmitRequest{
		{Kind: KindSingle, Name: "original", SourcePath: source, Recipe: recipe, Execution: &ExecutionSnapshot{Sources: versions}},
		{Kind: KindSingle, Name: "changed", SourcePath: changed, Recipe: recipe, Execution: &ExecutionSnapshot{Sources: changedVersions}},
	} {
		if _, err := initial.Submit(req); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(changed, []byte("修改后的文本长度不同\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	done := make(chan Summary, 2)
	restored := NewManager(root, "", 1, Hooks{
		ResolveRecipe: func(libricore.Recipe) (libricore.Recipe, []builtin.RuleDef, error) {
			return libricore.Recipe{}, nil, errors.New("live preset should not be consulted")
		},
		OnChanged: func(summary Summary) {
			if summary.Status.IsTerminal() {
				done <- summary
			}
		},
	})
	restored.Start()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	defer restored.Shutdown(ctx)

	for range 2 {
		select {
		case item := <-done:
			if item.Name == "original" {
				if item.Status != StatusCompleted || item.FileCount != 1 {
					t.Fatalf("frozen task did not complete: %+v", item)
				}
				detail, err := restored.Get(item.ID)
				if err != nil || len(detail.Files) != 1 || detail.Files[0].FileName != "original.txt" {
					t.Fatalf("frozen task detail mismatch: detail=%+v err=%v", detail, err)
				}
			}
			if item.Name == "changed" && (item.Status != StatusFailed || item.ErrorCode != string(libricore.CodeInputChanged)) {
				t.Fatalf("modified input was not rejected: %+v", item)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
}

func TestTaskIndexStreamingHandlesUTF8BOMAndCorruptInputs(t *testing.T) {
	t.Run("UTF-8 BOM and valid index", func(t *testing.T) {
		root := t.TempDir()
		path := storage.TasksIndexPath(root)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		raw := []byte("\xEF\xBB\xBF" + `[{"id":"legacy","status":"queued","name":"book"}]`)
		if err := os.WriteFile(path, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		m := NewManager(root, "", 1, Hooks{})
		items := m.List()
		if m.LoadError() != nil || len(items) != 1 || items[0].ID != "legacy" {
			t.Fatalf("index recovery failed: %v, %v", items, m.LoadError())
		}
	})

	for _, raw := range []string{"", "[", "[{}] [{}]"} {
		t.Run(fmt.Sprintf("invalid input %q", raw), func(t *testing.T) {
			root := t.TempDir()
			path := storage.TasksIndexPath(root)
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(raw), 0o600); err != nil {
				t.Fatal(err)
			}
			m := NewManager(root, "", 1, Hooks{})
			backup, err := os.ReadFile(m.CorruptBackupPath())
			if err != nil || string(backup) != raw || m.LoadError() != nil || len(m.List()) != 0 {
				t.Fatalf("could not preserve corrupt index: %q %v, load error %v", backup, err, m.LoadError())
			}
		})
	}
}
