package update

import (
	"errors"
	"slices"
	"testing"
	"time"
)

func TestRetryOnTransientRetriesAndCapsBackoff(t *testing.T) {
	transientErr := errors.New("transient lock")
	var attempts int
	var sleeps []time.Duration

	err := retryOnTransient(
		func() error {
			attempts++
			if attempts < 5 {
				return transientErr
			}
			return nil
		},
		func(err error) bool { return errors.Is(err, transientErr) },
		6,
		20*time.Millisecond,
		100*time.Millisecond,
		func(d time.Duration) { sleeps = append(sleeps, d) },
	)
	if err != nil {
		t.Fatalf("expected eventual success, got %v", err)
	}
	if attempts != 5 {
		t.Fatalf("attempts = %d, want 5", attempts)
	}
	wantSleeps := []time.Duration{20 * time.Millisecond, 40 * time.Millisecond, 80 * time.Millisecond, 100 * time.Millisecond}
	if !slices.Equal(sleeps, wantSleeps) {
		t.Fatalf("sleeps = %v, want %v", sleeps, wantSleeps)
	}
}

func TestRetryOnTransientStopsImmediatelyOnNonTransient(t *testing.T) {
	permanentErr := errors.New("permanent failure")
	var attempts int
	var sleeps int

	err := retryOnTransient(
		func() error {
			attempts++
			return permanentErr
		},
		func(error) bool { return false },
		5,
		10*time.Millisecond,
		50*time.Millisecond,
		func(time.Duration) { sleeps++ },
	)
	if !errors.Is(err, permanentErr) {
		t.Fatalf("err = %v, want %v", err, permanentErr)
	}
	if attempts != 1 || sleeps != 0 {
		t.Fatalf("expected immediate stop, got attempts=%d sleeps=%d", attempts, sleeps)
	}
}

func TestRetryOnTransientExhaustsMaxAttempts(t *testing.T) {
	transientErr := errors.New("still locked")
	var attempts int
	var sleeps int

	err := retryOnTransient(
		func() error {
			attempts++
			return transientErr
		},
		func(err error) bool { return errors.Is(err, transientErr) },
		3,
		10*time.Millisecond,
		50*time.Millisecond,
		func(time.Duration) { sleeps++ },
	)
	if !errors.Is(err, transientErr) {
		t.Fatalf("err = %v, want %v", err, transientErr)
	}
	if attempts != 3 || sleeps != 2 {
		t.Fatalf("expected 3 attempts and 2 sleeps, got attempts=%d sleeps=%d", attempts, sleeps)
	}
}
