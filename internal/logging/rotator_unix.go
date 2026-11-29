//go:build unix

package logging

import (
	"os"
	"syscall"
)

func openLogAppendNoFollow(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND|syscall.O_NOFOLLOW, 0o600)
}

func isUnsafeLinkPath(_ string, info os.FileInfo) bool {
	return info.Mode()&os.ModeSymlink != 0
}

func isUnsafeHandle(_ *os.File, info os.FileInfo) bool {
	return info.Mode()&os.ModeSymlink != 0
}

func tightenLogFileMode(f *os.File, info os.FileInfo) {
	if info.Mode().Perm()&0o077 != 0 {
		_ = f.Chmod(0o600)
	}
}
