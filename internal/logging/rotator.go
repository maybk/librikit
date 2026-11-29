package logging

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	// DefaultMaxBytes is the per-file size cap before rotation (4 MiB).
	DefaultMaxBytes int64 = 4 << 20
	// DefaultMaxBackups keeps up to 3 rotated files (.1, .2, .3) alongside the active file (16 MiB max total).
	DefaultMaxBackups = 3
	// defaultRetryBackoff prevents tight open/rename thrashing on transient Windows file locks.
	defaultRetryBackoff = 10 * time.Second
)

// RotateOptions configures RotatingFile bounds and lock retry behavior.
// MaxBackups == 0 selects DefaultMaxBackups (3); pass a negative value (e.g. -1) to disable backups.
type RotateOptions struct {
	MaxBytes     int64
	MaxBackups   int
	RetryBackoff time.Duration
	Now          func() time.Time
}

// RotatingFile is a cross-platform, symlink-safe, bounded rotating log file writer.
// It tolerates transient file-lock failures during rotation (e.g., concurrent readers on Windows)
// by backing off without touching historical backups and continuing to append.
type RotatingFile struct {
	mu           sync.Mutex
	path         string
	maxBytes     int64
	maxBackups   int
	retryBackoff time.Duration
	now          func() time.Time

	file            *os.File
	size            int64
	closed          bool
	nextRotateRetry time.Time
	nextReopenRetry time.Time
}

// OpenRotatingFile opens or creates a 0600 regular file under a 0700 directory, rejecting symlinks
// and Windows reparse points. An empty path returns (nil, nil) so file logging stays optional.
func OpenRotatingFile(path string, opts RotateOptions) (*RotatingFile, error) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return nil, nil
	}
	maxBytes := opts.MaxBytes
	if maxBytes <= 0 {
		maxBytes = DefaultMaxBytes
	}
	maxBackups := opts.MaxBackups
	if maxBackups < 0 {
		maxBackups = 0
	} else if opts.MaxBackups == 0 {
		maxBackups = DefaultMaxBackups
	}
	retryBackoff := opts.RetryBackoff
	if retryBackoff <= 0 {
		retryBackoff = defaultRetryBackoff
	}
	nowFn := opts.Now
	if nowFn == nil {
		nowFn = time.Now
	}

	dir := filepath.Dir(trimmed)
	if err := ensureSafeLogDir(dir); err != nil {
		return nil, err
	}
	w := &RotatingFile{
		path:         trimmed,
		maxBytes:     maxBytes,
		maxBackups:   maxBackups,
		retryBackoff: retryBackoff,
		now:          nowFn,
	}
	if err := w.reopenLocked(); err != nil {
		return nil, err
	}
	return w, nil
}

// Write implements io.Writer with rotation and self-healing reopen on transient failures.
func (w *RotatingFile) Write(p []byte) (int, error) {
	if w == nil {
		return len(p), nil
	}
	if len(p) == 0 {
		return 0, nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return 0, os.ErrClosed
	}
	now := w.now()
	if w.file == nil {
		if now.Before(w.nextReopenRetry) {
			return 0, errors.New("log file temporarily unavailable")
		}
		if err := w.reopenLocked(); err != nil {
			w.nextReopenRetry = now.Add(w.retryBackoff)
			return 0, err
		}
		w.nextReopenRetry = time.Time{}
	}
	if w.size > 0 && w.size+int64(len(p)) > w.maxBytes && !now.Before(w.nextRotateRetry) {
		w.rotateLocked(now)
	}
	if w.file == nil {
		return 0, errors.New("log file unavailable after rotation")
	}
	n, err := w.file.Write(p)
	w.size += int64(n)
	if err != nil {
		_ = w.file.Close()
		w.file = nil
		w.nextReopenRetry = now.Add(w.retryBackoff)
		return n, err
	}
	return n, nil
}

// WriteLine redacts a single log line, neutralizes embedded newlines, and writes it with a trailing newline.
func (w *RotatingFile) WriteLine(line string, redactNetworkTargets bool) error {
	if w == nil {
		return nil
	}
	clean := strings.TrimRight(RedactLine(line, redactNetworkTargets), "\r\n")
	if clean == "" {
		return nil
	}
	clean = strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ").Replace(clean)
	_, err := io.WriteString(w, clean+"\n")
	return err
}

