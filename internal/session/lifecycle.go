package session

import "time"

func (m *Manager) getOrCreate(bookID string) *bookCacheEntry {
	m.mu.Lock()
	evicted := m.collectExpiredLocked()
	if e, ok := m.entries[bookID]; ok {
		e.mu.Lock()
		e.lastUsed = m.nowFn()
		e.mu.Unlock()
		m.mu.Unlock()
		closeEntries(evicted)
		return e
	}
	for len(m.entries) >= maxActiveSessions {
		if oldest := m.findOldestLocked(); oldest != nil {
			delete(m.entries, oldest.bookID)
			evicted = append(evicted, oldest)
		} else {
			break
		}
	}
	e := newBookCacheEntry(bookID, m.nowFn())
	m.entries[bookID] = e
	m.mu.Unlock()

	closeEntries(evicted)
	return e
}

// SweepExpired 主动清理已超过空闲 TTL 的书籍计算缓存（主要用于测试与维护钩子）。
func (m *Manager) SweepExpired() int {
	m.mu.Lock()
	evicted := m.collectExpiredLocked()
	m.mu.Unlock()
	closeEntries(evicted)
	return len(evicted)
}

func (m *Manager) collectExpiredLocked() []*bookCacheEntry {
	now := m.nowFn()
	var expired []*bookCacheEntry
	for id, e := range m.entries {
		e.mu.Lock()
		idle := now.Sub(e.lastUsed)
		e.mu.Unlock()
		if idle > sessionIdleTTL {
			delete(m.entries, id)
			expired = append(expired, e)
		}
	}
	return expired
}

func (m *Manager) findOldestLocked() *bookCacheEntry {
	var oldest *bookCacheEntry
	var oldestTime time.Time
	for _, e := range m.entries {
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

func closeEntries(entries []*bookCacheEntry) {
	for _, e := range entries {
		e.cancelAllWork(true)
		e.closePipe()
	}
}
