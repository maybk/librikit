package session

import (
	"context"
	"maps"

	"librikit/internal/apperr"
	"librikit/libricore"
	"librikit/libricore/outline/builtin"
	"librikit/libricore/pipeline"
	"librikit/libricore/textio"
)

// PreviewClean 统计清洗命中与前后对比样本（不修改磁盘）。
func (m *Manager) PreviewClean(ctx context.Context, sessionID string, spec libricore.CleanSpec, fullScan bool) (Snapshot, error) {
	e, err := m.lookup(sessionID)
	if err != nil {
		return Snapshot{}, err
	}
	workCtx, seq, done := e.beginWork("clean", ctx, "output_preview")
	defer done()

	rep, err := e.pipe.PreviewClean(workCtx, spec, fullScan)
	if err != nil {
		return Snapshot{}, err
	}
	if workCtx.Err() != nil || !e.isLatestWork("clean", seq) {
		return Snapshot{}, libricore.WrapError(libricore.CodeCanceled, "clean preview superseded", workCtx.Err())
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	e.cleanReport = &rep
	e.revision++
	e.lastUsed = m.nowFn()
	return e.snapshotLocked(), nil
}

// PreviewPlan 运行第 1–7 步计算输出文件预览列表；规划遇阻断错误时记录 planError 而非破坏会话。
func (m *Manager) PreviewPlan(
	ctx context.Context,
	sessionID string,
	recipe libricore.Recipe,
	extraRules []builtin.RuleDef,
) (Snapshot, error) {
	e, err := m.lookup(sessionID)
	if err != nil {
		return Snapshot{}, err
	}
	workCtx, seq, done := e.beginWork("plan", ctx)
	defer done()
	e.mutMu.Lock()
	defer e.mutMu.Unlock()
	if workCtx.Err() != nil {
		return Snapshot{}, libricore.WrapError(libricore.CodeCanceled, "preview canceled", workCtx.Err())
	}

	e.mu.Lock()
	editsCopy := maps.Clone(e.edits)
	e.mu.Unlock()

	plan, planErr := e.pipe.PreviewPlan(workCtx, recipe, editsCopy, extraRules)
	e.mu.Lock()
	defer e.mu.Unlock()
	if workCtx.Err() != nil || !e.isLatestWork("plan", seq) {
		return Snapshot{}, libricore.WrapError(libricore.CodeCanceled, "plan preview superseded", workCtx.Err())
	}
	if planErr != nil {
		e.planPreview = nil
		e.planError = string(apperr.CodeOf(planErr))
	} else {
		e.planPreview = &plan
		e.planError = ""
	}
	e.revision++
	e.lastUsed = m.nowFn()
	return e.snapshotLocked(), planErr
}

// PreviewOutput 复用正式渲染器实时预览单个待输出文件的渲染结果（支持并发取消与 128 KB 截断保护）。
func (m *Manager) PreviewOutput(
	ctx context.Context,
	sessionID string,
	recipe libricore.Recipe,
	extraRules []builtin.RuleDef,
	fileIndex int,
	isTOC bool,
	maxBytes int,
) (pipeline.OutputPreviewResult, error) {
	e, err := m.lookup(sessionID)
	if err != nil {
		return pipeline.OutputPreviewResult{}, err
	}
	workCtx, seq, done := e.beginWork("output_preview", ctx)
	defer done()
	e.mutMu.Lock()
	defer e.mutMu.Unlock()
	if workCtx.Err() != nil {
		return pipeline.OutputPreviewResult{}, libricore.WrapError(libricore.CodeCanceled, "preview canceled", workCtx.Err())
	}

	e.mu.Lock()
	editsCopy := maps.Clone(e.edits)
	e.lastUsed = m.nowFn()
	pipe := e.pipe
	e.mu.Unlock()

	res, err := pipe.PreviewOutput(workCtx, recipe, editsCopy, extraRules, fileIndex, isTOC, maxBytes)
	if err != nil {
		return pipeline.OutputPreviewResult{}, err
	}
	if workCtx.Err() != nil || !e.isLatestWork("output_preview", seq) {
		return pipeline.OutputPreviewResult{}, libricore.WrapError(libricore.CodeCanceled, "output preview superseded", workCtx.Err())
	}
	return res, nil
}

// ReadRange 按需读取指定区间正文（单次上限 256 KB），供兼容调用方使用。
func (m *Manager) ReadRange(sessionID string, rng libricore.Range, maxBytes int) (string, bool, error) {
	e, err := m.lookup(sessionID)
	if err != nil {
		return "", false, err
	}
	if maxBytes <= 0 || maxBytes > maxReadRangeBytes {
		maxBytes = maxReadRangeBytes
	}
	e.mu.Lock()
	e.lastUsed = m.nowFn()
	pipe := e.pipe
	e.mu.Unlock()
	return pipe.ReadRange(rng, maxBytes)
}

// ReadWindow 按整行边界分页读取有界区间正文（默认 400 行、单次上限 256 KB），支持大章续读与远行跳转。
func (m *Manager) ReadWindow(
	sessionID string,
	rng libricore.Range,
	fromLine, maxLines, maxBytes int,
) (textio.WindowResult, error) {
	e, err := m.lookup(sessionID)
	if err != nil {
		return textio.WindowResult{}, err
	}
	e.mu.Lock()
	e.lastUsed = m.nowFn()
	pipe := e.pipe
	e.mu.Unlock()
	return pipe.ReadWindow(rng, fromLine, maxLines, maxBytes)
}
