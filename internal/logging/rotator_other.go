//go:build !unix && !windows

package logging

import "os"

func openLogAppendNoFollow(path string) (*os.File, error) {
	return os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
}

func isUnsafeLinkPath(_ string, info os.FileInfo) bool {
	return info.Mode()&os.ModeSymlink != 0
}

func isUnsafeHandle(_ *os.File, info os.FileInfo) bool {
	return info.Mode()&os.ModeSymlink != 0
}

func tightenLogFileMode(_ *os.File, _ os.FileInfo) {}
