package session

import (
	"maps"
	"time"

	"librikit/internal/apperr"
	"librikit/libricore"
)

func (m *Manager) register(e *entry) {
	m.mu.Lock()
	evicted := m.collectExpiredLocked()
	for len(m.sessions) >= maxActiveSessions {
		if oldest := m.findOldestLocked(); oldest != nil {
			delete(m.sessions, oldest.id)
			evicted = append(evicted, oldest)
		} else {
			break
		}
	}
	m.sessions[e.id] = e
	m.mu.Unlock()

	closeEntries(evicted)
}

func (m *Manager) lookup(id string) (*entry, error) {
	m.mu.Lock()
	expired := m.collectExpiredLocked()
	e, ok := m.sessions[id]
	m.mu.Unlock()

	closeEntries(expired)
	if !ok {
		return nil, apperr.New(apperr.CodeNotFound, "preview session not found").WithParam("id", id)
	}
	return e, nil
}

func (m *Manager) collectExpiredLocked() []*entry {
	now := m.nowFn()
	var expired []*entry
	for id, e := range m.sessions {
		e.mu.Lock()
		idle := now.Sub(e.lastUsed)
		e.mu.Unlock()
		if idle > sessionIdleTTL {
			delete(m.sessions, id)
			expired = append(expired, e)
		}
	}
	return expired
}

func closeEntries(entries []*entry) {
	for _, e := range entries {
		e.cancelAllWork()
		_ = e.pipe.Close()
	}
}

func (m *Manager) findOldestLocked() *entry {
	var oldest *entry
	var oldestTime time.Time
	for _, e := range m.sessions {
		e.mu.Lock()
		lu := e.lastUsed
		e.mu.Unlock()
		if oldest == nil || lu.Before(oldestTime) {
			oldest = e
			oldestTime = lu
		}
	}
	return oldest
}

func (e *entry) snapshotLocked() Snapshot {
	return Snapshot{
		ID:           e.id,
		Revision:     e.revision,
		IsMerge:      e.isMerge,
		Source:       e.pipe.Source(),
		Stats:        e.pipe.Stats(),
		Outline:      e.pipe.Outline(),
		Diagnostics:  e.pipe.Diagnostics(),
		Edits:        maps.Clone(e.edits),
		ManualSplits: e.pipe.ManualSplits(),
		DroppedEdits: e.droppedEdits,
		Clean:        e.cleanReport,
		Plan:         e.planPreview,
		PlanError:    e.planError,
	}
}

// remapEditsByLine 按标题原始行号尽量保留用户编辑，无法对齐的计数并返回提示。
func remapEditsByLine(oldOut, newOut libricore.Outline, edits libricore.Dispositions) (libricore.Dispositions, int) {
	if len(edits) == 0 {
		return make(libricore.Dispositions), 0
	}
	byLine := make(map[int]libricore.NodeEdit, len(edits))
	unmapped := 0
	for _, n := range oldOut.Nodes {
		ed, ok := edits[n.ID]
		if !ok {
			continue
		}
		if n.Title.Line >= 0 {
			byLine[n.Title.Line] = ed
		} else {
			unmapped++
		}
	}
	next := make(libricore.Dispositions, len(byLine))
	matched := 0
	for _, n := range newOut.Nodes {
		if n.Title.Line >= 0 {
			if ed, ok := byLine[n.Title.Line]; ok {
				next[n.ID] = ed
				matched++
			}
		}
	}
	dropped := (len(byLine) - matched) + unmapped
	return next, dropped
}
