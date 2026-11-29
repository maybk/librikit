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

func TestSubmitRejectsUnwritableHistory(t *testing.T) {
	root := t.TempDir()
	m := NewManager(root, 1, Hooks{})
	if err := os.Mkdir(storage.TasksPath(root), 0o700); err != nil {
		t.Fatal(err)
	}
	if _, err := m.Submit(SubmitRequest{Name: "book"}); err == nil || len(m.List()) != 0 {
		t.Fatalf("unpersisted tasks were accepted: %v", err)
	}
}

func TestSubmitReservesSpaceForOutputHistory(t *testing.T) {
	root := t.TempDir()
	m := NewManager(root, 1, Hooks{})
	if _, err := m.Submit(SubmitRequest{Name: "existing task"}); err != nil {
		t.Fatal(err)
	}
	reqs := make([]SubmitRequest, 256)
	name := strings.Repeat("a", maxSubmittedTasksBytes/len(reqs)+1)
	for i := range reqs {
		reqs[i].Name = name
	}
	if _, err := m.SubmitMany(reqs); err == nil {
		t.Fatal("accepted more task data than startup can read")
	}
	if restored := NewManager(root, 1, Hooks{}).List(); len(restored) != 1 || restored[0].Name != "existing task" {
		t.Fatalf("previous queue was not preserved, recovered %d entries", len(restored))
	}
	if files, err := os.ReadDir(root); err != nil || len(files) != 1 {
		t.Fatalf("failed write left temporary data: %v, %v", files, err)
	}
}

func TestUnreadableTaskStoreIsNotOverwritten(t *testing.T) {
	root := t.TempDir()
	path := storage.TasksPath(root)
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	m := NewManager(root, 1, Hooks{})
	if m.LoadError() == nil {
		t.Fatal("expected load error for non-regular task store path")
	}
	if _, err := m.Submit(SubmitRequest{Name: "new task"}); err == nil {
		t.Fatal("unreadable history was treated as empty")
	}
	info, err := os.Stat(path)
	if err != nil || !info.IsDir() {
		t.Fatalf("unreadable path was modified: %v, %v", info, err)
	}
}

func TestOversizeTaskStoreIsBackedUpAndRecoverable(t *testing.T) {
	root := t.TempDir()
	path := storage.TasksPath(root)
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	truncateErr := f.Truncate(maxTasksFileBytes + 1)
	closeErr := f.Close()
	if truncateErr != nil || closeErr != nil {
		t.Fatalf("test fixture: %v, %v", truncateErr, closeErr)
	}
	m := NewManager(root, 1, Hooks{})
	if m.LoadError() != nil {
		t.Fatalf("expected oversize history to back up and recover, got %v", m.LoadError())
	}
	if !strings.Contains(m.CorruptBackupPath(), ".oversize-") {
		t.Fatalf("expected oversize backup path, got %q", m.CorruptBackupPath())
	}
	if info, err := os.Stat(m.CorruptBackupPath()); err != nil || info.Size() != maxTasksFileBytes+1 {
		t.Fatalf("backup did not preserve original file: %v, %v", info, err)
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
	initial := NewManager(root, 1, Hooks{})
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

	done := make(chan Record, 2)
	restored := NewManager(root, 1, Hooks{
		ResolveRecipe: func(libricore.Recipe) (libricore.Recipe, []builtin.RuleDef, error) {
			return libricore.Recipe{}, nil, errors.New("live preset should not be consulted")
		},
		OnChanged: func(record Record) {
			if record.Status.IsTerminal() {
				done <- record
			}
		},
	})
	restored.Start()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	defer restored.Shutdown(ctx)

	for range 2 {
		select {
		case rec := <-done:
			if rec.Name == "original" && (rec.Status != StatusCompleted || len(rec.Files) != 1 || rec.Files[0].FileName != "original.txt") {
				t.Fatalf("frozen task did not complete: %+v", rec)
			}
			if rec.Name == "changed" && (rec.Status != StatusFailed || rec.ErrorCode != string(libricore.CodeInputChanged)) {
				t.Fatalf("modified input was not rejected: %+v", rec)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
}

func TestTaskHistoryStreamingPreservesLegacyFiles(t *testing.T) {
	t.Run("UTF-8 BOM and legacy array", func(t *testing.T) {
		root := t.TempDir()
		path := storage.TasksPath(root)
		raw := []byte("\xEF\xBB\xBF" + `[{"id":"legacy","status":"queued","name":"book"}]`)
		if err := os.WriteFile(path, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		m := NewManager(root, 1, Hooks{})
		records := m.List()
		if m.LoadError() != nil || len(records) != 1 || records[0].ID != "legacy" {
			t.Fatalf("legacy history: %v, %v", records, m.LoadError())
		}
	})

	for _, raw := range []string{"", "[", "[{}] [{}]"} {
		t.Run(fmt.Sprintf("invalid input %q", raw), func(t *testing.T) {
			root := t.TempDir()
			if err := os.WriteFile(storage.TasksPath(root), []byte(raw), 0o600); err != nil {
				t.Fatal(err)
			}
			m := NewManager(root, 1, Hooks{})
			backup, err := os.ReadFile(m.CorruptBackupPath())
			if err != nil || string(backup) != raw || m.LoadError() != nil || len(m.List()) != 0 {
				t.Fatalf("could not preserve corrupt history: %q %v, load error %v", backup, err, m.LoadError())
			}
		})
	}
}