// Close closes the underlying file handle and prevents further writes.
func (w *RotatingFile) Close() error {
	if w == nil {
		return nil
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.closed = true
	if w.file == nil {
		return nil
	}
	err := w.file.Close()
	w.file = nil
	return err
}

func (w *RotatingFile) rotateLocked(now time.Time) {
	if w.file != nil {
		_ = w.file.Close()
		w.file = nil
	}
	if err := rotateBackups(w.path, w.maxBackups); err != nil {
		// On transient rename/remove errors (e.g., Windows concurrent reader lock),
		// back off rotation and reopen the existing file without losing historical backups.
		w.nextRotateRetry = now.Add(w.retryBackoff)
	} else {
		w.nextRotateRetry = time.Time{}
	}
	if err := w.reopenLocked(); err != nil {
		w.nextReopenRetry = now.Add(w.retryBackoff)
	}
}

// rotateBackups moves basePath to a staging slot FIRST so a transient lock on basePath
// (common on Windows when another process reads the active log) never deletes or shifts
// historical .1/.2/.3 backups.
func rotateBackups(basePath string, maxBackups int) error {
	if err := rejectUnsafeLogPath(basePath); err != nil {
		return err
	}
	staging := basePath + ".rotating"
	if err := rejectUnsafeLogPath(staging); err != nil {
		return err
	}
	if err := os.Remove(staging); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Rename(basePath, staging); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	if maxBackups <= 0 {
		if err := os.Remove(staging); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
		return nil
	}
	oldest := backupPath(basePath, maxBackups)
	if err := rejectUnsafeLogPath(oldest); err != nil {
		_ = os.Rename(staging, basePath)
		return err
	}
	if err := os.Remove(oldest); err != nil && !errors.Is(err, os.ErrNotExist) {
		_ = os.Rename(staging, basePath)
		return err
	}
	for i := maxBackups - 1; i >= 1; i-- {
		src := backupPath(basePath, i)
		dst := backupPath(basePath, i+1)
		if _, err := os.Lstat(src); errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err := rejectUnsafeLogPath(src); err != nil {
			_ = os.Rename(staging, basePath)
			return err
		}
		if err := rejectUnsafeLogPath(dst); err != nil {
			_ = os.Rename(staging, basePath)
			return err
		}
		if err := os.Rename(src, dst); err != nil && !errors.Is(err, os.ErrNotExist) {
			_ = os.Rename(staging, basePath)
			return err
		}
	}
	first := backupPath(basePath, 1)
	if err := rejectUnsafeLogPath(first); err != nil {
		_ = os.Rename(staging, basePath)
		return err
	}
	if err := os.Rename(staging, first); err != nil && !errors.Is(err, os.ErrNotExist) {
		_ = os.Rename(staging, basePath)
		return err
	}
	return nil
}

func backupPath(basePath string, index int) string {
	return basePath + "." + strconv.Itoa(index)
}

func ensureSafeLogDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create log directory: %w", err)
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return fmt.Errorf("stat log directory: %w", err)
	}
	if !info.IsDir() || isUnsafeLinkPath(dir, info) {
		return fmt.Errorf("unsafe log directory path: %s", dir)
	}
	return nil
}

func (w *RotatingFile) reopenLocked() error {
	if err := ensureSafeLogDir(filepath.Dir(w.path)); err != nil {
		return err
	}
	linfo, exists, err := inspectLogPath(w.path)
	if err != nil {
		return err
	}
	f, err := openLogAppendNoFollow(w.path)
	if err != nil {
		return fmt.Errorf("open log file: %w", err)
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return fmt.Errorf("stat log file: %w", err)
	}
	if !info.Mode().IsRegular() || isUnsafeHandle(f, info) {
		_ = f.Close()
		return fmt.Errorf("unsafe log file path: %s", w.path)
	}
	if exists {
		if !os.SameFile(linfo, info) {
			_ = f.Close()
			return fmt.Errorf("unsafe log file path: %s", w.path)
		}
	} else {
		postLinfo, postErr := os.Lstat(w.path)
		if postErr != nil || isUnsafeLinkPath(w.path, postLinfo) || !os.SameFile(postLinfo, info) {
			_ = f.Close()
			return fmt.Errorf("unsafe log file path: %s", w.path)
		}
	}
	tightenLogFileMode(f, info)
	w.file = f
	w.size = info.Size()
	return nil
}

func inspectLogPath(path string) (os.FileInfo, bool, error) {
	info, err := os.Lstat(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	if isUnsafeLinkPath(path, info) || !info.Mode().IsRegular() {
		return nil, false, fmt.Errorf("unsafe log file path: %s", path)
	}
	return info, true, nil
}

func rejectUnsafeLogPath(path string) error {
	_, _, err := inspectLogPath(path)
	return err
}
