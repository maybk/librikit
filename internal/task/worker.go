package task

import (
	"context"
	"errors"
	"log/slog"
	"path/filepath"
	"slices"
	"time"

	"librikit/internal/apperr"
	"librikit/internal/storage"
	"librikit/libricore"
	"librikit/libricore/outline/builtin"
	"librikit/libricore/pipeline"
	"librikit/libricore/publish"
	"librikit/libricore/textio"
)

const (
	initialPersistRetryDelay = time.Second
	maxPersistRetryDelay     = 30 * time.Second
)

func nextPersistRetryDelay(current time.Duration) time.Duration {
	if current <= 0 {
		return initialPersistRetryDelay
	}
	return min(current*2, maxPersistRetryDelay)
}

func (m *Manager) dispatchLoop() {
	var retryDelay time.Duration
	for {
		m.mu.Lock()
		for !m.shutting && !m.pendingPersist && (m.paused || len(m.queue) == 0 || len(m.running) >= m.concurrency) {
			m.cond.Wait()
		}
		if m.shutting {
			m.mu.Unlock()
			return
		}
		if m.pendingPersist {
			m.mu.Unlock()
			if err := m.flushPendingDetails(); err != nil {
				retryDelay = nextPersistRetryDelay(retryDelay)
				m.waitForPersistence(retryDelay)
				continue
			}
			m.mu.Lock()
			if m.shutting {
				m.mu.Unlock()
				return
			}
			if len(m.pendingDetails) > 0 {
				m.mu.Unlock()
				retryDelay = nextPersistRetryDelay(retryDelay)
				m.waitForPersistence(retryDelay)
				continue
			}
			if err := m.persistIndexLocked(); err != nil {
				m.mu.Unlock()
				retryDelay = nextPersistRetryDelay(retryDelay)
				m.waitForPersistence(retryDelay)
				continue
			}
			retryDelay = 0
			var recovered []Summary
			for _, entry := range m.records {
				if entry.PersistenceWarning {
					entry.PersistenceWarning = false
					entry.Revision++
					recovered = append(recovered, entry.Summary)
				}
			}
			m.pendingPersist = false
			m.mu.Unlock()
			for _, item := range recovered {
				m.emitChanged(item)
			}
			continue
		}
		id := m.queue[0]
		m.queue = m.queue[1:]
		entry, ok := m.records[id]
		if !ok || entry.Status != StatusQueued {
			m.mu.Unlock()
			continue
		}

		next := *entry
		next.Status = StatusRunning
		next.Stage = string(pipeline.StageLoad)
		next.Progress = 0
		next.Revision++
		next.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
		m.records[id] = &next
		if err := m.persistIndexLocked(); err != nil {
			m.records[id] = entry
			m.queue = append([]string{id}, m.queue...)
			warn := !entry.PersistenceWarning
			if warn {
				entry.PersistenceWarning = true
				entry.Revision++
			}
			snap := entry.Summary
			m.mu.Unlock()
			if warn {
				m.emitChanged(snap)
				slog.Warn("cannot persist running task", "component", "task", "error", err)
			}
			retryDelay = nextPersistRetryDelay(retryDelay)
			m.waitForPersistence(retryDelay)
			continue
		}
		retryDelay = 0
		next.PersistenceWarning = false
		ctx, cancel := context.WithCancel(context.Background())
		m.running[id] = cancel
		snap := next.Summary
		m.mu.Unlock()

		m.emitChanged(snap)
		// 调度器本身仍由同一个 WaitGroup 跟踪，退出等待不会越过这次派发。
		m.wg.Go(func() { m.runWorker(ctx, snap) })
	}
}

func (m *Manager) waitForPersistence(delay time.Duration) {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
	case <-m.stop:
	}
}

func (m *Manager) loadWorkerDetail(id string) (storedDetail, error) {
	m.mu.Lock()
	if pending := m.pendingDetails[id]; pending != nil {
		cp := cloneDetail(*pending)
		m.mu.Unlock()
		return cp, nil
	}
	m.mu.Unlock()
	return readTaskDetail(m.rootDir, id)
}

