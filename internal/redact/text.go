// Package redact provides zero-dependency credential, token, header, and OS user-path
// masking shared across desktop logging and storage layers.
package redact

import (
	"regexp"
	"strings"
)

// Mask is the canonical replacement token for redacted credential values.
const Mask = "******"

// LiteralMask is the replacement token for redacted non-credential literals (such as OS usernames in paths).
const LiteralMask = "[REDACTED]"

var (
	uriSchemePattern    = regexp.MustCompile(`(?i)\b(?:socks5h?|socks5s|socks5-tls|socks|https?|wss?|ftp|ssh|postgres(?:ql)?|redis|mongodb(?:\+srv)?)://`)
	bearerTokenPattern  = regexp.MustCompile(`(?i)\b(bearer|basic)\s+([^\s"',;\]\}\\\(\)]+)`)
	sensitiveSubstrings = []string{
		"password",
		"passwd",
		"passphrase",
		"credential",
		"secret",
		"token",
		"cookie",
		"authorization",
		"api_key",
		"api-key",
		"apikey",
		"private_key",
		"private-key",
		"privatekey",
		"access_key",
		"access-key",
		"accesskey",
		"auth-token",
		"auth_token",
		"x-auth",
		"jwt",
		"signature",
		"session_key",
		"session-key",
		"sessionkey",
	}
	strictWordTokens = map[string]struct{}{
		"pwd": {},
		"otp": {},
	}
	contextualWordTokens = map[string]struct{}{
		"pass": {},
		"auth": {},
		"sig":  {},
	}
	timingMetricSuffixes = map[string]struct{}{
		"ms":       {},
		"us":       {},
		"ns":       {},
		"duration": {},
		"latency":  {},
	}
)

// Key reports whether an attribute or field name may carry sensitive credentials.
func Key(name string) bool {
	trimmed := strings.TrimSpace(name)
	if trimmed == "" {
		return false
	}
	lower := strings.ToLower(trimmed)
	for _, tok := range sensitiveSubstrings {
		if strings.Contains(lower, tok) {
			return true
		}
	}
	tokens := splitKeyTokens(trimmed)
	if len(tokens) == 0 {
		return false
	}
	hasContextual := false
	for _, part := range tokens {
		if _, ok := strictWordTokens[part]; ok {
			return true
		}
		if _, ok := contextualWordTokens[part]; ok {
			hasContextual = true
		}
	}
	if !hasContextual {
		return false
	}
	// Exempt explicit timing/latency telemetry keys (e.g. request_auth_ms) for contextual tokens,
	// while unconditional substrings (password/token/secret) and strict tokens (pwd/otp) stay masked.
	if len(tokens) >= 2 {
		if _, isTiming := timingMetricSuffixes[tokens[len(tokens)-1]]; isTiming {
			return false
		}
	}
	return true
}

// splitKeyTokens splits snake_case, kebab-case, dot.case, and camelCase key names into lowercase tokens.
func splitKeyTokens(name string) []string {
	var tokens []string
	start := 0
	for i := 0; i < len(name); i++ {
		c := name[i]
		if c == '_' || c == '-' || c == '.' || c == ' ' {
			if i > start {
				tokens = append(tokens, strings.ToLower(name[start:i]))
			}
			start = i + 1
			continue
		}
		if i > start && c >= 'A' && c <= 'Z' && name[i-1] >= 'a' && name[i-1] <= 'z' {
			tokens = append(tokens, strings.ToLower(name[start:i]))
			start = i
		}
	}
	if start < len(name) {
		tokens = append(tokens, strings.ToLower(name[start:]))
	}
	return tokens
}

// Text masks embedded URI credentials, HTTP auth/cookie headers, JSON fields,
// quoted slog attributes, and key-value assignments across multi-line text.
func Text(text string) string {
	if text == "" {
		return ""
	}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for i, line := range lines {
		lines[i] = redactLine(line)
	}
	return strings.Join(lines, "\n")
}

func redactLine(line string) string {
	if line == "" {
		return ""
	}
	line = redactURIs(line)
	line = redactBearerAndBasicTokens(line)
	if assigned, ok := redactStandaloneAssignment(line); ok {
		return assigned
	}
	return scanAndRedactKV(line)
}

