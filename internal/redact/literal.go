package redact

import (
	"cmp"
	"net"
	"net/netip"
	"slices"
	"strconv"
	"strings"
)

// IsLoopbackLiteral reports whether s is a local loopback or unspecified address safe to keep in diagnostics.
func IsLoopbackLiteral(s string) bool {
	return isLoopbackLiteral(strings.TrimSpace(s))
}

// WithLiterals applies Text redaction first, then masks caller-provided sensitive literals
// (such as proxy server addresses and usernames) in descending length order while skipping
// short (< 3 chars) and loopback literals.
func WithLiterals(text string, literals ...string) string {
	out := Text(text)
	if out == "" || len(literals) == 0 {
		return out
	}
	return ApplyLiterals(out, literals...)
}

// ApplyLiterals masks caller-provided sensitive literals without re-running Text,
// allowing callers to enforce structured redaction (Text -> NetworkTargets -> UserPaths)
// before literal substitution.
func ApplyLiterals(text string, literals ...string) string {
	if text == "" || len(literals) == 0 {
		return text
	}
	replacements := make(map[string]string, len(literals))
	for _, raw := range literals {
		replacements[raw] = LiteralMask
	}
	return ApplyLiteralMap(text, replacements)
}

// ApplyLiteralMap substitutes caller-provided sensitive literals with per-literal masks
// (e.g., export-scoped pseudonyms) in descending literal length order, skipping short (< 3 chars)
// and loopback literals while protecting structured logfmt/JSON key names.
func ApplyLiteralMap(text string, replacements map[string]string) string {
	if text == "" || len(replacements) == 0 {
		return text
	}
	type pair struct {
		lit   string
		lower string
		mask  string
	}
	rawPairs := make([]pair, 0, len(replacements))
	for raw, mask := range replacements {
		lit := strings.TrimSpace(raw)
		if len(lit) < 3 || isLoopbackLiteral(lit) {
			continue
		}
		if mask == "" {
			mask = LiteralMask
		}
		rawPairs = append(rawPairs, pair{lit: lit, lower: strings.ToLower(lit), mask: mask})
	}
	// Sort deterministically before case-insensitive deduplication so mixed-case caller maps never depend on Go map iteration order.
	slices.SortFunc(rawPairs, func(a, b pair) int {
		if c := cmp.Compare(len(b.lit), len(a.lit)); c != 0 {
			return c
		}
		if c := cmp.Compare(a.lower, b.lower); c != 0 {
			return c
		}
		return cmp.Compare(a.lit, b.lit)
	})
	pairs := rawPairs[:0]
	seen := make(map[string]struct{}, len(rawPairs))
	for _, p := range rawPairs {
		if _, ok := seen[p.lower]; ok {
			continue
		}
		seen[p.lower] = struct{}{}
		pairs = append(pairs, p)
	}
	out := text
	for _, p := range pairs {
		out = replaceAllFold(out, p.lit, p.mask)
	}
	return out
}

func isASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] >= 0x80 {
			return false
		}
	}
	return true
}

func asciiLower(b byte) byte {
	if b >= 'A' && b <= 'Z' {
		return b + ('a' - 'A')
	}
	return b
}

func isASCIIAlphaOnly(lit string) bool {
	if len(lit) == 0 {
		return false
	}
	for i := 0; i < len(lit); i++ {
		c := lit[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')) {
			return false
		}
	}
	return true
}

func needsLiteralWordBoundary(lit string) bool {
	return len(lit) < 8 && isASCIIAlphaOnly(lit)
}

func isSafeLogLevelValue(s string, pos, length int) bool {
	if pos < 6 {
		return false
	}
	val := strings.ToLower(s[pos : pos+length])
	switch val {
	case "debug", "info", "warn", "error":
	default:
		return false
	}
	prefix := strings.ToLower(s[pos-6 : pos])
	if prefix != "level=" {
		return false
	}
	return pos == 6 || !isIdentByte(s[pos-7])
}