func (m *Manager) runWorker(ctx context.Context, snap Summary) {
	detail, detailErr := m.loadWorkerDetail(snap.ID)
	recipe := detail.Recipe
	var (
		extraRules         []builtin.RuleDef
		runErr             = detailErr
		snapshotDirToClean string
	)

	if runErr == nil {
		if snap.BookID != "" {
			if detail.Execution != nil {
				extraRules = detail.Execution.Rules
				if isManagedSnapshotDir(m.rootDir, detail.Execution.BookSnapshotDir) {
					snapshotDirToClean = filepath.Clean(detail.Execution.BookSnapshotDir)
				}
			} else if m.hooks.ResolveRecipe != nil {
				recipe, extraRules, runErr = m.hooks.ResolveRecipe(recipe)
			}
			if runErr == nil && snapshotDirToClean == "" {
				if m.hooks.RefreshBookSnapshot != nil {
					dir, release, refErr := m.hooks.RefreshBookSnapshot(ctx, snap.BookID, recipe)
					if refErr != nil {
						runErr = refErr
					} else {
						if isManagedSnapshotDir(m.rootDir, dir) {
							snapshotDirToClean = filepath.Clean(dir)
							m.mu.Lock()
							m.runningSnapshots[snap.ID] = snapshotDirToClean
							m.mu.Unlock()
						} else {
							runErr = apperr.New(apperr.CodeTaskStorage, "refreshed book snapshot dir is outside managed storage")
						}
						if release != nil {
							release()
						}
					}
				} else {
					runErr = apperr.New(apperr.CodeNotFound, "book export snapshot is unavailable")
				}
			}
		} else if detail.Execution != nil {
			extraRules = detail.Execution.Rules
			runErr = textio.CheckSourceVersions(detail.Execution.Sources)
		} else if len(detail.Edits) > 0 || len(detail.ManualSplits) > 0 {
			runErr = libricore.NewError(libricore.CodePlanEditsUnmapped, "legacy task has edits without source anchors")
		} else if m.hooks.ResolveRecipe != nil {
			recipe, extraRules, runErr = m.hooks.ResolveRecipe(recipe)
		}
	}

	var (
		sess        *pipeline.Session
		needsReview bool
	)
	if runErr == nil && m.scratchDir != "" && m.rootDir != "" {
		if err := storage.EnsureTmpDir(m.rootDir, m.scratchDir); err != nil {
			runErr = apperr.Wrap(apperr.CodeTaskStorage, "prepare task scratch directory", err)
		}
	}
	if runErr == nil {
		switch {
		case snap.BookID != "":
			var chaptersInput pipeline.ChaptersInput
			chaptersInput, runErr = ReadBookSnapshot(snapshotDirToClean)
			if runErr == nil {
				chaptersInput.CacheDir = m.scratchDir
				sess, runErr = pipeline.InspectChapters(ctx, chaptersInput)
			}
		case snap.Kind == KindMerge:
			sess, runErr = pipeline.InspectMerge(ctx, pipeline.MergeInput{
				Name:     snap.Name,
				Files:    detail.MergeInputs,
				Options:  detail.MergeOpts,
				CacheDir: m.scratchDir,
			}, recipe.Recognition, extraRules)
		default:
			sess, runErr = pipeline.Inspect(ctx, pipeline.Input{
				Path:     detail.SourcePath,
				Encoding: detail.Encoding,
				CacheDir: m.scratchDir,
			}, recipe.Recognition, extraRules)
		}
	}

	var (
		resOutputDir   string
		lastEmit       time.Time
		lastPct        int
		finalDir       string
		totalSize      int64
		publishedFiles []publish.PublishedFile
	)
	if runErr == nil && sess != nil {
		defer func() { _ = sess.Close() }()
		if snap.BookID == "" && len(detail.ManualSplits) > 0 {
			if _, spErr := sess.ApplyManualSplits(detail.ManualSplits); spErr != nil {
				runErr = spErr
			}
		}
	}
	if runErr == nil && sess != nil && snap.BookID == "" && detail.Execution != nil {
		runErr = textio.CheckSourceVersions(detail.Execution.Sources)
		if runErr == nil && detail.Execution.OutlineKey != "" && pipeline.EditedOutlineKey(sess.Outline(), detail.Edits) != detail.Execution.OutlineKey {
			runErr = libricore.NewError(libricore.CodePlanEditsUnmapped, "queued chapter anchors no longer match the input")
		}
	}
	if runErr == nil && sess != nil {
		for _, d := range sess.Diagnostics() {
			if d.Code == libricore.DiagOutlineLowStructureScore {
				needsReview = true
				break
			}
		}
		pubRes, execErr := sess.Execute(ctx, recipe, detail.Edits, extraRules, func(ev pipeline.ProgressEvent) {
			if ev.Progress < lastPct {
				return
			}
			now := time.Now()
			if ev.Progress < 100 && !lastEmit.IsZero() && now.Sub(lastEmit) < progressThrottle {
				return
			}
			lastEmit = now
			lastPct = ev.Progress
			m.mu.Lock()
			if cur, ok := m.records[snap.ID]; ok && cur.Status == StatusRunning && cur.Attempt == snap.Attempt {
				cur.Stage = string(ev.Stage)
				cur.Progress = ev.Progress
			}
			m.mu.Unlock()
			if m.hooks.OnProgress != nil {
				m.hooks.OnProgress(ProgressEvent{
					TaskID:   snap.ID,
					Attempt:  snap.Attempt,
					Revision: snap.Revision,
					Stage:    string(ev.Stage),
					Progress: ev.Progress,
				})
			}
		})
		resOutputDir = pubRes.OutputDir
		publishedFiles = pubRes.Files
		totalSize = pubRes.TotalSize
		finalDir = pubRes.OutputDir
		runErr = execErr
	}

	if finalDir != "" && m.hooks.OnOutputDir != nil {
		m.hooks.OnOutputDir(finalDir)
	}

	// 先在锁外写回更新后的任务详情，避免磁盘 I/O 阻塞队列全局锁。
	isCanceledErr := errors.Is(runErr, context.Canceled) || errors.Is(runErr, &libricore.Error{Code: libricore.CodeCanceled})
	m.mu.Lock()
	prePaused := m.pausedTasks[snap.ID]
	m.mu.Unlock()

	var (
		preWrittenDetail *storedDetail
		detailWriteErr   error
	)
	if detailErr == nil {
		d := buildFinalDetail(detail, recipe, extraRules, publishedFiles, runErr, prePaused && isCanceledErr, snapshotDirToClean)
		preWrittenDetail = &d
		detailWriteErr = writeTaskDetail(m.rootDir, snap.ID, d)
	}

	m.mu.Lock()
	if cancel, ok := m.running[snap.ID]; ok {
		cancel()
		delete(m.running, snap.ID)
	}
	delete(m.runningSnapshots, snap.ID)
	wasPaused := m.pausedTasks[snap.ID]
	delete(m.pausedTasks, snap.ID)
	delete(m.userCancelled, snap.ID)

	entry, exists := m.records[snap.ID]
	var (
		finalSnap           Summary
		droppedIDs          []string
		shouldCleanSnapshot = snapshotDirToClean != ""
	)
	if exists {
		now := time.Now().UTC().Format(time.RFC3339)
		entry.Revision++
		entry.UpdatedAt = now
		if recipe.Output.Format != "" {
			entry.OutputFormat = string(recipe.Output.Format)
		}
		if recipe.Split.Mode != "" {
			entry.SplitMode = string(recipe.Split.Mode)
		}

		pausedReturn := wasPaused && isCanceledErr
		switch {
		case runErr == nil:
			entry.Status = StatusCompleted
			entry.Stage = string(pipeline.StageWrite)
			entry.Progress = 100
			entry.FinishedAt = now
			entry.NeedsReview = needsReview
			entry.OutputDir = resOutputDir
			entry.FileCount = len(publishedFiles)
			entry.TotalSize = totalSize
			entry.SnapshotDir = ""
		case pausedReturn:
			// 更新维护暂停中断的任务重新排回队头并落盘为 queued，保留活跃快照供重启或恢复后续跑。
			shouldCleanSnapshot = false
			entry.SnapshotDir = snapshotDirToClean
			entry.Status = StatusQueued
			entry.Stage = ""
			entry.Progress = 0
			entry.FinishedAt = ""
			entry.NeedsReview = false
			entry.OutputDir = ""
			entry.FileCount = 0
			entry.TotalSize = 0
			entry.ErrorCode = ""
			entry.ErrorDetail = ""
			m.queue = append([]string{snap.ID}, m.queue...)
		case isCanceledErr:
			entry.Status = StatusCancelled
			entry.FinishedAt = now
			entry.ErrorCode = string(libricore.CodeCanceled)
			entry.ErrorDetail = runErr.Error()
			entry.SnapshotDir = ""
		default:
			ae := apperr.From(runErr)
			entry.Status = StatusFailed
			entry.FinishedAt = now
			entry.ErrorCode = string(ae.Code)
			entry.ErrorDetail = ae.Error()
			entry.SnapshotDir = ""
		}

		if detailErr == nil {
			needPendingDetail := detailWriteErr != nil || pausedReturn != (prePaused && isCanceledErr)
			if needPendingDetail {
				finalDetail := buildFinalDetail(detail, recipe, extraRules, publishedFiles, runErr, pausedReturn, snapshotDirToClean)
				m.pendingDetails[snap.ID] = &finalDetail
				m.pendingPersist = true
				entry.PersistenceWarning = true
				if detailWriteErr != nil {
					slog.Warn("cannot persist task detail", "component", "task", "error", detailWriteErr)
				}
			} else if preWrittenDetail != nil {
				delete(m.pendingDetails, snap.ID)
			}
		}

		droppedIDs = m.trimFinishedLocked()
		if err := m.persistIndexLocked(); err != nil {
			m.pendingPersist = true
			entry.PersistenceWarning = true
			slog.Warn("cannot persist task index", "component", "task", "error", err)
		}
		finalSnap = entry.Summary
	}
	m.cond.Broadcast()
	m.mu.Unlock()

	deleteTaskDetails(m.rootDir, droppedIDs)
	if shouldCleanSnapshot {
		cleanupBookSnapshotDir(m.rootDir, snapshotDirToClean)
	}
	if exists {
		m.emitChanged(finalSnap)
	}
}

