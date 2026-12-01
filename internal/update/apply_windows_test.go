//go:build windows

package update

import (
	"errors"
	"os"
	"syscall"
	"testing"
)

func TestIsWindowsTransientReplaceErr(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want bool
	}{
		{"permission", os.ErrPermission, true},
		{"sharing_violation", syscall.Errno(32), true},
		{"lock_violation", syscall.Errno(33), true},
		{"user_mapped_file", syscall.Errno(1224), true},
		{"not_exist", os.ErrNotExist, false},
		{"other", errors.New("other"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := isWindowsTransientReplaceErr(tc.err); got != tc.want {
				t.Fatalf("isWindowsTransientReplaceErr(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}

func TestNeedsWindowsElevationWithProbe(t *testing.T) {
	dir := t.TempDir()
	if needsWindowsElevation(dir) {
		t.Fatalf("expected writable temp dir %q not to require elevation", dir)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("expected write probe file to be cleaned up, got %d entries", len(entries))
	}

	if !needsWindowsElevationWithProbe(dir, func(string, string) (*os.File, error) {
		return nil, os.ErrPermission
	}) {
		t.Fatal("expected permission error during write probe to require elevation")
	}

	if needsWindowsElevationWithProbe(dir, func(string, string) (*os.File, error) {
		return nil, os.ErrNotExist
	}) {
		t.Fatal("expected non-permission probe error not to force elevation")
	}
}
