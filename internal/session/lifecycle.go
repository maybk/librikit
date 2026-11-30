package session

import "time"

func (m *Manager) acquireEntry(bookID string) *bookCacheEntry {
	m.mu.Lock()
	evicted := m.collectExpiredLocked()
	now := m.nowFn()
	if e, ok := m.entries[bookID]; ok {
		e.mu.Lock()
		e.inUse++
		e.lastUsed = now
		e.mu.Unlock()
		m.scheduleSweepLocked()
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
	e := newBookCacheEntry(bookID, now)
	e.inUse = 1
	m.entries[bookID] = e
	m.scheduleSweepLocked()
	m.mu.Unlock()

	closeEntries(evicted)
	return e
}

func (m *Manager) releaseEntry(e *bookCacheEntry) {
	m.mu.Lock()
	now := m.nowFn()
	e.mu.Lock()
	if e.inUse > 0 {
		e.inUse--
	}
	e.lastUsed = now
	e.mu.Unlock()
	m.scheduleSweepLocked()
	m.mu.Unlock()
}

// SweepExpired 主动清理已超过空闲 TTL 的书籍计算缓存（主要用于测试与维护钩子）。
func (m *Manager) SweepExpired() int {
	m.mu.Lock()
	evicted := m.collectExpiredLocked()
	m.scheduleSweepLocked()
	m.mu.Unlock()
	closeEntries(evicted)
	return len(evicted)
}

func (m *Manager) onIdleSweep(gen uint64) {
	m.mu.Lock()
	if m.closed || m.sweepGen != gen {
		m.mu.Unlock()
		return
	}
	m.sweepTimer = nil
	m.sweepAt = time.Time{}
	evicted := m.collectExpiredLocked()
	m.scheduleSweepLocked()
	m.mu.Unlock()
	closeEntries(evicted)
}

func (m *Manager) effectiveIdleTTL() time.Duration {
	if m.idleTTL > 0 {
		return m.idleTTL
	}
	return sessionIdleTTL
}

// scheduleSweepLocked 仅在缓存非空时维护单个按需空闲回收定时器；清空后即停止，空闲零轮询。
func (m *Manager) scheduleSweepLocked() {
	ttl := m.effectiveIdleTTL()
	if m.closed || ttl <= 0 || len(m.entries) == 0 {
		m.stopSweepTimerLocked()
		return
	}
	now := m.nowFn()
	var earliest time.Time
	for _, e := range m.entries {
		e.mu.Lock()
		var exp time.Time
		if e.inUse > 0 {
			exp = now.Add(ttl)
		} else {
			exp = e.lastUsed.Add(ttl)
		}
		e.mu.Unlock()
		if earliest.IsZero() || exp.Before(earliest) {
			earliest = exp
		}
	}
	// 已有更早或同刻触发的定时器时直接复用，避免热点预览重复重置定时器。
	if m.sweepTimer != nil && !earliest.Before(m.sweepAt) {
		return
	}
	m.stopSweepTimerLocked()
	delay := max(earliest.Sub(now), time.Millisecond)
	gen := m.sweepGen
	m.sweepAt = now.Add(delay)
	m.sweepTimer = time.AfterFunc(delay, func() {
		m.onIdleSweep(gen)
	})
}

func (m *Manager) stopSweepTimerLocked() {
	if m.sweepTimer != nil {
		m.sweepTimer.Stop()
		m.sweepTimer = nil
	}
	m.sweepAt = time.Time{}
	m.sweepGen++
}

func (m *Manager) collectExpiredLocked() []*bookCacheEntry {
	now := m.nowFn()
	ttl := m.effectiveIdleTTL()
	var expired []*bookCacheEntry
	for id, e := range m.entries {
		e.mu.Lock()
		inUse := e.inUse
		idle := now.Sub(e.lastUsed)
		e.mu.Unlock()
		if inUse > 0 {
			continue
		}
		if idle >= ttl {
			delete(m.entries, id)
			expired = append(expired, e)
		}
	}
	return expired
}

func (m *Manager) findOldestLocked() *bookCacheEntry {
	var oldestIdle *bookCacheEntry
	var oldestIdleTime time.Time
	var oldestAny *bookCacheEntry
	var oldestAnyTime time.Time
	for _, e := range m.entries {
		e.mu.Lock()
		lu := e.lastUsed
		inUse := e.inUse
		e.mu.Unlock()
		if inUse == 0 && (oldestIdle == nil || lu.Before(oldestIdleTime)) {
			oldestIdle = e
			oldestIdleTime = lu
		}
		if oldestAny == nil || lu.Before(oldestAnyTime) {
			oldestAny = e
			oldestAnyTime = lu
		}
	}
	if oldestIdle != nil {
		return oldestIdle
	}
	return oldestAny
}

func closeEntries(entries []*bookCacheEntry) {
	for _, e := range entries {
		e.cancelAllWork(true)
		e.closePipe()
	}
}
