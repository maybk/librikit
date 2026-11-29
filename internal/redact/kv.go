package redact

import "strings"

func redactStandaloneAssignment(line string) (string, bool) {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || strings.HasPrefix(trimmed, "#") {
		return "", false
	}
	prefix, rhs, ok := strings.Cut(line, "=")
	if !ok {
		return "", false
	}
	key := strings.TrimSpace(prefix)
	if key == "" || strings.ContainsAny(key, " \t:()\"'{}") || !Key(key) {
		return "", false
	}
	rhsTrimmed := strings.TrimSpace(rhs)
	if strings.HasPrefix(rhsTrimmed, "\"") || strings.HasPrefix(rhsTrimmed, "'") {
		return "", false
	}
	// If the RHS contains subsequent structured key=value fields (e.g. "token=abc msg=\"ok\" code=200"),
	// fall through to scanAndRedactKV so trailing log attributes are preserved.
	if hasTrailingStructuredKV(rhsTrimmed) {
		return "", false
	}
	if strings.HasSuffix(prefix, " ") || strings.HasSuffix(prefix, "\t") {
		return strings.TrimRight(prefix, " \t") + " = " + Mask, true
	}
	return prefix + "=" + Mask, true
}

func hasTrailingStructuredKV(rhs string) bool {
	inSpace := false
	for i := 0; i < len(rhs); i++ {
		c := rhs[i]
		if c == ' ' || c == '\t' {
			inSpace = true
			continue
		}
		if inSpace && isIdentByte(c) {
			j := i + 1
			for j < len(rhs) && isIdentByte(rhs[j]) {
				j++
			}
			if j < len(rhs) && rhs[j] == '=' {
				return true
			}
			i = j - 1
		}
		inSpace = false
	}
	return false
}

func scanAndRedactKV(line string) string {
	var b strings.Builder
	n := len(line)
	lastCopy := 0
	i := 0

	for i < n {
		var (
			keyStart     = i
			keyEnd       int
			keyName      string
			quotedKey    bool
			escapedQuote bool
		)

		if line[i] == '\\' && i+2 < n && line[i+1] == '"' {
			end, ok := consumeIdentInEscapedQuotes(line, i+2)
			if !ok {
				i++
				continue
			}
			quotedKey = true
			escapedQuote = true
			keyName = line[i+2 : end]
			keyEnd = end + 2
		} else if (line[i] == '"' || line[i] == '\'') && i+1 < n {
			quote := line[i]
			end, ok := consumeIdentInQuotes(line, i+1, quote)
			if !ok {
				i++
				continue
			}
			quotedKey = true
			keyName = line[i+1 : end]
			keyEnd = end + 1
		} else if isIdentByte(line[i]) && (i == 0 || !isIdentByte(line[i-1])) {
			end := i + 1
			for end < n && isIdentByte(line[end]) {
				end++
			}
			keyName = line[i:end]
			keyEnd = end
		} else {
			i++
			continue
		}

		// Skip horizontal whitespace before ':' or '='.
		sepIdx := skipHorizontalSpace(line, keyEnd)
		if sepIdx >= n || (line[sepIdx] != '=' && line[sepIdx] != ':') {
			i = keyEnd
			continue
		}
		if line[sepIdx] == ':' && strings.HasPrefix(line[sepIdx:], "://") {
			i = sepIdx + 3
			continue
		}
		if !Key(keyName) {
			i = sepIdx + 1
			continue
		}

		valStart := skipHorizontalSpace(line, sepIdx+1)
		b.WriteString(line[lastCopy:keyStart])

		if valStart >= n {
			if quotedKey {
				b.WriteString(line[keyStart:valStart])
			} else {
				b.WriteString(keyName)
				b.WriteString("=" + Mask)
			}
			lastCopy = n
			break
		}

		if line[valStart] == '\\' && valStart+1 < n && line[valStart+1] == '"' {
			valEnd, closed := scanEscapedQuotedEnd(line, valStart+2)
			if quotedKey {
				b.WriteString(line[keyStart:valStart])
			} else {
				b.WriteString(keyName)
				b.WriteByte('=')
			}
			b.WriteString(`\"`)
			b.WriteString(Mask)
			if closed {
				b.WriteString(`\"`)
			}
			i = valEnd
			lastCopy = valEnd
			continue
		}

		if line[valStart] == '"' || line[valStart] == '\'' {
			valQuote := line[valStart]
			valEnd, _ := scanQuotedEnd(line, valStart+1, valQuote)
			if quotedKey {
				b.WriteString(line[keyStart:valStart])
				b.WriteByte(valQuote)
				b.WriteString(Mask)
				b.WriteByte(valQuote)
			} else {
				b.WriteString(keyName)
				b.WriteByte('=')
				b.WriteByte(valQuote)
				b.WriteString(Mask)
				b.WriteByte(valQuote)
			}
			i = valEnd
			lastCopy = valEnd
			continue
		}

		if line[valStart] == '{' || line[valStart] == '[' {
			valEnd := scanStructuredContainerEnd(line, valStart, escapedQuote)
			if quotedKey {
				b.WriteString(line[keyStart:valStart])
				if escapedQuote {
					b.WriteString(`\"` + Mask + `\"`)
				} else {
					b.WriteString(`"` + Mask + `"`)
				}
			} else {
				b.WriteString(keyName)
				b.WriteString("=" + Mask)
			}
			i = valEnd
			lastCopy = valEnd
			continue
		}

		if !quotedKey && line[sepIdx] == ':' && isFullHeaderKey(keyName) {
			valEnd := scanHeaderValueEnd(line, valStart)
			b.WriteString(keyName)
			b.WriteString(": " + Mask)
			i = valEnd
			lastCopy = valEnd
			continue
		}

		valEnd := scanUnquotedValueEnd(line, valStart)
		if escapedQuote && valEnd > valStart && line[valEnd-1] == '\\' {
			valEnd--
		}
		if quotedKey {
			b.WriteString(line[keyStart:valStart])
			b.WriteString(Mask)
		} else {
			b.WriteString(keyName)
			b.WriteString("=" + Mask)
		}
		i = valEnd
		lastCopy = valEnd
	}

	if lastCopy == 0 {
		return line
	}
	b.WriteString(line[lastCopy:])
	return b.String()
}

