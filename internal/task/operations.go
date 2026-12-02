package task

import (
	"path/filepath"
	"slices"
	"time"
	"uuid"

	"librikit/internal/apperr"
	"librikit/libricore/textio"
)

// Submit 提交单个任务到队列（先写详情再更新索引，最后通知事件）。
func (m *Manager) Submit(req SubmitRequest) (Summary, error) {
	items, err := m.SubmitMany([]SubmitRequest{req})
	if err != nil {
		return Summary{}, err
	}
	return items[0], nil
}

// SubmitMany 批量提交任务（如批量页共享同一 BatchID）；容量不足或写盘失败时原子拒绝并清理孤儿详情。
func (m *Manager) SubmitMany(reqs []SubmitRequest) ([]Summary, error) {
	if len(reqs) == 0 {
		return nil, apperr.New(apperr.CodeInvalidConfig, "no tasks to submit")
	}
	reqs, err := m.prepareSubmitRequests(reqs)
	if err != nil {
		return nil, err
	}

	m.mu.Lock()
	if checkErr := m.canAcceptSubmitLocked(len(reqs)); checkErr != nil {
		m.mu.Unlock()
		return nil, checkErr
	}
	m.mu.Unlock()

	now := time.Now().UTC().Format(time.RFC3339)
	entries := make([]*indexEntry, 0, len(reqs))
	writtenIDs := make([]string, 0, len(reqs))
	for _, req := range reqs {
		id := uuid.NewV7().String()
		detail := detailFromRequest(req)
		if err := writeTaskDetail(m.rootDir, id, detail); err != nil {
			deleteTaskDetails(m.rootDir, writtenIDs)
			return nil, err
		}
		writtenIDs = append(writtenIDs, id)
		var snapshotDir string
		if detail.Execution != nil && isManagedSnapshotDir(m.rootDir, detail.Execution.BookSnapshotDir) {
			snapshotDir = filepath.Clean(detail.Execution.BookSnapshotDir)
		}
		entries = append(entries, &indexEntry{
			Summary:     summaryFromRequest(id, req, now),
			SnapshotDir: snapshotDir,
		})
	}

	m.mu.Lock()
	if checkErr := m.canAcceptSubmitLocked(len(entries)); checkErr != nil {
		m.mu.Unlock()
		deleteTaskDetails(m.rootDir, writtenIDs)
		return nil, checkErr
	}
	created := make([]Summary, 0, len(entries))
	for _, entry := range entries {
		m.records[entry.ID] = entry
		m.order = append(m.order, entry.ID)
		m.queue = append(m.queue, entry.ID)
		created = append(created, entry.Summary)
	}
	if err := m.persistIndexWithinLimitLocked(maxSubmittedIndexBytes); err != nil {
		for _, entry := range entries {
			delete(m.records, entry.ID)
		}
		m.order = m.order[:len(m.order)-len(entries)]
		m.queue = m.queue[:len(m.queue)-len(entries)]
		m.mu.Unlock()
		deleteTaskDetails(m.rootDir, writtenIDs)
		return nil, err
	}
	m.cond.Broadcast()
	m.mu.Unlock()

	for _, item := range created {
		m.emitChanged(item)
	}
	return created, nil
}

func (m *Manager) prepareSubmitRequests(reqs []SubmitRequest) ([]SubmitRequest, error) {
	reqs = slices.Clone(reqs)
	for i := range reqs {
		req := &reqs[i]
		if req.Execution != nil || len(req.ManualSplits) == 0 {
			continue
		}
		paths := []string{req.SourcePath}
		if req.Kind == KindMerge {
			paths = make([]string, 0, len(req.MergeInputs))
			for _, file := range req.MergeInputs {
				paths = append(paths, file.Path)
			}
		}
		sources, err := textio.CaptureSourceVersions(paths)
		if err != nil {
			return nil, err
		}
		snapshot := &ExecutionSnapshot{Sources: sources}
		if m.hooks.ResolveRecipe != nil {
			req.Recipe, snapshot.Rules, err = m.hooks.ResolveRecipe(req.Recipe)
			if err != nil {
				return nil, err
			}
		}
		req.Execution = snapshot
	}
	return reqs, nil
}

