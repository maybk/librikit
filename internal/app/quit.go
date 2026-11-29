package app

import (
	"context"
	"sync"
	"sync/atomic"
	"time"

	"librikit/internal/update"
)

const quitStopTimeout = 30 * time.Second

// shouldConfirmRunningTasksQuit 判断退出前是否需要弹出「有任务正在运行」确认框。
// 安装阶段任务已由更新流程自动暂停并落盘为 queued，应直接交由 updater.PrepareQuit 协调而非误弹任务确认框。
func shouldConfirmRunningTasksQuit(phase update.Phase, hasRunning bool) bool {
	return hasRunning && phase != update.PhaseInstalling
}

// quitGuard 将所有正常退出入口收口到异步停止流程；有运行中任务时先向用户确认。
type quitGuard struct {
	mu          sync.Mutex
	pending     bool
	ready       bool
	restarting  atomic.Bool
	hasRunning  func() bool
	confirmQuit func() bool
	stop        func(context.Context) error
	quit        func()
	onError     func(error)
}

// markRestarting 标记本次退出源自原地更新重启交接，跳过任务确认弹窗避免阻塞重启。
func (q *quitGuard) markRestarting() {
	if q == nil {
		return
	}
	q.restarting.Store(true)
}

func (q *quitGuard) shouldQuit() bool {
	q.mu.Lock()
	if q.ready {
		q.mu.Unlock()
		return true
	}
	if q.pending {
		q.mu.Unlock()
		return false
	}
	q.pending = true
	q.mu.Unlock()

	go q.stopAndQuit()
	return false
}

func (q *quitGuard) stopAndQuit() {
	if !q.restarting.Load() && q.hasRunning != nil && q.hasRunning() && q.confirmQuit != nil {
		if !q.confirmQuit() {
			q.mu.Lock()
			q.pending = false
			q.mu.Unlock()
			return
		}
	}

	// 不依赖 Wails 应用上下文，留足更新安装收口等待时间（30s），子服务关闭按独立子超时约束。
	ctx, cancel := context.WithTimeout(context.Background(), quitStopTimeout)
	err := q.stop(ctx)
	cancel()
	if err != nil {
		q.onError(err)
		q.mu.Lock()
		q.pending = false
		q.mu.Unlock()
		return
	}
	q.mu.Lock()
	q.pending = false
	q.ready = true
	q.mu.Unlock()
	q.quit()
}