func buildFinalDetail(
	base storedDetail,
	recipe libricore.Recipe,
	extraRules []builtin.RuleDef,
	publishedFiles []publish.PublishedFile,
	runErr error,
	pausedReturn bool,
	snapshotDir string,
) storedDetail {
	next := cloneDetail(base)
	next.Recipe = recipe
	switch {
	case runErr == nil:
		next.Files = slices.Clone(publishedFiles)
		if next.Execution != nil && next.Execution.BookSnapshotDir != "" {
			execCopy := cloneExecution(next.Execution)
			execCopy.BookSnapshotDir = ""
			next.Execution = execCopy
		}
	case pausedReturn:
		next.Files = nil
		if snapshotDir != "" {
			var execCopy *ExecutionSnapshot
			if next.Execution != nil {
				execCopy = cloneExecution(next.Execution)
			} else {
				execCopy = &ExecutionSnapshot{Rules: slices.Clone(extraRules)}
			}
			execCopy.BookSnapshotDir = snapshotDir
			next.Execution = execCopy
		}
	default:
		if next.Execution != nil && next.Execution.BookSnapshotDir != "" {
			execCopy := cloneExecution(next.Execution)
			execCopy.BookSnapshotDir = ""
			next.Execution = execCopy
		}
	}
	return next
}

func (m *Manager) emitChanged(item Summary) {
	if m.hooks.OnChanged != nil {
		m.hooks.OnChanged(item)
	}
}

func cloneExecution(execution *ExecutionSnapshot) *ExecutionSnapshot {
	if execution == nil {
		return nil
	}
	cloned := *execution
	cloned.Rules = slices.Clone(execution.Rules)
	cloned.Sources = slices.Clone(execution.Sources)
	return &cloned
}