func (m *Manager) canAcceptSubmitLocked(count int) error {
	if m.loadErr != nil {
		return m.loadErr
	}
	if m.shutting {
		return apperr.New(apperr.CodeBusy, "task manager is shutting down")
	}
	if m.paused {
		return apperr.New(apperr.CodeBusy, "task manager is paused for update")
	}
	if len(m.queue)+len(m.running)+count > MaxQueueCapacity {
		return apperr.New(apperr.CodeTaskQueueFull, "task queue capacity limit reached")
	}
	return nil
}

// Cancel 取消排队中或运行中的任务。
func (m *Manager) Cancel(id string) (Summary, error) {
	if err := validateTaskID(id); err != nil {
		return Summary{}, err
	}
	m.mu.Lock()
	entry, ok := m.records[id]
	if !ok {
		m.mu.Unlock()
		return Summary{}, apperr.New(apperr.CodeNotFound, "task not found").WithParam("id", id)
	}
	if entry.Status == StatusQueued {
		before := m.copyStateLocked()
		entry = m.editEntryLocked(id)
		snapshotToClean := entry.SnapshotDir
		entry.SnapshotDir = ""
		m.removeFromQueueLocked(id)
		now := time.Now().UTC().Format(time.RFC3339)
		entry.Status = StatusCancelled
		entry.Revision++
		entry.UpdatedAt = now
		entry.FinishedAt = now
		dropped := m.trimFinishedLocked()
		if err := m.commitStateLocked(before); err != nil {
			m.mu.Unlock()
			return Summary{}, err
		}
		snap := entry.Summary
		m.mu.Unlock()
		deleteTaskDetails(m.rootDir, dropped)
		if snapshotToClean != "" {
			if !slices.Contains(dropped, id) {
				clearDetailBookSnapshot(m.rootDir, id)
			}
			cleanupBookSnapshotDir(m.rootDir, snapshotToClean)
		}
		m.emitChanged(snap)
		return snap, nil
	}
	if cancel, isRunning := m.running[id]; isRunning {
		m.userCancelled[id] = true
		delete(m.pausedTasks, id)
		cancel()
		snap := entry.Summary
		m.mu.Unlock()
		return snap, nil
	}
	snap := entry.Summary
	m.mu.Unlock()
	return snap, nil
}

