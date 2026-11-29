// Package apperr provides structured error representation and conversion for
// the outer desktop client packages (internal/*).
package apperr

import (
	"context"
	"errors"
	"fmt"
	"maps"

	"librikit/libricore"
)

// Error is the structured error payload serialized across Wails bindings,
// status snapshots, and native system tray dialogs.
// Title and Message are populated by internal/i18n at the outbound boundary;
// Detail holds the canonical English diagnostic text for backend logs.
type Error struct {
	Code    Code              `json:"code"`
	Reason  Reason            `json:"reason,omitempty"`
	Params  map[string]string `json:"params,omitempty"`
	Title   string            `json:"title,omitempty"`
	Message string            `json:"message,omitempty"`
	Detail  string            `json:"-"`
	Cause   error             `json:"-"`
}

func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	msg := e.Detail
	if msg == "" {
		if e.Reason != "" {
			msg = string(e.Code) + " (" + string(e.Reason) + ")"
		} else {
			msg = string(e.Code)
		}
	}
	if e.Cause != nil {
		return fmt.Sprintf("[%s] %s: %v", e.Code, msg, e.Cause)
	}
	return fmt.Sprintf("[%s] %s", e.Code, msg)
}

func (e *Error) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

// Is reports whether target matches this Error's Code (and Reason when specified on target).
func (e *Error) Is(target error) bool {
	if e == nil || target == nil {
		return false
	}
	t, ok := target.(*Error)
	if !ok || t == nil {
		return false
	}
	if e.Code == "" || e.Code != t.Code {
		return false
	}
	if t.Reason != "" && e.Reason != t.Reason {
		return false
	}
	return true
}

// Summary returns a concise log-friendly summary of the error.
func (e *Error) Summary() string {
	if e == nil {
		return ""
	}
	if name := e.Params["name"]; name != "" {
		return string(e.Code) + " (" + name + ")"
	}
	if e.Reason != "" {
		return string(e.Code) + " (" + string(e.Reason) + ")"
	}
	return string(e.Code)
}

// Clone copies the payload and parameter map, retaining the diagnostic cause.
func (e *Error) Clone() *Error {
	if e == nil {
		return nil
	}
	return &Error{
		Code:    e.Code,
		Reason:  e.Reason,
		Params:  maps.Clone(e.Params),
		Title:   e.Title,
		Message: e.Message,
		Detail:  e.Detail,
		Cause:   e.Cause,
	}
}

// WithReason attaches a machine-readable Reason and optional key-value parameters.
func (e *Error) WithReason(reason Reason, kv ...string) *Error {
	if e == nil {
		return nil
	}
	e.Reason = reason
	if len(kv) >= 2 {
		if e.Params == nil {
			e.Params = make(map[string]string, len(kv)/2)
		}
		for i := 0; i+1 < len(kv); i += 2 {
			if kv[i] != "" {
				e.Params[kv[i]] = kv[i+1]
			}
		}
	}
	return e
}

// WithParam attaches a single key-value parameter to the Error.
func (e *Error) WithParam(key, value string) *Error {
	if e == nil || key == "" {
		return e
	}
	if e.Params == nil {
		e.Params = make(map[string]string, 1)
	}
	e.Params[key] = value
	return e
}

// New creates an Error with the given Code and canonical English diagnostic message.
func New(code Code, message string) *Error {
	return &Error{Code: code, Detail: message}
}

// NewWithReason creates an Error with Code, Reason, canonical English message, and optional key-value parameters.
func NewWithReason(code Code, reason Reason, message string, kv ...string) *Error {
	return New(code, message).WithReason(reason, kv...)
}

// Wrap creates an Error wrapping an underlying cause.
func Wrap(code Code, message string, cause error) *Error {
	return &Error{Code: code, Detail: message, Cause: cause}
}

// WrapWithReason creates an Error with Code, Reason, canonical English message, underlying cause, and optional key-value parameters.
func WrapWithReason(code Code, reason Reason, message string, cause error, kv ...string) *Error {
	return Wrap(code, message, cause).WithReason(reason, kv...)
}

type structuredError interface {
	AppError() *Error
}

// From extracts the first structured boundary, preserving its code and parameters.
func From(err error) *Error {
	if err == nil {
		return nil
	}
	if out := fromStructured(err); out != nil {
		return out
	}
	if errors.Is(err, context.Canceled) {
		return &Error{Code: CodeCanceled, Detail: err.Error(), Cause: err}
	}
	return &Error{Code: CodeInternal, Detail: err.Error(), Cause: err}
}

func fromStructured(err error) *Error {
	//nolint:errorlint // walks the unwrap tree layer by layer to preserve the outermost structured boundary.
	switch typed := err.(type) {
	case *Error:
		if typed != nil && typed.Code != "" {
			out := typed.Clone()
			inheritErrorContext(out, typed.Cause)
			return out
		}
	case *libricore.Error:
		if typed != nil && typed.Code != "" {
			out := &Error{
				Code:   Code(typed.Code),
				Params: maps.Clone(typed.Params),
				Detail: typed.Detail,
				Cause:  err,
			}
			inheritErrorContext(out, typed.Err)
			return out
		}
	case structuredError:
		if converted := typed.AppError(); converted != nil && converted.Code != "" {
			return From(converted)
		}
	}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		for _, child := range joined.Unwrap() {
			if out := fromStructured(child); out != nil {
				return out
			}
		}
		return nil
	}
	if child := errors.Unwrap(err); child != nil {
		return fromStructured(child)
	}
	return nil
}

func inheritErrorContext(out *Error, cause error) {
	if cause == nil {
		return
	}
	inner := From(cause)
	if out.Reason == "" {
		out.Reason = inner.Reason
	}
	for key, value := range inner.Params {
		if _, exists := out.Params[key]; exists {
			continue
		}
		if out.Params == nil {
			out.Params = make(map[string]string, len(inner.Params))
		}
		out.Params[key] = value
	}
}

// CodeOf returns the error Code, or CodeInternal if unknown.
func CodeOf(err error) Code {
	if err == nil {
		return ""
	}
	return From(err).Code
}

// ReasonOf returns the error Reason if present.
func ReasonOf(err error) Reason {
	if err == nil {
		return ""
	}
	return From(err).Reason
}
