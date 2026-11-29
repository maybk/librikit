package apperr

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"testing"

	"librikit/libricore"
)

func TestFromExtractsCoreAndDesktopErrors(t *testing.T) {
	sentinel := New(CodeBusy, "another operation is in progress")
	wrapped := WrapWithReason(CodeInvalidConfig, ReasonInvalidTheme, "bad theme", sentinel, "theme", "neon")
	if !errors.Is(wrapped, sentinel) {
		t.Fatal("expected wrapped error to match sentinel via Unwrap")
	}
	extracted := From(wrapped)
	if extracted.Code != CodeInvalidConfig || extracted.Reason != ReasonInvalidTheme || extracted.Params["theme"] != "neon" {
		t.Fatalf("unexpected extracted error: %+v", extracted)
	}
	if !errors.Is(extracted, New(CodeInvalidConfig, "")) {
		t.Fatal("expected errors.Is to match by Code")
	}
	if CodeOf(wrapped) != CodeInvalidConfig || ReasonOf(wrapped) != ReasonInvalidTheme {
		t.Fatalf("unexpected CodeOf/ReasonOf: %q / %q", CodeOf(wrapped), ReasonOf(wrapped))
	}

	coreErr := libricore.NewError(libricore.CodeOutputSameAsInput, "same path", "path", "/tmp/a.txt")
	fromCore := From(coreErr)
	if fromCore.Code != CodeOutputSameAsInput || fromCore.Params["path"] != "/tmp/a.txt" {
		t.Fatalf("unexpected converted core error: %+v", fromCore)
	}

	rawJSON, err := json.Marshal(fromCore)
	if err != nil {
		t.Fatal(err)
	}
	var wire map[string]any
	if err := json.Unmarshal(rawJSON, &wire); err != nil {
		t.Fatal(err)
	}
	if _, hasMsg := wire["message"]; hasMsg {
		t.Fatalf("serialized Error must not expose diagnostic message field: %s", string(rawJSON))
	}

	if got := From(context.DeadlineExceeded); got.Code != CodeInternal {
		t.Fatalf("expected CodeInternal for generic deadline, got %+v", got)
	}
}

func TestFromPreservesOutermostStructuredBoundary(t *testing.T) {
	inner := NewWithReason(CodeInvalidConfig, ReasonInvalidConflictPolicy, "bad conflict", "conflict", "skip")
	outer := libricore.WrapError(libricore.CodeRecipeInvalid, "recipe invalid", inner)
	got := From(outer)
	if got.Code != CodeRecipeInvalid || !errors.Is(got, inner) {
		t.Fatalf("outer error boundary was lost: %+v", got)
	}
}

func TestFromCoreKeepsMergedReasonParameters(t *testing.T) {
	inner := libricore.NewError(libricore.CodeRuleInvalidRegex, "bad regex", "pattern", "[unclosed", "line", "3")
	outer := libricore.WrapError(libricore.CodeRecipeInvalid, "recipe invalid", inner, "scope", "chapter")
	got := From(outer)
	if got.Code != CodeRecipeInvalid || got.Params["scope"] != "chapter" || got.Params["pattern"] != "[unclosed" || got.Params["line"] != "3" {
		t.Fatalf("merged parameters were lost: %+v", got)
	}
	got.Params["pattern"] = "changed"
	if inner.Params["pattern"] != "[unclosed" {
		t.Fatal("conversion mutated the original error")
	}
}

func TestFromJoinedErrorsUsesFirstStructuredBoundary(t *testing.T) {
	first := libricore.NewError(libricore.CodeInputNotFound, "input missing")
	next := New(CodeNotFound, "item missing")
	got := From(fmt.Errorf("operation: %w", errors.Join(errors.New("read failed"), first, next)))
	if got.Code != CodeInputNotFound || !errors.Is(got, first) {
		t.Fatalf("joined error boundary was lost: %+v", got)
	}
}