// Retry 将失败或取消的任务重新排队（attempt + 1，revision + 1）；详情不可读时拒绝重试。
func (m *Manager) Retry(id string) (Summary, error) {
	if err := validateTaskID(id); err != nil {
		return Summary{}, err
	}
	m.mu.Lock()
	if checkErr := m.canAcceptSubmitLocked(1); checkErr != nil {
		m.mu.Unlock()
		return Summary{}, checkErr
	}
	entry, ok := m.records[id]
	if !ok {
		m.mu.Unlock()
		return Summary{}, apperr.New(apperr.CodeNotFound, "task not found").WithParam("id", id)
	}
	if entry.Status != StatusFailed && entry.Status != StatusCancelled {
		snap := entry.Summary
		m.mu.Unlock()
		return snap, nil
	}
	expectedRev := entry.Revision
	var pendingCopy *storedDetail
	if pending := m.pendingDetails[id]; pending != nil {
		cp := cloneDetail(*pending)
		pendingCopy = &cp
	}
	m.mu.Unlock()

	var detail storedDetail
	if pendingCopy != nil {
		detail = *pendingCopy
	} else {
		var err error
		detail, err = readTaskDetail(m.rootDir, id)
		if err != nil {
			return Summary{}, err
		}
	}
	needDetailWrite := pendingCopy != nil || len(detail.Files) > 0 || (detail.Execution != nil && detail.Execution.BookSnapshotDir != "")
	detail.Files = nil
	if detail.Execution != nil && detail.Execution.BookSnapshotDir != "" {
		execCopy := cloneExecution(detail.Execution)
		execCopy.BookSnapshotDir = ""
		detail.Execution = execCopy
	}
	if needDetailWrite {
		if err := writeTaskDetail(m.rootDir, id, detail); err != nil {
			return Summary{}, err
		}
	}

	m.mu.Lock()
	if checkErr := m.canAcceptSubmitLocked(1); checkErr != nil {
		m.mu.Unlock()
		return Summary{}, checkErr
	}
	cur, ok := m.records[id]
	if !ok {
		m.mu.Unlock()
		if needDetailWrite {
			deleteTaskDetail(m.rootDir, id)
		}
		return Summary{}, apperr.New(apperr.CodeNotFound, "task not found").WithParam("id", id)
	}
	if (cur.Status != StatusFailed && cur.Status != StatusCancelled) || cur.Revision != expectedRev {
		snap := cur.Summary
		m.mu.Unlock()
		return snap, nil
	}
	before := m.copyStateLocked()
	cur = m.editEntryLocked(id)
	now := time.Now().UTC().Format(time.RFC3339)
	cur.Status = StatusQueued
	cur.Stage = ""
	cur.Progress = 0
	cur.Attempt++
	cur.Revision++
	cur.ErrorCode = ""
	cur.ErrorDetail = ""
	cur.NeedsReview = false
	cur.OutputDir = ""
	cur.FileCount = 0
	cur.TotalSize = 0
	cur.FinishedAt = ""
	cur.UpdatedAt = now
	cur.SnapshotDir = ""
	m.queue = append(m.queue, id)
	if err := m.commitStateLocked(before); err != nil {
		m.mu.Unlock()
		return Summary{}, err
	}
	delete(m.pendingDetails, id)
	m.cond.Broadcast()
	snap := cur.Summary
	m.mu.Unlock()
	m.emitChanged(snap)
	return snap, nil
}

// Delete 删除终态任务记录与详情文件（绝不删除已导出的磁盘文件）。
func (m *Manager) Delete(id string) error {
	if err := validateTaskID(id); err != nil {
		return err
	}
	m.mu.Lock()
	entry, ok := m.records[id]
	if !ok {
		m.mu.Unlock()
		return nil
	}
	if !entry.Status.IsTerminal() {
		m.mu.Unlock()
		return apperr.New(apperr.CodeBusy, "cannot delete active task")
	}
	before := m.copyStateLocked()
	delete(m.records, id)
	m.order = slices.DeleteFunc(m.order, func(x string) bool { return x == id })
	if err := m.commitStateLocked(before); err != nil {
		m.mu.Unlock()
		return err
	}
	delete(m.pendingDetails, id)
	m.mu.Unlock()
	deleteTaskDetail(m.rootDir, id)
	return nil
}

// ClearFinished 清除全部终态任务记录与详情文件（保留 queued / running 任务，不删输出文件）。
func (m *Manager) ClearFinished() (int, error) {
	m.mu.Lock()
	before := m.copyStateLocked()
	removedIDs := make([]string, 0)
	nextOrder := make([]string, 0, len(m.order))
	for _, id := range m.order {
		entry, ok := m.records[id]
		if !ok {
			continue
		}
		if entry.Status.IsTerminal() {
			delete(m.records, id)
			removedIDs = append(removedIDs, id)
			continue
		}
		nextOrder = append(nextOrder, id)
	}
	m.order = nextOrder
	if len(removedIDs) > 0 || m.loadErr != nil {
		if err := m.commitStateLocked(before); err != nil {
			m.mu.Unlock()
			return 0, err
		}
	}
	for _, id := range removedIDs {
		delete(m.pendingDetails, id)
	}
	m.mu.Unlock()
	deleteTaskDetails(m.rootDir, removedIDs)
	return len(removedIDs), nil
}
