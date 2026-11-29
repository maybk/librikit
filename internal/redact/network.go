package redact

import "strings"

var safeSourceEnumValues = map[string]struct{}{
	"user":    {},
	"system":  {},
	"engine":  {},
	"desktop": {},
	"helper":  {},
}

// NetworkTargetKey reports whether a diagnostic log attribute carries a proxy server address or connection target.
func NetworkTargetKey(name string) bool {
	switch normalizedAttrKey(name) {
	case "host", "target_ip", "target_host", "remote_dns_server", "upstream_host",
		"proxy_addr", "peer_addr", "dns_server", "qname",
		"source", "source_addr", "local_addr", "listen_addr6":
		return true
	default:
		return false
	}
}

// ProxyHostKey reports whether a structured attribute carries an upstream proxy host/address.
func ProxyHostKey(name string) bool {
	switch normalizedAttrKey(name) {
	case "proxy_addr", "host":
		return true
	default:
		return false
	}
}

// NetworkTargets masks non-loopback proxy host and connection target attributes (host=, target_ip=, target_host=, etc.) in log lines.
func NetworkTargets(text string) string {
	return NetworkTargetsWith(text, nil)
}

// NetworkTargetsWith masks non-loopback proxy host and connection target attributes using a custom
// replacer callback (e.g., an export-scoped NetworkPseudonymizer). Passing nil falls back to LiteralMask.
func NetworkTargetsWith(text string, replacer func(key, rawVal string) string) string {
	if text == "" {
		return ""
	}
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	for i, line := range lines {
		lines[i] = redactNetworkTargetKV(line, replacer)
	}
	return strings.Join(lines, "\n")
}

func maskNetworkTargetValue(key, rawVal string, replacer func(key, rawVal string) string) string {
	if isSafeNetworkTargetValue(key, rawVal) {
		return rawVal
	}
	if replacer != nil {
		if masked := replacer(key, rawVal); masked != "" {
			return masked
		}
	}
	return LiteralMask
}

func isSafeNetworkTargetValue(key, rawVal string) bool {
	if rawVal == "" || rawVal == LiteralMask || isLoopbackLiteral(rawVal) {
		return true
	}
	if strings.EqualFold(strings.TrimSpace(key), "source") {
		if _, ok := safeSourceEnumValues[strings.ToLower(strings.TrimSpace(rawVal))]; ok {
			return true
		}
	}
	return false
}

func redactNetworkTargetKV(line string, replacer func(key, rawVal string) string) string {
	if line == "" {
		return ""
	}
	var out strings.Builder
	out.Grow(len(line))
	n := len(line)
	i := 0
	for i < n {
		var (
			keyStart = i
			keyEnd   int
			key      string
			isJSON   bool
		)
		if line[i] == '\\' && i+2 < n && line[i+1] == '"' {
			end, ok := consumeIdentInEscapedQuotes(line, i+2)
			if !ok {
				out.WriteByte(line[i])
				i++
				continue
			}
			key = line[i+2 : end]
			keyEnd = end + 2 // skip \"
			isJSON = true
		} else if (line[i] == '"' || line[i] == '\'') && i+1 < n {
			quote := line[i]
			end, ok := consumeIdentInQuotes(line, i+1, quote)
			if !ok {
				out.WriteByte(line[i])
				i++
				continue
			}
			key = line[i+1 : end]
			keyEnd = end + 1
			isJSON = true
		} else if isIdentByte(line[i]) && (i == 0 || !isIdentByte(line[i-1])) {
			end := i + 1
			for end < n && isIdentByte(line[end]) {
				end++
			}
			key = line[i:end]
			keyEnd = end
		} else {
			out.WriteByte(line[i])
			i++
			continue
		}

		sepIdx := keyEnd
		if isJSON {
			sepIdx = skipHorizontalSpace(line, keyEnd)
		}
		if !NetworkTargetKey(key) || sepIdx >= n || (line[sepIdx] != ':' && line[sepIdx] != '=') {
			out.WriteString(line[keyStart:keyEnd])
			i = keyEnd
			continue
		}
		if line[sepIdx] == ':' && strings.HasPrefix(line[sepIdx:], "://") {
			out.WriteString(line[keyStart : sepIdx+3])
			i = sepIdx + 3
			continue
		}
		valStart := sepIdx + 1
		if isJSON || line[sepIdx] == ':' {
			valStart = skipHorizontalSpace(line, valStart)
		}
		out.WriteString(line[keyStart:valStart])
		if valStart >= n {
			break
		}
		if line[valStart] == '\\' && valStart+1 < n && line[valStart+1] == '"' {
			valEnd, closed := scanEscapedQuotedEnd(line, valStart+2)
			rawEnd := valEnd
			if closed {
				rawEnd = valEnd - 2
			}
			rawVal := line[valStart+2 : rawEnd]
			out.WriteString(`\"`)
			out.WriteString(maskNetworkTargetValue(key, rawVal, replacer))
			if closed {
				out.WriteString(`\"`)
			}
			i = valEnd
			continue
		}
		if line[valStart] == '"' || line[valStart] == '\'' {
			quote := line[valStart]
			valEnd, closed := scanQuotedEnd(line, valStart+1, quote)
			rawEnd := valEnd
			if closed {
				rawEnd = valEnd - 1
			}
			rawVal := line[valStart+1 : rawEnd]
			out.WriteByte(quote)
			out.WriteString(maskNetworkTargetValue(key, rawVal, replacer))
			if closed {
				out.WriteByte(quote)
			}
			i = valEnd
			continue
		}
		valEnd := scanNetworkTargetUnquotedValueEnd(line, valStart)
		rawVal := line[valStart:valEnd]
		out.WriteString(maskNetworkTargetValue(key, rawVal, replacer))
		i = valEnd
	}
	return out.String()
}

// scanNetworkTargetUnquotedValueEnd 扫描非引号网络目标值，允许成对 IPv6 字面量（如 [::1]:53 或 [2001:db8::1]:443）。
func scanNetworkTargetUnquotedValueEnd(s string, pos int) int {
	inBracket := false
	for pos < len(s) {
		c := s[pos]
		if inBracket {
			if c == ']' {
				inBracket = false
				pos++
				continue
			}
			switch c {
			case ' ', '\t', '"', '\'', ';', ',', ')', '\\':
				return pos
			}
			pos++
			continue
		}
		if c == '[' {
			inBracket = true
			pos++
			continue
		}
		switch c {
		case ' ', '\t', '&', ';', ',', '"', '\'', ')', ']', '}', '\\':
			return pos
		}
		pos++
	}
	return len(s)
}
