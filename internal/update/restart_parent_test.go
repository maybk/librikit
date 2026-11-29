package update

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestRestartWaitsForParentAndHonorsCancellation(t *testing.T) {
	args := restartArguments()
	if len(args) != 2 || args[0] != restartParentFlag {
		t.Fatalf("unexpected restartArguments(): %v", args)
	}
	if err := WaitForRestartParent(t.Context(), args); err == nil {
		t.Fatal("expected error when parent PID equals current process PID")
	}
	if err := WaitForRestartParent(t.Context(), []string{"--other"}); err != nil {
		t.Fatalf("unexpected error without flag: %v", err)
	}
	if err := WaitForRestartParent(t.Context(), []string{restartParentFlag}); err == nil {
		t.Fatal("missing PID accepted")
	}
	if err := WaitForRestartParent(t.Context(), []string{restartParentFlag, "invalid"}); err == nil {
		t.Fatal("invalid PID accepted")
	}

	calls := 0
	if err := waitForParent(t.Context(), 4242, func(pid int) (bool, error) {
		if pid != 4242 {
			t.Fatalf("pid = %d, want 4242", pid)
		}
		calls++
		return calls < 2, nil
	}, 10*time.Millisecond); err != nil || calls != 2 {
		t.Fatalf("parent wait: %d, %v", calls, err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := waitForParent(ctx, 4242, func(int) (bool, error) { return true, nil }, 0); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected canceled error while running, got %v", err)
	}
	if err := waitForParent(ctx, 4242, func(int) (bool, error) { return false, nil }, time.Second); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected canceled error during settle delay, got %v", err)
	}
}
