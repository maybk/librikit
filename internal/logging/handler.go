// Package logging provides shared redacted slog handlers, dynamic log level control,
// and cross-platform symlink-safe rotating log files for the desktop host.
package logging

import (
	"context"
	"encoding"
	"fmt"
	"io"
	"log/slog"
	"slices"
	"strings"

	"librikit/internal/redact"
)

// Options configures the shared redacted structured logger.
type Options struct {
	Level                slog.Leveler
	Component            string
	SessionID            string
	RedactNetworkTargets bool
}

// ParseLevel converts a level name into a slog.Level, defaulting to slog.LevelInfo.
func ParseLevel(raw string) slog.Level {
	lvl, err := ParseLevelStrict(raw)
	if err != nil {
		return slog.LevelInfo
	}
	return lvl
}

// ParseLevelStrict parses a canonical log level name and rejects unknown values.
func ParseLevelStrict(raw string) (slog.Level, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "debug":
		return slog.LevelDebug, nil
	case "info":
		return slog.LevelInfo, nil
	case "warn", "warning":
		return slog.LevelWarn, nil
	case "error":
		return slog.LevelError, nil
	default:
		return slog.LevelInfo, fmt.Errorf("invalid log level %q", raw)
	}
}

// LevelName returns the canonical lowercase name for a slog.Level.
func LevelName(level slog.Level) string {
	switch {
	case level <= slog.LevelDebug:
		return "debug"
	case level < slog.LevelWarn:
		return "info"
	case level < slog.LevelError:
		return "warn"
	default:
		return "error"
	}
}

// LevelFromDebug returns slog.LevelDebug when enabled, otherwise slog.LevelInfo.
func LevelFromDebug(debug bool) slog.Level {
	if debug {
		return slog.LevelDebug
	}
	return slog.LevelInfo
}

// NewHandler creates a line-oriented slog.Handler that redacts sensitive attributes,
// groups, Go error/Stringer values, embedded credentials, OS usernames in paths, and
// optionally non-loopback network targets. When Options.Component is set, it acts as a
// default component that is omitted whenever a sub-logger or record sets its own component.
func NewHandler(w io.Writer, opts Options) slog.Handler {
	if w == nil {
		w = io.Discard
	}
	level := opts.Level
	if level == nil {
		level = slog.LevelInfo
	}
	writer := redactingWriter{
		dst:                  w,
		redactNetworkTargets: opts.RedactNetworkTargets,
	}
	base := slog.NewTextHandler(writer, &slog.HandlerOptions{
		Level: level,
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if redact.Key(a.Key) || slices.ContainsFunc(groups, redact.Key) {
				a.Value = slog.StringValue(redact.Mask)
				return a
			}
			if opts.RedactNetworkTargets && redact.NetworkTargetKey(a.Key) {
				val := strings.TrimSpace(a.Value.String())
				if val != "" && !redact.IsLoopbackLiteral(val) && !isSafeSourceAttr(a.Key, val) {
					a.Value = slog.StringValue(redact.LiteralMask)
				}
				return a
			}
			if a.Key == slog.TimeKey || a.Key == slog.LevelKey {
				return a
			}
			if text, ok := attrTextValue(a.Value); ok {
				a.Value = slog.StringValue(RedactLine(text, opts.RedactNetworkTargets))
			}
			return a
		},
	})
	if opts.Component == "" && opts.SessionID == "" {
		return base
	}
	return &defaultAttrHandler{
		inner:            base,
		defaultComponent: opts.Component,
		sessionID:        opts.SessionID,
	}
}

func isSafeSourceAttr(key, val string) bool {
	if !strings.EqualFold(strings.TrimSpace(key), "source") {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(val)) {
	case "user", "system", "desktop", "service", "session", "task", "update":
		return true
	default:
		return false
	}
}

func attrTextValue(v slog.Value) (string, bool) {
	switch v.Kind() {
	case slog.KindString:
		return v.String(), true
	case slog.KindAny:
		raw := v.Any()
		if raw == nil {
			return "", false
		}
		switch tv := raw.(type) {
		case error:
			return tv.Error(), true
		case fmt.Stringer:
			return tv.String(), true
		case encoding.TextMarshaler:
			if b, err := tv.MarshalText(); err == nil {
				return string(b), true
			}
		}
	}
	return "", false
}