func redactBearerAndBasicTokens(line string) string {
	matches := bearerTokenPattern.FindAllStringSubmatchIndex(line, -1)
	if len(matches) == 0 {
		return line
	}
	var b strings.Builder
	cursor := 0
	for _, m := range matches {
		scheme := line[m[2]:m[3]]
		token := line[m[4]:m[5]]
		if strings.EqualFold(scheme, "basic") && !looksLikeBasicCredential(token) {
			continue
		}
		if b.Cap() == 0 {
			b.Grow(len(line))
		}
		b.WriteString(line[cursor:m[4]])
		b.WriteString(Mask)
		cursor = m[5]
	}
	if cursor == 0 {
		return line
	}
	b.WriteString(line[cursor:])
	return b.String()
}

// looksLikeBasicCredential distinguishes Base64 HTTP Basic credentials from ordinary English prose
// (e.g., "basic auth failed" or "basic check") when no explicit Authorization header precedes it.
func looksLikeBasicCredential(token string) bool {
	if len(token) < 8 {
		return false
	}
	hasUpper, hasLower, hasDigit, hasB64Sym := false, false, false, false
	for i := 0; i < len(token); i++ {
		c := token[i]
		switch {
		case c >= 'A' && c <= 'Z':
			hasUpper = true
		case c >= 'a' && c <= 'z':
			hasLower = true
		case c >= '0' && c <= '9':
			hasDigit = true
		case c == '+' || c == '/' || c == '=' || c == '_' || c == '-':
			hasB64Sym = true
		default:
			return false
		}
	}
	if hasB64Sym || hasDigit || (hasUpper && hasLower) {
		return true
	}
	return false
}

func redactURIs(line string) string {
	matches := uriSchemePattern.FindAllStringIndex(line, -1)
	if len(matches) == 0 {
		return line
	}
	var out strings.Builder
	cursor := 0
	for _, m := range matches {
		if m[0] < cursor {
			continue
		}
		authStart := m[1]
		// Scan authority up to RFC 3986 path/query/fragment or whitespace/quotes so passwords
		// containing punctuation like ',', ';', ')', ']' before '@' are still redacted.
		scanEnd := authStart
		for scanEnd < len(line) {
			c := line[scanEnd]
			if c == '/' || c == '?' || c == '#' || c == ' ' || c == '\t' || c == '"' || c == '\'' || c == '\r' || c == '\n' {
				break
			}
			scanEnd++
		}
		rawAuthority := line[authStart:scanEnd]
		at := strings.LastIndexByte(rawAuthority, '@')
		if at > 0 {
			// Host portion after '@' stops at common surrounding delimiters.
			hostEnd := authStart + at + 1
			for hostEnd < scanEnd {
				c := line[hostEnd]
				if c == ')' || c == ']' && !strings.HasPrefix(line[authStart+at+1:], "[") || c == '}' || c == ',' || c == ';' || c == '\\' {
					break
				}
				hostEnd++
			}
			userinfo := rawAuthority[:at]
			if colon := strings.IndexByte(userinfo, ':'); colon >= 0 && colon < len(userinfo)-1 {
				out.WriteString(line[cursor : authStart+colon+1])
				out.WriteString(Mask)
				out.WriteString(line[authStart+at : hostEnd])
				cursor = hostEnd
				continue
			}
			// Single-segment token@host or token:@host (e.g., GitHub PAT in git-remote-https).
			out.WriteString(line[cursor:authStart])
			out.WriteString(Mask)
			out.WriteString(line[authStart+at : hostEnd])
			cursor = hostEnd
			continue
		}
	}
	if cursor == 0 {
		return line
	}
	out.WriteString(line[cursor:])
	return out.String()
}

func isAlphaNum(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}

func skipHorizontalSpace(s string, pos int) int {
	for pos < len(s) && (s[pos] == ' ' || s[pos] == '\t') {
		pos++
	}
	return pos
}

func isIdentByte(c byte) bool {
	return (c >= 'a' && c <= 'z') ||
		(c >= 'A' && c <= 'Z') ||
		(c >= '0' && c <= '9') ||
		c == '_' || c == '-' || c == '.'
}
