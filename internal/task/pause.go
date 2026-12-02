package task

import (
	"context"

	"librikit/internal/apperr"
)

// Pause 暂停新任务派发并安全中止当前运行中的 worker，待全部活跃 worker 退出后返回。
// 被暂停且尚未完成的任务将回插队列头部并持久化为 queued，供重启后或调用 Resume 自动继续执行。
func (m *Manager) Pause(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}

	m.mu.Lock()
	if m.shutting {
		m.mu.Unlock()
		return apperr.New(apperr.CodeBusy, "task manager is shutting down")
	}
	m.paused = true
	if m.pausedTasks == nil {
		m.pausedTasks = make(map[string]bool)
	}
	for id, cancel := range m.running {
		if !m.userCancelled[id] {
			m.pausedTasks[id] = true
		}
		cancel()
	}
	m.cond.Broadcast()
	m.mu.Unlock()

	stopWake := context.AfterFunc(ctx, func() {
		m.mu.Lock()
		m.cond.Broadcast()
		m.mu.Unlock()
	})
	defer stopWake()

	m.mu.Lock()
	for len(m.running) > 0 && ctx.Err() == nil && !m.shutting {
		m.cond.Wait()
	}
	if len(m.running) > 0 {
		m.paused = false
		clear(m.pausedTasks)
		m.cond.Broadcast()
		m.mu.Unlock()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return apperr.New(apperr.CodeBusy, "task manager is shutting down")
	}
	needFlush := m.pendingPersist || len(m.pendingDetails) > 0
	m.mu.Unlock()

	if needFlush {
		if err := m.flushPendingDetails(); err != nil {
			m.mu.Lock()
			m.paused = false
			m.cond.Broadcast()
			m.mu.Unlock()
			return err
		}
		m.mu.Lock()
		if m.pendingPersist {
			if err := m.persistIndexLocked(); err != nil {
				m.paused = false
				m.cond.Broadcast()
				m.mu.Unlock()
				return err
			}
			m.pendingPersist = false
		}
		m.mu.Unlock()
	}
	return nil
}

// Resume 解除更新维护暂停门禁，唤醒调度器继续执行排队中的任务。
func (m *Manager) Resume() {
	m.mu.Lock()
	if m.paused {
		m.paused = false
		clear(m.pausedTasks)
		m.cond.Broadcast()
	}
	m.mu.Unlock()
}
