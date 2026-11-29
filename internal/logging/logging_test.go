package logging

import (
	"bytes"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestHandlerRedactsSecretsPathsNetworkTargetsAndSupportsDynamicLevel(t *testing.T) {
	var buf bytes.Buffer
	var level slog.LevelVar
	level.Set(slog.LevelInfo)

	logger := NewLogger(&buf, Options{
		Level:                &level,
		Component:            "helper",
		SessionID:            "sess-42",
		RedactNetworkTargets: true,
	})

	logger.Debug("hidden debug line")
	if buf.Len() != 0 {
		t.Fatalf("expected debug line to be suppressed at info level, got %q", buf.String())
	}

	level.Set(slog.LevelDebug)
	logger.Debug("visible debug line",
		"password", "super-secret",
		"exe_path", "/Users/alice/.librikit/bin/tool",
		"target_host", "secret.corp.internal",
		"host", "127.0.0.1",
		"source", "192.168.1.50:55555",
		"error", `dial failed: {"token":"tok-999"} at C:\Users\bob\app.exe proxy_addr=203.0.113.9:1080`,
	)

	out := buf.String()
	for _, want := range []string{
		"component=helper",
		"session_id=sess-42",
		"password=******",
		"/Users/[REDACTED]/.librikit/bin/tool",
		"target_host=[REDACTED]",
		"host=127.0.0.1",
		"source=[REDACTED]",
		`C:\\Users\\[REDACTED]\\app.exe`,
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("expected %q in output:\n%s", want, out)
		}
	}
	for _, leaked := range []string{"super-secret", "alice", "bob", "secret.corp.internal", "192.168.1.50", "tok-999", "203.0.113.9"} {
		if strings.Contains(out, leaked) {
			t.Fatalf("leaked sensitive value %q in output:\n%s", leaked, out)
		}
	}
}

func TestRotatingFileBoundsBackupsSymlinkAndConcurrency(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "librikit.log")

	w, err := OpenRotatingFile(logPath, RotateOptions{MaxBytes: 120, MaxBackups: 2})
	if err != nil {
		t.Fatalf("OpenRotatingFile: %v", err)
	}
	defer w.Close()

	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range 10 {
				_ = w.WriteLine("entry token=secret123 path=/Users/alice/app", false)
			}
		})
	}
	wg.Wait()

	if _, err := os.Stat(logPath); err != nil {
		t.Fatalf("active log missing: %v", err)
	}
	if _, err := os.Stat(logPath + ".1"); err != nil {
		t.Fatalf("first backup missing: %v", err)
	}
	if _, err := os.Stat(logPath + ".3"); !os.IsNotExist(err) {
		t.Fatalf("expected backup .3 to not exist with MaxBackups=2")
	}

	raw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatalf("read active log: %v", err)
	}
	if strings.Contains(string(raw), "secret123") || strings.Contains(string(raw), "alice") {
		t.Fatalf("active log leaked secrets: %s", string(raw))
	}

	if runtime.GOOS != "windows" {
		info, err := os.Stat(logPath)
		if err != nil {
			t.Fatalf("stat active log: %v", err)
		}
		if info.Mode().Perm()&0o077 != 0 {
			t.Fatalf("expected 0600 permissions, got %v", info.Mode().Perm())
		}
		symlinkPath := filepath.Join(dir, "symlink.log")
		if err := os.Symlink(logPath, symlinkPath); err != nil {
			t.Fatalf("create symlink: %v", err)
		}
		if _, err := OpenRotatingFile(symlinkPath, RotateOptions{}); err == nil {
			t.Fatal("expected symlink log path to be rejected")
		}
	}
}

func TestRotatingFileRecoversAfterTransientRotationFailure(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "app.log")
	now := time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)

	w, err := OpenRotatingFile(logPath, RotateOptions{
		MaxBytes:     30,
		MaxBackups:   1,
		RetryBackoff: 5 * time.Second,
		Now:          func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("OpenRotatingFile: %v", err)
	}
	defer w.Close()

	// Block rotation by creating a directory at app.log.1 so rename/remove fails.
	blocker := logPath + ".1"
	if err := os.Mkdir(blocker, 0o700); err != nil {
		t.Fatalf("mkdir blocker: %v", err)
	}
	if err := w.WriteLine(strings.Repeat("a", 40), false); err != nil {
		t.Fatalf("expected write to keep working despite failed rotation: %v", err)
	}
	if err := w.WriteLine("second-line-during-backoff", false); err != nil {
		t.Fatalf("expected second write during backoff to succeed: %v", err)
	}

	// Remove blocker and advance clock past backoff; rotation should heal automatically.
	if err := os.Remove(blocker); err != nil {
		t.Fatalf("remove blocker: %v", err)
	}
	now = now.Add(6 * time.Second)
	if err := w.WriteLine("after-heal", false); err != nil {
		t.Fatalf("expected write after heal to succeed: %v", err)
	}
	if info, err := os.Stat(blocker); err != nil || !info.Mode().IsRegular() {
		t.Fatalf("expected rotated backup file after recovery, err=%v", err)
	}
}

