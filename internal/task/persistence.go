package task

import (
	"bufio"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"io"
	"log/slog"
	"maps"
	"os"
	"slices"
	"strings"
	"time"

	"librikit/internal/apperr"
	"librikit/internal/storage"
)

type storedRecord struct {
	Record    `json:",inline"`
	Execution *ExecutionSnapshot `json:"execution,omitempty"`
}

func (m *Manager) loadAndRecoverLocked() error {
	path := storage.TasksPath(m.rootDir)
	list, err := readTaskHistory(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		_, syntaxError := errors.AsType[*jsontext.SyntacticError](err)
		_, semanticError := errors.AsType[*json.SemanticError](err)
		oversize := errors.Is(err, storage.ErrFileTooLarge)
		if !syntaxError && !semanticError && !errors.Is(err, io.ErrUnexpectedEOF) && !oversize {
			return apperr.Wrap(apperr.CodeTaskStorage, "read task history", err)
		}
		suffix := ".corrupt-"
		if oversize {
			suffix = ".oversize-"
		}
		backup := path + suffix + time.Now().Format("20060102-150405")
		if renameErr := storage.RenameWithRetry(path, backup); renameErr != nil {
			return apperr.Wrap(apperr.CodeTaskStorage, "back up unreadable task history", errors.Join(err, renameErr))
		}
		m.corruptPath = backup
		slog.Warn("unreadable tasks store backed up", "component", "task", "backup", backup, "error", err)
		return nil
	}

	now := time.Now().UTC().Format(time.RFC3339)
	dirty := false
	var orphanedSnapshots []string
	for _, item := range list {
		rec := item.Record
		rec.execution = item.Execution
		switch rec.Status {
		case StatusRunning:
			rec.Status = StatusFailed
			rec.ErrorCode = string(apperr.CodeTaskInterrupted)
			rec.ErrorDetail = "task interrupted by unexpected application exit"
			rec.Revision++
			rec.UpdatedAt = now
			rec.FinishedAt = now
			if rec.execution != nil && rec.execution.BookSnapshotDir != "" {
				orphanedSnapshots = append(orphanedSnapshots, rec.execution.BookSnapshotDir)
				execCopy := cloneExecution(rec.execution)
				execCopy.BookSnapshotDir = ""
				rec.execution = execCopy
			}
			dirty = true
		case StatusQueued:
			m.queue = append(m.queue, rec.ID)
		}
		m.records[rec.ID] = &rec
		m.order = append(m.order, rec.ID)
	}
	m.trimFinishedLocked()
	if dirty {
		if err := m.persistLocked(); err != nil {
			m.pendingPersist = true
			slog.Warn("cannot persist recovered task history", "component", "task", "error", err)
		}
	}
	for _, dir := range orphanedSnapshots {
		cleanupBookSnapshotDir(dir)
	}
	return nil
}

func readTaskHistory(path string) ([]storedRecord, error) {
	file, info, err := storage.OpenRegularFileNoFollow(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	if info.Size() > maxTasksFileBytes {
		return nil, storage.ErrFileTooLarge
	}
	limited := &io.LimitedReader{R: file, N: maxTasksFileBytes + 1}
	input := bufio.NewReader(limited)
	const utf8BOMLen = 3
	if prefix, err := input.Peek(utf8BOMLen); err == nil && len(storage.StripUTF8BOM(prefix)) == 0 {
		_, _ = input.Discard(utf8BOMLen)
	}
	var records []storedRecord
	err = json.UnmarshalRead(input, &records)
	if limited.N == 0 {
		return nil, storage.ErrFileTooLarge
	}
	return records, err
}

func (m *Manager) trimFinishedLocked() {
	finished := make([]string, 0)
	for _, id := range m.order {
		if rec, ok := m.records[id]; ok && rec.Status.IsTerminal() {
			finished = append(finished, id)
		}
	}
	excess := len(finished) - MaxFinishedHistory
	if excess <= 0 {
		return
	}
	toDrop := make(map[string]bool, excess)
	for i := range excess {
		toDrop[finished[i]] = true
		delete(m.records, finished[i])
	}
	m.order = slices.DeleteFunc(m.order, func(id string) bool { return toDrop[id] })
}

func (m *Manager) removeFromQueueLocked(id string) {
	m.queue = slices.DeleteFunc(m.queue, func(x string) bool { return x == id })
}

func (m *Manager) persistLocked() error {
	return m.persistWithinLimitLocked(maxTasksFileBytes)
}

// 提交保留额外空间供后续落盘产物列表及任务状态。
func (m *Manager) persistWithinLimitLocked(limit int) error {
	if m.loadErr != nil {
		return m.loadErr
	}
	if strings.TrimSpace(m.rootDir) == "" {
		return nil
	}
	path := storage.TasksPath(m.rootDir)
	if err := storage.WritePrivateFileFrom(path, func(w io.Writer) error {
		return m.encodeHistoryLocked(&boundedHistoryWriter{writer: w, remaining: limit})
	}); err != nil {
		if errors.Is(err, storage.ErrFileTooLarge) {
			return apperr.Wrap(apperr.CodeTaskStorage, "task history exceeds its storage limit", err)
		}
		return apperr.Wrap(apperr.CodeTaskStorage, "write task history", err)
	}
	return nil
}

func (m *Manager) encodeHistoryLocked(w io.Writer) error {
	encoder := jsontext.NewEncoder(w)
	if err := encoder.WriteToken(jsontext.BeginArray); err != nil {
		return err
	}
	for _, id := range m.order {
		if rec := m.records[id]; rec != nil {
			cloned := *rec
			cloned.PersistenceWarning = false
			if err := json.MarshalEncode(encoder, storedRecord{Record: cloned, Execution: cloned.execution}); err != nil {
				return err
			}
		}
	}
	return encoder.WriteToken(jsontext.EndArray)
}

type boundedHistoryWriter struct {
	writer    io.Writer
	remaining int
}

func (w *boundedHistoryWriter) Write(p []byte) (int, error) {
	if len(p) > w.remaining {
		return 0, storage.ErrFileTooLarge
	}
	n, err := w.writer.Write(p)
	w.remaining -= n
	return n, err
}

type queueState struct {
	records map[string]*Record
	order   []string
	queue   []string
}

// 调用方先复制待修改记录，失败时恢复整个队列及历史的索引。
func (m *Manager) copyStateLocked() queueState {
	return queueState{maps.Clone(m.records), slices.Clone(m.order), slices.Clone(m.queue)}
}

func (m *Manager) editRecordLocked(id string) *Record {
	cloned := *m.records[id]
	m.records[id] = &cloned
	return &cloned
}

func (m *Manager) commitStateLocked(before queueState) error {
	if err := m.persistLocked(); err != nil {
		m.records, m.order, m.queue = before.records, before.order, before.queue
		return err
	}
	return nil
}
