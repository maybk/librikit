package session

import (
	"slices"
	"strings"

	"librikit/internal/apperr"
	"librikit/libricore"
	"librikit/libricore/outline"
)

// SetDispositions 批量设置节点处置（保留 / 排除 / 并入上一章 / 并入下一章）。
func (m *Manager) SetDispositions(sessionID string, updates map[string]libricore.Disposition) (Snapshot, error) {
	e, err := m.lookup(sessionID)
	if err != nil {
		return Snapshot{}, err
	}
	e.cancelDomains("plan", "output_preview")
	e.mutMu.Lock()
	defer e.mutMu.Unlock()

	e.mu.Lock()
	defer e.mu.Unlock()

	nodes := e.pipe.Outline().Nodes
	validIDs := make(map[string]bool, len(nodes))
	for _, node := range nodes {
		validIDs[node.ID] = true
	}
	for nodeID, disp := range updates {
		if !disp.Valid() || !validIDs[nodeID] {
			return Snapshot{}, apperr.New(apperr.CodeInvalidConfig, "invalid node disposition or missing node").WithParam("nodeId", nodeID)
		}
	}
	for nodeID, disp := range updates {
		ed := e.edits[nodeID]
		ed.Disposition = new(disp)
		e.edits[nodeID] = ed
	}
	e.planPreview = nil
	e.planError = ""
	e.droppedEdits = 0
	e.revision++
	e.lastUsed = m.nowFn()
	return e.snapshotLocked(), nil
}

// EditNode 更新单个节点的展示标题与/或层级覆写。
func (m *Manager) EditNode(sessionID, nodeID string, title *string, level *libricore.Level) (Snapshot, error) {
	e, err := m.lookup(sessionID)
	if err != nil {
		return Snapshot{}, err
	}
	e.cancelDomains("plan", "output_preview")
	e.mutMu.Lock()
	defer e.mutMu.Unlock()

	e.mu.Lock()
	defer e.mu.Unlock()

	if !slices.ContainsFunc(e.pipe.Outline().Nodes, func(n libricore.Node) bool { return n.ID == nodeID }) {
		return Snapshot{}, apperr.New(apperr.CodeNotFound, "chapter not found").WithParam("nodeId", nodeID)
	}
	if title == nil && level == nil {
		return e.snapshotLocked(), nil
	}
	if level != nil && !level.Valid() {
		return Snapshot{}, apperr.New(apperr.CodeInvalidConfig, "invalid chapter level")
	}
	ed := e.edits[nodeID]
	if title != nil {
		ed.TitleOverride = new(strings.TrimSpace(*title))
	}
	if level != nil {
		ed.LevelOverride = new(*level)
	}
	e.edits[nodeID] = ed
	e.planPreview = nil
	e.planError = ""
	e.revision++
	e.lastUsed = m.nowFn()
	return e.snapshotLocked(), nil
}

// AddManualSplit 在指定 0-based 行号处添加手工章节切分点，实时投影新目录并保留已有节点编辑。
func (m *Manager) AddManualSplit(sessionID string, line int, title string, level libricore.Level) (Snapshot, error) {
	e, err := m.lookup(sessionID)
	if err != nil {
		return Snapshot{}, err
	}
	e.cancelDomains("plan", "output_preview")

	e.mutMu.Lock()
	defer e.mutMu.Unlock()

	if _, err := outline.ValidateManualSplitLine(e.pipe.Outline(), line); err != nil {
		return Snapshot{}, err
	}
	existing := e.pipe.ManualSplits()
	if len(existing) >= outline.MaxManualSplits {
		return Snapshot{}, apperr.New(apperr.CodeInvalidConfig, "manual split limit exceeded")
	}

	if !level.Valid() {
		level = libricore.LevelChapter
	}
	next := make([]libricore.ManualSplit, len(existing)+1)
	copy(next, existing)
	next[len(existing)] = libricore.ManualSplit{
		Line:  line,
		Title: strings.TrimSpace(title),
		Level: level,
	}
	slices.SortFunc(next, func(a, b libricore.ManualSplit) int { return a.Line - b.Line })

	if _, err := e.pipe.ApplyManualSplits(next); err != nil {
		return Snapshot{}, err
	}

	e.mu.Lock()
	defer e.mu.Unlock()
	e.droppedEdits = 0
	e.planPreview = nil
	e.planError = ""
	e.revision++
	e.lastUsed = m.nowFn()
	return e.snapshotLocked(), nil
}

// RemoveManualSplit 撤销指定 0-based 行号处的手工章节切分点，并清理该节点附带的孤立编辑。
func (m *Manager) RemoveManualSplit(sessionID string, line int) (Snapshot, error) {
	e, err := m.lookup(sessionID)
	if err != nil {
		return Snapshot{}, err
	}
	e.cancelDomains("plan", "output_preview")

	e.mutMu.Lock()
	defer e.mutMu.Unlock()

	existing := e.pipe.ManualSplits()
	next := make([]libricore.ManualSplit, 0, len(existing))
	found := false
	for _, sp := range existing {
		if sp.Line == line {
			found = true
			continue
		}
		next = append(next, sp)
	}
	if !found {
		return Snapshot{}, apperr.New(apperr.CodeNotFound, "manual split not found")
	}

	if _, err := e.pipe.ApplyManualSplits(next); err != nil {
		return Snapshot{}, err
	}

	e.mu.Lock()
	defer e.mu.Unlock()
	delete(e.edits, outline.ManualSplitNodeID(line))
	e.droppedEdits = 0
	e.planPreview = nil
	e.planError = ""
	e.revision++
	e.lastUsed = m.nowFn()
	return e.snapshotLocked(), nil
}
