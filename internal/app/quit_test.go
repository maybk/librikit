package app

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"librikit/internal/apperr"
	"librikit/internal/update"
)

func TestQuitGuardWaitsWithoutBlockingOrRepeatingStop(t *testing.T) {
	started := make(chan context.Context, 1)
	release := make(chan struct{})
	defer close(release)
	quitted := make(chan bool, 1)
	var calls atomic.Int32
	q := &quitGuard{}
	q.stop = func(ctx context.Context) error {
		calls.Add(1)
		started <- ctx
		select {
		case <-release:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	q.quit = func() { quitted <- q.shouldQuit() }
	q.onError = func(err error) { t.Errorf("unexpected stop error: %v", err) }
	request := make(chan bool, 1)
	go func() { request <- q.shouldQuit() }()
	if waitQuitResult(t, request) {
		t.Fatal("native quit was allowed before task cleanup")
	}
	ctx := waitQuitResult(t, started)
	deadline, ok := ctx.Deadline()
	remaining := time.Until(deadline)
	if !ok || remaining <= 20*time.Second || remaining > quitStopTimeout {
		t.Fatalf("quit cleanup must have an independent ~%s context, got remaining=%s", quitStopTimeout, remaining)
	}
	var requests sync.WaitGroup
	for range 32 {
		requests.Go(func() {
			if q.shouldQuit() {
				t.Error("concurrent quit bypassed pending cleanup")
			}
		})
	}
	requests.Wait()
	if calls.Load() != 1 {
		t.Fatalf("stop called %d times", calls.Load())
	}
	select {
	case <-quitted:
		t.Fatal("quit ran while cleanup was still blocked")
	default:
	}
	release <- struct{}{}
	if !waitQuitResult(t, quitted) {
		t.Fatal("completed cleanup did not allow the reentrant native quit")
	}
	if !q.shouldQuit() || calls.Load() != 1 || ctx.Err() != context.Canceled {
		t.Fatal("completed quit repeated cleanup or retained its context")
	}
}

func TestQuitGuardPreservesApplicationOnFailureAndAllowsRetry(t *testing.T) {
	for _, cause := range []error{errors.New("isolated cleanup failure"), apperr.New(apperr.CodeBusy, "busy"), context.DeadlineExceeded} {
		t.Run(cause.Error(), func(t *testing.T) {
			var calls atomic.Int32
			failures := make(chan error, 2)
			quitted := make(chan bool, 1)
			q := &quitGuard{
				stop: func(context.Context) error {
					if calls.Add(1) == 1 {
						return cause
					}
					return nil
				},
				onError: func(err error) { failures <- err },
			}
			q.quit = func() { quitted <- q.shouldQuit() }
			if q.shouldQuit() {
				t.Fatal("quit was allowed before stop succeeded")
			}
			if err := waitQuitResult(t, failures); !errors.Is(err, cause) {
				t.Fatalf("cleanup failure lost its cause: %v", err)
			}
			waitQuitFailureHandled(t, q)
			select {
			case <-quitted:
				t.Fatal("failed cleanup destroyed the application")
			default:
			}
			if q.shouldQuit() {
				t.Fatal("retry must wait for a new cleanup attempt")
			}
			if !waitQuitResult(t, quitted) || calls.Load() != 2 {
				t.Fatal("successful retry did not quit exactly once")
			}
		})
	}
}

func TestQuitGuardCoalescesRequestsWhileFailureIsPresented(t *testing.T) {
	presenting := make(chan struct{})
	dismiss := make(chan struct{})
	defer close(dismiss)
	var calls atomic.Int32
	q := &quitGuard{
		stop: func(context.Context) error {
			calls.Add(1)
			return errors.New("isolated cleanup failure")
		},
		quit: func() { t.Error("failed cleanup allowed quit") },
		onError: func(error) {
			select {
			case presenting <- struct{}{}:
			case <-dismiss:
				return
			}
			<-dismiss
		},
	}
	q.shouldQuit()
	waitQuitResult(t, presenting)
	q.shouldQuit()
	deadline := time.NewTimer(50 * time.Millisecond)
	defer deadline.Stop()
	select {
	case <-presenting:
		t.Fatal("repeated quit opened another failure prompt")
	case <-deadline.C:
	}
	if calls.Load() != 1 {
		t.Fatalf("repeated quit restarted cleanup while error was being shown: %d", calls.Load())
	}
}

func TestQuitGuardSkipsConfirmDialogWhenRestartingForUpdate(t *testing.T) {
	confirmCalls := atomic.Int32{}
	quitted := make(chan bool, 1)
	q := &quitGuard{
		hasRunning:  func() bool { return true },
		confirmQuit: func() bool { confirmCalls.Add(1); return false },
		stop:        func(context.Context) error { return nil },
		onError:     func(err error) { t.Errorf("unexpected error: %v", err) },
	}
	q.quit = func() { quitted <- q.shouldQuit() }
	q.markRestarting()

	if q.shouldQuit() {
		t.Fatal("quit was allowed before stop completed")
	}
	if !waitQuitResult(t, quitted) {
		t.Fatal("restarting quit did not complete")
	}
	if confirmCalls.Load() != 0 {
		t.Fatalf("restarting quit must skip task confirmation dialog, got %d calls", confirmCalls.Load())
	}
}

func TestShouldConfirmRunningTasksQuit(t *testing.T) {
	tests := []struct {
		name       string
		phase      update.Phase
		hasRunning bool
		want       bool
	}{
		{name: "idle without tasks", phase: update.PhaseIdle, hasRunning: false, want: false},
		{name: "idle with tasks", phase: update.PhaseIdle, hasRunning: true, want: true},
		{name: "downloading with tasks still confirms", phase: update.PhaseDownloading, hasRunning: true, want: true},
		{name: "verifying with tasks still confirms", phase: update.PhaseVerifying, hasRunning: true, want: true},
		{name: "ready with tasks still confirms", phase: update.PhaseReady, hasRunning: true, want: true},
		{name: "installing skips task confirm because tasks are paused for update", phase: update.PhaseInstalling, hasRunning: true, want: false},
		{name: "installing without tasks", phase: update.PhaseInstalling, hasRunning: false, want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := shouldConfirmRunningTasksQuit(tc.phase, tc.hasRunning); got != tc.want {
				t.Fatalf("shouldConfirmRunningTasksQuit(%q, %v) = %v, want %v", tc.phase, tc.hasRunning, got, tc.want)
			}
		})
	}
}

func TestQuitGuardSkipsConfirmDuringUpdateInstallAndCallsStop(t *testing.T) {
	var confirmCalls atomic.Int32
	stopCalled := make(chan struct{}, 1)
	quitted := make(chan bool, 1)
	q := &quitGuard{
		hasRunning: func() bool {
			return shouldConfirmRunningTasksQuit(update.PhaseInstalling, true)
		},
		confirmQuit: func() bool {
			confirmCalls.Add(1)
			return false
		},
		stop: func(context.Context) error {
			stopCalled <- struct{}{}
			return nil
		},
		onError: func(err error) { t.Errorf("unexpected error: %v", err) },
	}
	q.quit = func() { quitted <- q.shouldQuit() }

	if q.shouldQuit() {
		t.Fatal("quit was allowed before stop completed")
	}
	waitQuitResult(t, stopCalled)
	if !waitQuitResult(t, quitted) {
		t.Fatal("quit did not complete after install stop finished")
	}
	if confirmCalls.Load() != 0 {
		t.Fatalf("confirmQuit must not run during installing phase, got %d calls", confirmCalls.Load())
	}
}

func waitQuitResult[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case value := <-ch:
		return value
	case <-time.After(3 * time.Second):
		t.Fatal("quit callback blocked or was not called")
		var zero T
		return zero
	}
}

func waitQuitFailureHandled(t *testing.T, q *quitGuard) {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		q.mu.Lock()
		pending := q.pending
		q.mu.Unlock()
		if !pending {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("dismissed failure did not allow quit retry")
}
