package task

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"time"

	"librikit/internal/apperr"
	"librikit/libricore"
	"librikit/libricore/outline/builtin"
	"librikit/libricore/pipeline"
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
			if err := m.persistLocked(); err != nil {
				m.mu.Unlock()
				retryDelay = nextPersistRetryDelay(retryDelay)
				m.waitForPersistence(retryDelay)
				continue
			}
			retryDelay = 0
			var recovered []Record
			for _, rec := range m.records {
				if rec.PersistenceWarning {
					rec.PersistenceWarning = false
					rec.Revision++
					recovered = append(recovered, cloneRecord(*rec))
				}
			}
			m.pendingPersist = false
			m.mu.Unlock()
			for _, rec := range recovered {
				m.emitChanged(rec)
			}
			continue
		}
		id := m.queue[0]
		m.queue = m.queue[1:]
		rec, ok := m.records[id]
		if !ok || rec.Status != StatusQueued {
			m.mu.Unlock()
			continue
		}

		next := *rec
		next.Status = StatusRunning
		next.Stage = string(pipeline.StageLoad)
		next.Progress = 0
		next.Revision++
		next.UpdatedAt = time.Now().UTC().Format(time.RFC3339)
		m.records[id] = &next
		if err := m.persistLocked(); err != nil {
			m.records[id] = rec
			m.queue = append([]string{id}, m.queue...)
			warn := !rec.PersistenceWarning
			if warn {
				rec.PersistenceWarning = true
				rec.Revision++
			}
			snap := cloneRecord(*rec)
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
		snap := cloneRecord(next)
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

func (m *Manager) runWorker(ctx context.Context, snap Record) {
	recipe := snap.Recipe
	var extraRules []builtin.RuleDef
	var runErr error
	var snapshotDirToClean string

	if snap.BookID != "" {
		if snap.execution != nil {
			extraRules = snap.execution.Rules
			snapshotDirToClean = snap.execution.BookSnapshotDir
		} else if m.hooks.ResolveRecipe != nil {
			recipe, extraRules, runErr = m.hooks.ResolveRecipe(recipe)
		}
		if runErr == nil && snapshotDirToClean == "" {
			if m.hooks.RefreshBookSnapshot != nil {
				snapshotDirToClean, runErr = m.hooks.RefreshBookSnapshot(ctx, snap.BookID, recipe)
			} else {
				runErr = apperr.New(apperr.CodeNotFound, "book export snapshot is unavailable")
			}
		}
	} else if snap.execution != nil {
		extraRules = snap.execution.Rules
		runErr = textio.CheckSourceVersions(snap.execution.Sources)
	} else if len(snap.Edits) > 0 || len(snap.ManualSplits) > 0 {
		runErr = libricore.NewError(libricore.CodePlanEditsUnmapped, "legacy task has edits without source anchors")
	} else if m.hooks.ResolveRecipe != nil {
		recipe, extraRules, runErr = m.hooks.ResolveRecipe(recipe)
	}

	var (
		sess        *pipeline.Session
		needsReview bool
	)
	if runErr == nil {
		switch {
		case snap.BookID != "":
			var chaptersInput pipeline.ChaptersInput
			chaptersInput, runErr = ReadBookSnapshot(snapshotDirToClean)
			if runErr == nil {
				chaptersInput.CacheDir = m.cacheDir
				sess, runErr = pipeline.InspectChapters(ctx, chaptersInput)
			}
		case snap.Kind == KindMerge:
			sess, runErr = pipeline.InspectMerge(ctx, pipeline.MergeInput{
				Name:     snap.Name,
				Files:    snap.MergeInputs,
				Options:  snap.MergeOpts,
				CacheDir: m.cacheDir,
			}, recipe.Recognition, extraRules)
		default:
			sess, runErr = pipeline.Inspect(ctx, pipeline.Input{
				Path:     snap.SourcePath,
				Encoding: snap.Encoding,
				CacheDir: m.cacheDir,
			}, recipe.Recognition, extraRules)
		}
	}

	var (
		resOutputDir   string
		lastEmit       time.Time
		lastPct        int
		finalDir       string
		totalSize      int64
		publishedFiles = snap.Files
	)
	if runErr == nil && sess != nil {
		defer func() { _ = sess.Close() }()
		if snap.BookID == "" && len(snap.ManualSplits) > 0 {
			if _, spErr := sess.ApplyManualSplits(snap.ManualSplits); spErr != nil {
				runErr = spErr
			}
		}
	}
	if runErr == nil && sess != nil && snap.BookID == "" && snap.execution != nil {
		runErr = textio.CheckSourceVersions(snap.execution.Sources)
		if runErr == nil && snap.execution.OutlineKey != "" && pipeline.EditedOutlineKey(sess.Outline(), snap.Edits) != snap.execution.OutlineKey {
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
		pubRes, execErr := sess.Execute(ctx, recipe, snap.Edits, extraRules, func(ev pipeline.ProgressEvent) {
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

	m.mu.Lock()
	if cancel, ok := m.running[snap.ID]; ok {
		cancel()
		delete(m.running, snap.ID)
	}
	wasPaused := m.pausedTasks[snap.ID]
	delete(m.pausedTasks, snap.ID)
	delete(m.userCancelled, snap.ID)
	rec, exists := m.records[snap.ID]
	var finalSnap Record
	shouldCleanSnapshot := snapshotDirToClean != ""
	if exists {
		now := time.Now().UTC().Format(time.RFC3339)
		rec.Revision++
		rec.UpdatedAt = now
		isCanceledErr := errors.Is(runErr, context.Canceled) || errors.Is(runErr, &libricore.Error{Code: libricore.CodeCanceled})

		switch {
		case runErr == nil:
			rec.Status = StatusCompleted
			rec.Stage = string(pipeline.StageWrite)
			rec.Progress = 100
			rec.FinishedAt = now
			rec.NeedsReview = needsReview
			rec.OutputDir = resOutputDir
			rec.Files = publishedFiles
			rec.TotalSize = totalSize
		case wasPaused && isCanceledErr:
			// 更新维护暂停中断的任务重新排回队头并落盘为 queued，供重启或取消更新后自动续跑。
			shouldCleanSnapshot = false
			if snapshotDirToClean != "" {
				var execCopy *ExecutionSnapshot
				if rec.execution != nil {
					execCopy = cloneExecution(rec.execution)
				} else {
					execCopy = &ExecutionSnapshot{Rules: slices.Clone(extraRules)}
				}
				execCopy.BookSnapshotDir = snapshotDirToClean
				rec.execution = execCopy
			}
			rec.Status = StatusQueued
			rec.Stage = ""
			rec.Progress = 0
			rec.FinishedAt = ""
			rec.NeedsReview = false
			rec.OutputDir = ""
			rec.Files = nil
			rec.TotalSize = 0
			rec.ErrorCode = ""
			rec.ErrorDetail = ""
			m.queue = append([]string{snap.ID}, m.queue...)
		case isCanceledErr:
			rec.Status = StatusCancelled
			rec.FinishedAt = now
			rec.ErrorCode = string(libricore.CodeCanceled)
			rec.ErrorDetail = runErr.Error()
		default:
			ae := apperr.From(runErr)
			rec.Status = StatusFailed
			rec.FinishedAt = now
			rec.ErrorCode = string(ae.Code)
			rec.ErrorDetail = ae.Error()
		}
		if shouldCleanSnapshot && rec.execution != nil && rec.execution.BookSnapshotDir != "" {
			execCopy := cloneExecution(rec.execution)
			execCopy.BookSnapshotDir = ""
			rec.execution = execCopy
		}
		m.trimFinishedLocked()
		if err := m.persistLocked(); err != nil {
			m.pendingPersist = true
			rec.PersistenceWarning = true
			slog.Warn("cannot persist task result", "component", "task", "error", err)
		}
		finalSnap = cloneRecord(*rec)
	}
	m.cond.Broadcast()
	m.mu.Unlock()

	if shouldCleanSnapshot {
		cleanupBookSnapshotDir(snapshotDirToClean)
	}
	if exists {
		m.emitChanged(finalSnap)
	}
}

func (m *Manager) emitChanged(rec Record) {
	if m.hooks.OnChanged != nil {
		m.hooks.OnChanged(rec)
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

func cloneRecord(r Record) Record {
	r.MergeInputs = slices.Clone(r.MergeInputs)
	r.Edits = maps.Clone(r.Edits)
	r.ManualSplits = slices.Clone(r.ManualSplits)
	r.Files = slices.Clone(r.Files)
	return r
}