// defaultAttrHandler attaches a default component attribute only when neither WithAttrs
// nor the individual Record already provides a component attribute, eliminating duplicate
// "component=desktop component=..." logfmt keys.
type defaultAttrHandler struct {
	inner            slog.Handler
	defaultComponent string
	sessionID        string
	hasComponent     bool
	inGroup          bool
}

func (h *defaultAttrHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.inner.Enabled(ctx, level)
}

func (h *defaultAttrHandler) Handle(ctx context.Context, r slog.Record) error {
	recordHasComp := h.hasComponent
	if !recordHasComp && h.defaultComponent != "" {
		r.Attrs(func(a slog.Attr) bool {
			if a.Key == "component" {
				recordHasComp = true
				return false
			}
			return true
		})
	}
	needComp := h.defaultComponent != "" && !recordHasComp
	needSession := h.sessionID != ""
	if !needComp && !needSession {
		return h.inner.Handle(ctx, r)
	}
	cloned := r.Clone()
	if needComp {
		cloned.AddAttrs(slog.String("component", h.defaultComponent))
	}
	if needSession {
		cloned.AddAttrs(slog.String("session_id", h.sessionID))
	}
	return h.inner.Handle(ctx, cloned)
}

func (h *defaultAttrHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	hasComp := h.hasComponent
	if !h.inGroup && !hasComp {
		for _, a := range attrs {
			if a.Key == "component" {
				hasComp = true
				break
			}
		}
	}
	return &defaultAttrHandler{
		inner:            h.inner.WithAttrs(attrs),
		defaultComponent: h.defaultComponent,
		sessionID:        h.sessionID,
		hasComponent:     hasComp,
		inGroup:          h.inGroup,
	}
}

func (h *defaultAttrHandler) WithGroup(name string) slog.Handler {
	if name == "" {
		return h
	}
	// Flush default top-level attrs before entering a group so they stay at top level.
	inner := h.inner
	if h.sessionID != "" {
		inner = inner.WithAttrs([]slog.Attr{slog.String("session_id", h.sessionID)})
	}
	if h.defaultComponent != "" && !h.hasComponent {
		inner = inner.WithAttrs([]slog.Attr{slog.String("component", h.defaultComponent)})
	}
	return &defaultAttrHandler{
		inner:        inner.WithGroup(name),
		hasComponent: true,
		inGroup:      true,
	}
}

// NewLogger constructs a redacted slog.Logger with optional default component and session_id attributes.
func NewLogger(w io.Writer, opts Options) *slog.Logger {
	return slog.New(NewHandler(w, opts))
}

// WithMinLevel clamps a child handler to emit records at or above minLevel even when the
// shared underlying slog.LevelVar is lowered (e.g., debug logging enabled while keeping
// third-party framework loggers at Warn).
func WithMinLevel(inner slog.Handler, minLevel slog.Level) slog.Handler {
	if inner == nil {
		return slog.DiscardHandler
	}
	return &minLevelHandler{inner: inner, minLevel: minLevel}
}

type minLevelHandler struct {
	inner    slog.Handler
	minLevel slog.Level
}

func (h *minLevelHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return level >= h.minLevel && h.inner.Enabled(ctx, level)
}

func (h *minLevelHandler) Handle(ctx context.Context, r slog.Record) error {
	if r.Level < h.minLevel {
		return nil
	}
	return h.inner.Handle(ctx, r)
}

func (h *minLevelHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &minLevelHandler{inner: h.inner.WithAttrs(attrs), minLevel: h.minLevel}
}

func (h *minLevelHandler) WithGroup(name string) slog.Handler {
	return &minLevelHandler{inner: h.inner.WithGroup(name), minLevel: h.minLevel}
}

// RedactLine applies the canonical line-level redaction used for log streams.
func RedactLine(line string, redactNetworkTargets bool) string {
	out := redact.Text(line)
	if redactNetworkTargets {
		out = redact.NetworkTargets(out)
	}
	return redact.UserPaths(out)
}

type redactingWriter struct {
	dst                  io.Writer
	redactNetworkTargets bool
}

func (w redactingWriter) Write(p []byte) (int, error) {
	line := RedactLine(string(p), w.redactNetworkTargets)
	n, err := io.WriteString(w.dst, line)
	if err == nil && n != len(line) {
		err = io.ErrShortWrite
	}
	if err != nil {
		return 0, err
	}
	return len(p), nil
}
