package redact

import (
	"regexp"
	"strings"
)

var (
	macHomePathPattern = regexp.MustCompile(`(/Users/)([^/\r\n"',;\)\]\}\\]+)`)
	linHomePathPattern = regexp.MustCompile(`(/home/)([^/\r\n"',;\)\]\}\\]+)`)
	winHomePathPattern = regexp.MustCompile(`(?i)([A-Z]:(?:\\+|/)Users(?:\\+|/))([^\\/\r\n"',;\)\]\}\\]+)`)
	safeHomeDirNames   = map[string]struct{}{
		"shared":       {},
		"guest":        {},
		"public":       {},
		"default":      {},
		"default user": {},
		"all users":    {},
		"[redacted]":   {},
	}
)

// UserPaths masks local OS account usernames in macOS (/Users/<name>/), Linux (/home/<name>/),
// and Windows (C:\Users\<name>\, C:/Users/<name>/, and JSON-escaped C:\\Users\\<name>\\) paths.
func UserPaths(text string) string {
	if text == "" {
		return ""
	}
	maskWithLeftBoundary := func(re *regexp.Regexp, in string, requirePathBoundary bool) string {
		matches := re.FindAllStringSubmatchIndex(in, -1)
		if len(matches) == 0 {
			return in
		}
		var b strings.Builder
		cursor := 0
		for _, m := range matches {
			matchStart, matchEnd := m[0], m[1]
			if matchStart < cursor {
				continue
			}
			if requirePathBoundary && !hasValidUnixPathLeftBoundary(in, matchStart) {
				continue
			}
			if !requirePathBoundary && !hasValidWindowsPathLeftBoundary(in, matchStart) {
				continue
			}
			segStart, segEnd := m[4], m[5]
			// Allow spaces inside a username ONLY when the segment is closed by a trailing path
			// separator (e.g., C:\Users\John Doe\AppData or /Users/John Doe/Library); otherwise
			// stop at the first whitespace so prose after a bare /Users/alice path is preserved.
			followedBySep := segEnd < len(in) && (in[segEnd] == '/' || in[segEnd] == '\\')
			if !followedBySep {
				if ws := strings.IndexAny(in[segStart:segEnd], " \t"); ws >= 0 {
					segEnd = segStart + ws
					matchEnd = segEnd
				}
			}
			user := in[segStart:segEnd]
			if user == "" || strings.HasPrefix(in[segStart:], LiteralMask) {
				continue
			}
			if _, safe := safeHomeDirNames[strings.ToLower(strings.TrimSpace(user))]; safe {
				continue
			}
			if b.Cap() == 0 {
				b.Grow(len(in))
			}
			b.WriteString(in[cursor:m[3]])
			b.WriteString(LiteralMask)
			cursor = matchEnd
		}
		if cursor == 0 {
			return in
		}
		b.WriteString(in[cursor:])
		return b.String()
	}
	out := maskWithLeftBoundary(macHomePathPattern, text, true)
	out = maskWithLeftBoundary(linHomePathPattern, out, true)
	out = maskWithLeftBoundary(winHomePathPattern, out, false)
	return out
}

func hasValidUnixPathLeftBoundary(in string, matchStart int) bool {
	if matchStart == 0 {
		return true
	}
	if isPathPrefixBoundary(in[matchStart-1]) {
		return true
	}
	// Escaped newline/tab inside slog quoted strings: "...\n/Users/alice"
	if matchStart >= 2 && in[matchStart-2] == '\\' && (in[matchStart-1] == 'n' || in[matchStart-1] == 'r' || in[matchStart-1] == 't') {
		return true
	}
	// file:///Users/alice or file:///home/alice
	if matchStart >= 7 && strings.EqualFold(in[matchStart-7:matchStart], "file://") {
		return true
	}
	// macOS APFS real volume path: /System/Volumes/Data/Users/alice
	const apfsPrefix = "/System/Volumes/Data"
	if matchStart >= len(apfsPrefix) && strings.HasSuffix(in[:matchStart], apfsPrefix) {
		return true
	}
	return false
}

func hasValidWindowsPathLeftBoundary(in string, matchStart int) bool {
	if matchStart == 0 {
		return true
	}
	if matchStart >= 2 && in[matchStart-2] == '\\' && (in[matchStart-1] == 'n' || in[matchStart-1] == 'r' || in[matchStart-1] == 't') {
		return true
	}
	return !isAlphaNum(in[matchStart-1])
}

func isPathPrefixBoundary(c byte) bool {
	switch c {
	case ' ', '\t', '\n', '\r', '"', '\'', '`', '=', ':', '(', '[', '{', ',', ';', '<':
		return true
	default:
		return false
	}
}