func isProtectedKeyName(s string, pos, length int) bool {
	end := pos + length
	// Logfmt key=value (protect both exact keys and segments inside snake/dotted keys like local_addr=).
	left := pos
	for left > 0 && isIdentByte(s[left-1]) {
		left--
	}
	right := end
	for right < len(s) && isIdentByte(s[right]) {
		right++
	}
	if right < len(s) && s[right] == '=' && (left == 0 || s[left-1] == ' ' || s[left-1] == '\t') {
		return true
	}
	// JSON "key": (protect both exact keys and segments inside JSON property names).
	if left > 0 && s[left-1] == '"' && right < len(s) && s[right] == '"' {
		sep := skipHorizontalSpace(s, right+1)
		if sep < len(s) && s[sep] == ':' {
			return true
		}
	}
	// Protect already-applied pseudonym prefixes such as "host#...", "proxy#...", "fakeip:...", "pubdns:...".
	if end < len(s) && (s[end] == '#' || s[end] == ':') {
		token := strings.ToLower(s[pos : end+1])
		if slices.Contains(pseudonymPrefixes, token) {
			return true
		}
	}
	return false
}

func replaceAllFoldASCII(s, old, repl string) string {
	n := len(old)
	if n == 0 || len(s) < n {
		return s
	}
	alphaOnly := isASCIIAlphaOnly(old)
	wordBound := needsLiteralWordBoundary(old)
	firstLower := asciiLower(old[0])
	var b strings.Builder
	start := 0
	for i := 0; i <= len(s)-n; {
		if asciiLower(s[i]) == firstLower {
			matched := true
			for j := 1; j < n; j++ {
				if asciiLower(s[i+j]) != asciiLower(old[j]) {
					matched = false
					break
				}
			}
			if matched {
				if alphaOnly && isProtectedKeyName(s, i, n) {
					matched = false
				} else if wordBound {
					if (i > 0 && isAlphaNum(s[i-1])) || (i+n < len(s) && isAlphaNum(s[i+n])) {
						matched = false
					} else if isSafeLogLevelValue(s, i, n) {
						matched = false
					}
				}
			}
			if matched {
				if b.Cap() == 0 {
					b.Grow(len(s))
				}
				b.WriteString(s[start:i])
				b.WriteString(repl)
				i += n
				start = i
				continue
			}
		}
		i++
	}
	if start == 0 {
		return s
	}
	b.WriteString(s[start:])
	return b.String()
}

func replaceAllFold(s, old, repl string) string {
	if old == "" || s == "" {
		return s
	}
	if isASCII(old) {
		return replaceAllFoldASCII(s, old, repl)
	}
	// Non-ASCII literal: match rune-by-rune with strings.EqualFold so variable-length
	// Unicode case folding elsewhere in the log cannot degrade matching.
	oldRunes := []rune(old)
	sRunes := []rune(s)
	n := len(oldRunes)
	if len(sRunes) < n {
		return s
	}
	var b strings.Builder
	start := 0
	for i := 0; i <= len(sRunes)-n; {
		if strings.EqualFold(string(sRunes[i:i+n]), old) {
			if b.Cap() == 0 {
				b.Grow(len(s))
			}
			b.WriteString(string(sRunes[start:i]))
			b.WriteString(repl)
			i += n
			start = i
			continue
		}
		i++
	}
	if start == 0 {
		return s
	}
	b.WriteString(string(sRunes[start:]))
	return b.String()
}

func isLoopbackLiteral(s string) bool {
	candidate := strings.TrimSpace(s)
	if candidate == "" {
		return false
	}
	if host, port, err := net.SplitHostPort(candidate); err == nil {
		if port == "" {
			return false
		}
		if _, parseErr := strconv.ParseUint(port, 10, 16); parseErr != nil {
			return false
		}
		candidate = host
	}
	if len(candidate) >= 2 && candidate[0] == '[' && candidate[len(candidate)-1] == ']' {
		candidate = candidate[1 : len(candidate)-1]
	}
	if strings.EqualFold(candidate, "localhost") {
		return true
	}
	addr, err := netip.ParseAddr(candidate)
	if err != nil {
		return false
	}
	return addr.IsLoopback() || addr.IsUnspecified()
}