func TestHandlerRedactsMultilineErrorsAndAvoidsDuplicateComponent(t *testing.T) {
	var buf strings.Builder
	logger := NewLogger(&buf, Options{
		Level:                slog.LevelInfo,
		Component:            "desktop",
		RedactNetworkTargets: true,
	})
	logger.Error("load_failed", "error", errors.New("read failed:\n/Users/alice/.librikit/secret.key\npassword=hunter2 secretpw"), "source", "user")
	logger.With("component", "update").Info("update_checked")

	out := buf.String()
	for _, leaked := range []string{"alice", "hunter2", "secretpw"} {
		if strings.Contains(out, leaked) {
			t.Fatalf("multiline error attr leaked %q: %s", leaked, out)
		}
	}
	if !strings.Contains(out, "source=user") {
		t.Fatalf("expected activity source=user preserved: %s", out)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 log lines, got %d: %s", len(lines), out)
	}
	if strings.Count(lines[0], "component=") != 1 || !strings.Contains(lines[0], "component=desktop") {
		t.Fatalf("expected single default component=desktop on line 0: %s", lines[0])
	}
	if strings.Count(lines[1], "component=") != 1 || !strings.Contains(lines[1], "component=update") {
		t.Fatalf("expected single overridden component=update on line 1: %s", lines[1])
	}
}

func TestRotatingFileOversizedFirstLineDoesNotRotateEmptyBackupAndClosedReturnsErrClosed(t *testing.T) {
	dir := t.TempDir()
	logPath := filepath.Join(dir, "app.log")
	w, err := OpenRotatingFile(logPath, RotateOptions{MaxBytes: 16, MaxBackups: 2})
	if err != nil {
		t.Fatalf("OpenRotatingFile: %v", err)
	}
	if err := w.WriteLine(strings.Repeat("x", 40), false); err != nil {
		t.Fatalf("WriteLine oversized: %v", err)
	}
	if _, err := os.Stat(logPath + ".1"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected no empty .1 backup on first oversized write, err=%v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if _, err := w.Write([]byte("after-close\n")); !errors.Is(err, os.ErrClosed) {
		t.Fatalf("Write after Close err = %v, want os.ErrClosed", err)
	}
}

func TestParseLevelStrictRejectsUnknown(t *testing.T) {
	if lvl, err := ParseLevelStrict("debug"); err != nil || lvl != slog.LevelDebug {
		t.Fatalf("ParseLevelStrict(debug) = (%v, %v)", lvl, err)
	}
	if _, err := ParseLevelStrict("verbose"); err == nil {
		t.Fatal("expected ParseLevelStrict(verbose) to fail")
	}
}

func TestWithMinLevelSuppressesFrameworkDebugWhileKeepingMainDebug(t *testing.T) {
	var buf bytes.Buffer
	level := &slog.LevelVar{}
	level.Set(slog.LevelDebug)

	mainLogger := NewLogger(&buf, Options{Level: level, Component: "desktop"})
	frameworkLogger := slog.New(WithMinLevel(mainLogger.Handler(), slog.LevelWarn)).With("component", "wails")

	mainLogger.Debug("desktop_debug_event", "stage", "start")
	frameworkLogger.Debug("Asset Request:", "path", "/wails/eventpayload/123")
	frameworkLogger.Info("window_ready")
	frameworkLogger.Warn("webview_warning", "token", "secret-val")

	out := buf.String()
	if !strings.Contains(out, "desktop_debug_event") {
		t.Fatalf("expected main logger debug record, got:\n%s", out)
	}
	if strings.Contains(out, "Asset Request:") || strings.Contains(out, "window_ready") {
		t.Fatalf("expected framework debug/info records suppressed, got:\n%s", out)
	}
	if !strings.Contains(out, "webview_warning") || !strings.Contains(out, "component=wails") {
		t.Fatalf("expected framework warn record preserved, got:\n%s", out)
	}
	if strings.Contains(out, "secret-val") {
		t.Fatalf("expected framework warn record still redacted, got:\n%s", out)
	}
}