// scanStructuredContainerEnd scans a balanced JSON object ({...}) or array ([...]) value,
// respecting both normal and JSON-escaped strings, so nested credential objects are masked whole.
func scanStructuredContainerEnd(s string, start int, escaped bool) int {
	openCh := s[start]
	closeCh := byte('}')
	if openCh == '[' {
		closeCh = ']'
	}
	depth := 0
	for i := start; i < len(s); {
		c := s[i]
		if escaped && c == '\\' && i+1 < len(s) && s[i+1] == '"' {
			end, _ := scanEscapedQuotedEnd(s, i+2)
			i = end
			continue
		}
		if !escaped && (c == '"' || c == '\'') {
			end, _ := scanQuotedEnd(s, i+1, c)
			i = end
			continue
		}
		if escaped && c == '"' {
			// Closing outer quote of the containing slog string truncates the inner container.
			return i
		}
		if c == openCh {
			depth++
		} else if c == closeCh {
			depth--
			if depth == 0 {
				return i + 1
			}
		}
		i++
	}
	return len(s)
}

func consumeIdentInQuotes(s string, start int, quote byte) (int, bool) {
	end := start
	for end < len(s) && isIdentByte(s[end]) {
		end++
	}
	if end == start || end >= len(s) || s[end] != quote {
		return 0, false
	}
	return end, true
}

func consumeIdentInEscapedQuotes(s string, start int) (int, bool) {
	end := start
	for end < len(s) && isIdentByte(s[end]) {
		end++
	}
	if end == start || end+1 >= len(s) || s[end] != '\\' || s[end+1] != '"' {
		return 0, false
	}
	return end, true
}

func scanEscapedQuotedEnd(s string, pos int) (int, bool) {
	for pos < len(s) {
		if s[pos] == '\\' {
			// Count consecutive backslashes to distinguish:
			//   \" (1)   -> closing quote of inner escaped string
			//   \\\" (3) -> escaped quote inside inner JSON string
			//   \\\\ (4) -> escaped backslash inside inner JSON string
			bs := 0
			for pos+bs < len(s) && s[pos+bs] == '\\' {
				bs++
			}
			if pos+bs < len(s) && s[pos+bs] == '"' {
				if bs%4 == 1 {
					return pos + bs + 1, true
				}
				pos += bs + 1
				continue
			}
			pos += bs
			if pos < len(s) && bs%2 == 1 {
				pos++
			}
			continue
		}
		if s[pos] == '"' {
			// Unescaped outer quote closes the containing slog attribute string.
			return pos, false
		}
		pos++
	}
	return len(s), false
}

func scanQuotedEnd(s string, pos int, quote byte) (int, bool) {
	for pos < len(s) {
		if s[pos] == '\\' {
			if pos+1 < len(s) {
				pos += 2
				continue
			}
			return len(s), false
		}
		if s[pos] == quote {
			return pos + 1, true
		}
		pos++
	}
	return len(s), false
}

func scanHeaderValueEnd(s string, pos int) int {
	for pos < len(s) {
		c := s[pos]
		if c == '\\' && pos+1 < len(s) {
			pos += 2
			continue
		}
		if c == '"' {
			// Allow inner quoted Digest/auth params like username="alice", response="deadbeef"
			// when preceded by '='; stop on an enclosing log/JSON closing quote.
			if pos > 0 && s[pos-1] == '=' {
				end, _ := scanQuotedEnd(s, pos+1, '"')
				pos = end
				continue
			}
			return pos
		}
		switch c {
		case '\'', ']', '}':
			return pos
		}
		pos++
	}
	return len(s)
}

func scanUnquotedValueEnd(s string, pos int) int {
	for pos < len(s) {
		switch s[pos] {
		case ' ', '\t', '&', ';', ',', '"', '\'', ')', ']', '}', '\\':
			return pos
		}
		pos++
	}
	return len(s)
}

func isFullHeaderKey(name string) bool {
	switch strings.ToLower(name) {
	case "authorization", "proxy-authorization", "cookie", "set-cookie", "x-api-key", "x-auth-token":
		return true
	default:
		return false
	}
}
