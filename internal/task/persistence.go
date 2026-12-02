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
	"path/filepath"
	"slices"
	"strings"
	"time"

	"librikit/internal/apperr"
	"librikit/internal/storage"
)

const (
	maxSubmittedIndexBytes = 4 * 1024 * 1024
	maxIndexFileBytes      = 8 * 1024 * 1024
)

func (m *Manager) loadAndRecoverLocked() error {
	path := storage.TasksIndexPath(m.rootDir)
	list, err := readTaskIndex(path)
	if errors.Is(err, os.ErrNotExist) {
		cleanupOrphanDetails(m.rootDir, nil)
		return nil
	}
	if err != nil {
		_, syntaxError := errors.AsType[*jsontext.SyntacticError](err)
		_, semanticError := errors.AsType[*json.SemanticError](err)
		oversize := errors.Is(err, storage.ErrFileTooLarge)
		if !syntaxError && !semanticError && !errors.Is(err, io.ErrUnexpectedEOF) && !oversize {
			return apperr.Wrap(apperr.CodeTaskStorage, "read task index", err)
		}
		suffix := ".corrupt-"
		if oversize {
			suffix = ".oversize-"
		}
		backup := path + suffix + time.Now().Format("20060102-150405")
		if renameErr := storage.RenameWithRetry(path, backup); renameErr != nil {
			return apperr.Wrap(apperr.CodeTaskStorage, "back up unreadable task index", errors.Join(err, renameErr))
		}
		m.corruptPath = backup
		slog.Warn("unreadable tasks index backed up", "component", "task", "backup", backup, "error", err)
		// 发生损坏备份时保留 items/ 现场，不执行孤儿详情清扫。
		return nil
	}

	now := time.Now().UTC().Format(time.RFC3339)
	dirty := false
	var (
		orphanedSnapshots []string
		interruptedIDs    []string
	)
	for _, item := range list {
		if validateTaskID(item.ID) != nil {
			dirty = true
			continue
		}
		if _, dup := m.records[item.ID]; dup {
			dirty = true
			continue
		}
		if item.SnapshotDir != "" && !isManagedSnapshotDir(m.rootDir, item.SnapshotDir) {
			item.SnapshotDir = ""
			dirty = true
		}
		switch item.Status {
		case StatusRunning:
			item.Status = StatusFailed
			item.ErrorCode = string(apperr.CodeTaskInterrupted)
			item.ErrorDetail = "task interrupted by unexpected application exit"
			item.Revision++
			item.UpdatedAt = now
			item.FinishedAt = now
			if item.SnapshotDir != "" {
				orphanedSnapshots = append(orphanedSnapshots, item.SnapshotDir)
				item.SnapshotDir = ""
			}
			interruptedIDs = append(interruptedIDs, item.ID)
			dirty = true
		case StatusQueued:
			m.queue = append(m.queue, item.ID)
		}
		entry := item
		m.records[entry.ID] = &entry
		m.order = append(m.order, entry.ID)
	}
	dropped := m.trimFinishedLocked()
	if dirty || len(dropped) > 0 {
		if err := m.persistIndexLocked(); err != nil {
			m.pendingPersist = true
			slog.Warn("cannot persist recovered task index", "component", "task", "error", err)
		}
	}
	for _, id := range interruptedIDs {
		clearDetailBookSnapshot(m.rootDir, id)
	}
	for _, dir := range orphanedSnapshots {
		cleanupBookSnapshotDir(m.rootDir, dir)
	}
	knownIDs := make(map[string]struct{}, len(m.records))
	for id := range m.records {
		knownIDs[id] = struct{}{}
	}
	cleanupOrphanDetails(m.rootDir, knownIDs)
	return nil
}

