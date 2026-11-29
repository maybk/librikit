package regexguard

import (
	"errors"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"librikit/libricore"
)

func TestCompileValidationAndGuards(t *testing.T) {
	if _, err := Compile("", Options{}); !errors.Is(err, &libricore.Error{Code: libricore.CodeRuleInvalidRegex}) {
		t.Fatalf("expected invalid_regex for empty pattern, got %v", err)
	}

	tooLong := strings.Repeat("a", MaxPatternBytes+1)
	if _, err := Compile(tooLong, Options{}); !errors.Is(err, &libricore.Error{Code: libricore.CodeRuleTooLong}) {
		t.Fatalf("expected rule.too_long, got %v", err)
	}

	if _, err := Compile("[unclosed", Options{}); !errors.Is(err, &libricore.Error{Code: libricore.CodeRuleInvalidRegex}) {
		t.Fatalf("expected invalid_regex for syntax error, got %v", err)
	}

	// 支持零宽断言与反向引用（regexp2 核心能力）。
	re, err := Compile(`^(?<!第)(章)\1$`, Options{})
	if err != nil {
		t.Fatalf("compile lookbehind/backref failed: %v", err)
	}
	ok, err := MatchLine(re, "章章")
	if err != nil || !ok {
		t.Fatalf("expected match=true err=nil, got ok=%v err=%v", ok, err)
	}
}

func TestTruncateLineRespectsUTF8Boundary(t *testing.T) {
	// 每个中文字符 3 字节，200 字 = 600 字节。
	s := strings.Repeat("章", 200)
	got := TruncateLine(s, MaxMatchLineBytes)
	if len(got) > MaxMatchLineBytes {
		t.Fatalf("truncated length %d exceeds %d", len(got), MaxMatchLineBytes)
	}
	if !utf8.ValidString(got) {
		t.Fatalf("truncated string is not valid UTF-8")
	}
	// 512 / 3 = 170 => 510 字节。
	if len(got) != 510 {
		t.Fatalf("expected 510 bytes, got %d", len(got))
	}
}

func TestMatchTimeoutProtectsAgainstCatastrophicBacktracking(t *testing.T) {
	re, err := Compile(`^(a+)+$`, Options{Timeout: 25 * time.Millisecond})
	if err != nil {
		t.Fatalf("compile failed: %v", err)
	}
	evil := strings.Repeat("a", 40) + "!"
	start := time.Now()
	_, err = MatchLine(re, evil)
	elapsed := time.Since(start)
	if !errors.Is(err, &libricore.Error{Code: libricore.CodeRuleTimeout}) {
		t.Fatalf("expected rule.timeout, got %v", err)
	}
	if elapsed > 500*time.Millisecond {
		t.Fatalf("timeout took too long: %v", elapsed)
	}
}

func TestReplaceAllPreservesTailPastLimit(t *testing.T) {
	re, err := Compile(`foo`, Options{IgnoreCase: true})
	if err != nil {
		t.Fatalf("compile failed: %v", err)
	}
	tail := strings.Repeat("z", 100)
	input := "FOO-" + strings.Repeat("x", MaxMatchLineBytes) + tail
	out, changed, err := ReplaceAll(re, input, "bar")
	if err != nil {
		t.Fatalf("ReplaceAll failed: %v", err)
	}
	if !changed || !strings.HasPrefix(out, "bar-") || !strings.HasSuffix(out, tail) {
		t.Fatalf("unexpected ReplaceAll output: changed=%v prefix=%q", changed, out[:10])
	}
}