func readTaskIndex(path string) ([]indexEntry, error) {
	file, info, err := storage.OpenRegularFileNoFollow(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	if info.Size() > maxIndexFileBytes {
		return nil, storage.ErrFileTooLarge
	}
	limited := &io.LimitedReader{R: file, N: maxIndexFileBytes + 1}
	input := bufio.NewReader(limited)
	const utf8BOMLen = 3
	if prefix, err := input.Peek(utf8BOMLen); err == nil && len(storage.StripUTF8BOM(prefix)) == 0 {
		_, _ = input.Discard(utf8BOMLen)
	}
	var entries []indexEntry
	err = json.UnmarshalRead(input, &entries)
	if limited.N == 0 {
		return nil, storage.ErrFileTooLarge
	}
	return entries, err
}

func (m *Manager) trimFinishedLocked() []string {
	finished := make([]string, 0)
	for _, id := range m.order {
		if entry, ok := m.records[id]; ok && entry.Status.IsTerminal() {
			finished = append(finished, id)
		}
	}
	excess := len(finished) - MaxFinishedHistory
	if excess <= 0 {
		return nil
	}
	dropped := make([]string, 0, excess)
	toDrop := make(map[string]bool, excess)
	for i := range excess {
		id := finished[i]
		toDrop[id] = true
		dropped = append(dropped, id)
		delete(m.records, id)
		delete(m.pendingDetails, id)
	}
	m.order = slices.DeleteFunc(m.order, func(id string) bool { return toDrop[id] })
	return dropped
}

func (m *Manager) removeFromQueueLocked(id string) {
	m.queue = slices.DeleteFunc(m.queue, func(x string) bool { return x == id })
}

func (m *Manager) persistIndexLocked() error {
	return m.persistIndexWithinLimitLocked(maxIndexFileBytes)
}

// persistIndexWithinLimitLocked 原子序列化轻量任务目录索引，提交时预留额外空间供后续状态变更落盘。
func (m *Manager) persistIndexWithinLimitLocked(limit int) error {
	if m.loadErr != nil {
		return m.loadErr
	}
	if strings.TrimSpace(m.rootDir) == "" {
		return nil
	}
	path := storage.TasksIndexPath(m.rootDir)
	if err := storage.EnsurePrivateDir(filepath.Dir(path)); err != nil {
		return apperr.Wrap(apperr.CodeTaskStorage, "prepare tasks directory", err)
	}
	if err := storage.WritePrivateFileFrom(path, func(w io.Writer) error {
		return m.encodeIndexLocked(&boundedHistoryWriter{writer: w, remaining: limit})
	}); err != nil {
		if errors.Is(err, storage.ErrFileTooLarge) {
			return apperr.Wrap(apperr.CodeTaskStorage, "task index exceeds its storage limit", err)
		}
		return apperr.Wrap(apperr.CodeTaskStorage, "write task index", err)
	}
	return nil
}

func (m *Manager) encodeIndexLocked(w io.Writer) error {
	encoder := jsontext.NewEncoder(w)
	if err := encoder.WriteToken(jsontext.BeginArray); err != nil {
		return err
	}
	for _, id := range m.order {
		if entry := m.records[id]; entry != nil {
			cloned := *entry
			cloned.PersistenceWarning = false
			if err := json.MarshalEncode(encoder, cloned); err != nil {
				return err
			}
		}
	}
	return encoder.WriteToken(jsontext.EndArray)
}

// flushPendingDetails 在锁外补写先前瞬时失败的任务详情，并在写盘成功后逐项摘除待重试缓存。
func (m *Manager) flushPendingDetails() error {
	type pendingItem struct {
		id     string
		ptr    *storedDetail
		detail storedDetail
	}
	m.mu.Lock()
	if len(m.pendingDetails) == 0 {
		m.mu.Unlock()
		return nil
	}
	batch := make([]pendingItem, 0, len(m.pendingDetails))
	for id, ptr := range m.pendingDetails {
		if ptr == nil {
			delete(m.pendingDetails, id)
			continue
		}
		if _, exists := m.records[id]; !exists {
			delete(m.pendingDetails, id)
			continue
		}
		batch = append(batch, pendingItem{id: id, ptr: ptr, detail: cloneDetail(*ptr)})
	}
	m.mu.Unlock()

	var firstErr error
	for _, item := range batch {
		if err := writeTaskDetail(m.rootDir, item.id, item.detail); err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		m.mu.Lock()
		_, stillExists := m.records[item.id]
		if m.pendingDetails[item.id] == item.ptr {
			delete(m.pendingDetails, item.id)
		}
		m.mu.Unlock()
		if !stillExists {
			deleteTaskDetail(m.rootDir, item.id)
		}
	}
	return firstErr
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
	records map[string]*indexEntry
	order   []string
	queue   []string
}

func (m *Manager) copyStateLocked() queueState {
	return queueState{maps.Clone(m.records), slices.Clone(m.order), slices.Clone(m.queue)}
}

func (m *Manager) editEntryLocked(id string) *indexEntry {
	cloned := *m.records[id]
	m.records[id] = &cloned
	return &cloned
}

func (m *Manager) commitStateLocked(before queueState) error {
	if err := m.persistIndexLocked(); err != nil {
		m.records, m.order, m.queue = before.records, before.order, before.queue
		return err
	}
	return nil
}
