package library

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"librikit/internal/apperr"
)

const (
	snippetBeforeMaxRunes = 20
	snippetMatchMaxRunes  = 80
	snippetAfterMaxRunes  = 44
)

type lineMatcher struct {
	literal      string
	lowerLiteral string
	asciiOnly    bool
	matchCase    bool
	isRegex      bool
	re           *regexp.Regexp
}

func compileLineMatcher(query string, matchCase, isRegex bool) (*lineMatcher, error) {
	if isRegex {
		if !matchCase {
			// 先校验原式合法性，避免如 "a)(b" 经 "(?i:...)" 包裹后发生括号逃逸误编译。
			if _, err := regexp.Compile(query); err != nil {
				return nil, apperr.Wrap(apperr.CodeRuleInvalidRegex, "invalid search regex", err)
			}
			query = "(?i:" + query + ")"
		}
		re, err := regexp.Compile(query)
		if err != nil {
			return nil, apperr.Wrap(apperr.CodeRuleInvalidRegex, "invalid search regex", err)
		}
		return &lineMatcher{matchCase: matchCase, isRegex: true, re: re}, nil
	}
	if matchCase || hasNoCaseFold(query) {
		return &lineMatcher{literal: query, matchCase: true}, nil
	}
	if isASCII(query) {
		return &lineMatcher{literal: query, lowerLiteral: strings.ToLower(query), asciiOnly: true}, nil
	}
	re, err := regexp.Compile("(?i:" + regexp.QuoteMeta(query) + ")")
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeRuleInvalidRegex, "compile literal regex", err)
	}
	return &lineMatcher{literal: query, re: re}, nil
}

// findAll 在单行文本中返回所有非空匹配区间（字节半开区间），内置零宽推进防死循环。
func (m *lineMatcher) findAll(line string) [][2]int {
	if line == "" {
		return nil
	}
	if m.re == nil {
		if m.matchCase {
			return findAllExact(line, m.literal)
		}
		if m.asciiOnly {
			return findAllASCIIFold(line, m.lowerLiteral)
		}
	}
	var out [][2]int
	offset := 0
	for offset <= len(line) {
		loc := m.re.FindStringIndex(line[offset:])
		if loc == nil {
			break
		}
		start := offset + loc[0]
		end := offset + loc[1]
		if end == start {
			if start >= len(line) {
				break
			}
			_, size := utf8.DecodeRuneInString(line[start:])
			offset = start + max(size, 1)
			continue
		}
		out = append(out, [2]int{start, end})
		offset = end
	}
	return out
}

// replaceAll 替换单行内的全部非空匹配；字面量模式纯按原文替换，正则模式支持 $1/$2/${name} 捕获组展开。
func (m *lineMatcher) replaceAll(line, replacement string) (string, int) {
	if line == "" {
		return line, 0
	}
	if !m.isRegex {
		spans := m.findAll(line)
		if len(spans) == 0 {
			return line, 0
		}
		var sb strings.Builder
		sb.Grow(len(line) + len(spans)*max(0, len(replacement)-len(m.literal)))
		pos := 0
		changed := 0
		for _, sp := range spans {
			sb.WriteString(line[pos:sp[0]])
			sb.WriteString(replacement)
			if line[sp[0]:sp[1]] != replacement {
				changed++
			}
			pos = sp[1]
		}
		sb.WriteString(line[pos:])
		if changed == 0 {
			return line, 0
		}
		return sb.String(), changed
	}
	return m.replaceRegex(line, -1, replacement)
}

// replaceNth 仅替换单行中第 targetCol 个（0-based，与 SearchBook 的 MatchCol 严格一致）非空匹配。
func (m *lineMatcher) replaceNth(line string, targetCol int, replacement string) (string, bool) {
	if line == "" || targetCol < 0 {
		return line, false
	}
	if !m.isRegex {
		spans := m.findAll(line)
		if targetCol >= len(spans) {
			return line, false
		}
		sp := spans[targetCol]
		if line[sp[0]:sp[1]] == replacement {
			return line, false
		}
		var sb strings.Builder
		sb.Grow(len(line) - (sp[1] - sp[0]) + len(replacement))
		sb.WriteString(line[:sp[0]])
		sb.WriteString(replacement)
		sb.WriteString(line[sp[1]:])
		return sb.String(), true
	}
	next, count := m.replaceRegex(line, targetCol, replacement)
	return next, count > 0
}

// replaceRegex 复用与 findAll 完全一致的零宽跳过规则，保证 MatchCol 与正则分组展开严格对齐。
func (m *lineMatcher) replaceRegex(line string, targetCol int, replacement string) (string, int) {
	var sb strings.Builder
	pos := 0
	offset := 0
	col := 0
	changed := 0

	for offset <= len(line) {
		sub := m.re.FindStringSubmatchIndex(line[offset:])
		if sub == nil {
			break
		}
		start := offset + sub[0]
		end := offset + sub[1]
		if end == start {
			if start >= len(line) {
				break
			}
			_, size := utf8.DecodeRuneInString(line[start:])
			offset = start + max(size, 1)
			continue
		}
		if targetCol < 0 || col == targetCol {
			for k := range sub {
				if sub[k] >= 0 {
					sub[k] += offset
				}
			}
			repStr := expandRegexTemplate(m.re, replacement, line, sub)
			if repStr != line[start:end] {
				if changed == 0 {
					sb.Grow(len(line))
				}
				sb.WriteString(line[pos:start])
				sb.WriteString(repStr)
				pos = end
				changed++
			}
			if targetCol >= 0 {
				break
			}
		}
		col++
		offset = end
	}
	if changed == 0 {
		return line, 0
	}
	sb.WriteString(line[pos:])
	return sb.String(), changed
}

// expandRegexTemplate 按编辑/前端一致语义展开正则替换模板：
// 支持 $$、$&、$0..$N（仅解析 ASCII 数字，避免 "$1门" 被 Go 标准 ExpandString 误吞汉字为组名）、
// ${N}/${name} 与 $name（已声明命名组）。
func expandRegexTemplate(re *regexp.Regexp, tmpl, src string, sub []int) string {
	if !strings.ContainsRune(tmpl, '$') {
		return tmpl
	}
	groupCount := len(sub) / 2
	var out strings.Builder
	out.Grow(len(tmpl))

	writeGroup := func(idx int) {
		if idx < 0 || idx >= groupCount {
			return
		}
		s, e := sub[2*idx], sub[2*idx+1]
		if s >= 0 && e >= s {
			out.WriteString(src[s:e])
		}
	}

	for i := 0; i < len(tmpl); {
		if tmpl[i] != '$' || i+1 >= len(tmpl) {
			out.WriteByte(tmpl[i])
			i++
			continue
		}
		next := tmpl[i+1]
		switch {
		case next == '$':
			out.WriteByte('$')
			i += 2
		case next == '&':
			writeGroup(0)
			i += 2
		case next == '{':
			closeIdx := strings.IndexByte(tmpl[i+2:], '}')
			if closeIdx <= 0 {
				out.WriteByte('$')
				i++
				continue
			}
			key := tmpl[i+2 : i+2+closeIdx]
			if idx, ok := parseASCIIGroupIndex(key); ok && idx < groupCount {
				writeGroup(idx)
				i += 3 + closeIdx
				continue
			}
			if idx := re.SubexpIndex(key); idx >= 0 {
				writeGroup(idx)
				i += 3 + closeIdx
				continue
			}
			out.WriteString(tmpl[i : i+3+closeIdx])
			i += 3 + closeIdx
		case next >= '0' && next <= '9':
			end := i + 2
			for end < len(tmpl) && tmpl[end] >= '0' && tmpl[end] <= '9' {
				end++
			}
			digits := tmpl[i+1 : end]
			matchedLen := 0
			matchedIdx := -1
			for l := len(digits); l > 0; l-- {
				if idx, ok := parseASCIIGroupIndex(digits[:l]); ok && idx < groupCount {
					matchedLen = l
					matchedIdx = idx
					break
				}
			}
			if matchedLen > 0 {
				writeGroup(matchedIdx)
				out.WriteString(digits[matchedLen:])
			} else {
				out.WriteByte('$')
				out.WriteString(digits)
			}
			i = end
		case isASCIIIdentStart(next):
			end := i + 2
			for end < len(tmpl) && isASCIIIdentPart(tmpl[end]) {
				end++
			}
			name := tmpl[i+1 : end]
			if idx := re.SubexpIndex(name); idx >= 0 {
				writeGroup(idx)
			} else {
				out.WriteString(tmpl[i:end])
			}
			i = end
		default:
			out.WriteByte('$')
			i++
		}
	}
	return out.String()
}

func parseASCIIGroupIndex(s string) (int, bool) {
	if s == "" || len(s) > 4 {
		return 0, false
	}
	n := 0
	for i := range len(s) {
		c := s[i]
		if c < '0' || c > '9' {
			return 0, false
		}
		n = n*10 + int(c-'0')
	}
	return n, true
}

func isASCIIIdentStart(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || b == '_'
}

func isASCIIIdentPart(b byte) bool {
	return isASCIIIdentStart(b) || (b >= '0' && b <= '9')
}

func findAllExact(line, needle string) [][2]int {
	if needle == "" || len(line) < len(needle) {
		return nil
	}
	var out [][2]int
	offset := 0
	for offset <= len(line)-len(needle) {
		idx := strings.Index(line[offset:], needle)
		if idx < 0 {
			break
		}
		start := offset + idx
		end := start + len(needle)
		out = append(out, [2]int{start, end})
		offset = end
	}
	return out
}

func findAllASCIIFold(line, lowerNeedle string) [][2]int {
	nLen := len(lowerNeedle)
	if nLen == 0 || len(line) < nLen {
		return nil
	}
	var out [][2]int
	first := lowerNeedle[0]
	for i := 0; i <= len(line)-nLen; {
		if asciiLowerByte(line[i]) != first {
			i++
			continue
		}
		matched := true
		for j := 1; j < nLen; j++ {
			if asciiLowerByte(line[i+j]) != lowerNeedle[j] {
				matched = false
				break
			}
		}
		if matched {
			out = append(out, [2]int{i, i + nLen})
			i += nLen
			continue
		}
		i++
	}
	return out
}

func asciiLowerByte(b byte) byte {
	if b >= 'A' && b <= 'Z' {
		return b + ('a' - 'A')
	}
	return b
}

func isASCII(s string) bool {
	for i := range len(s) {
		if s[i] >= utf8.RuneSelf {
			return false
		}
	}
	return true
}

// hasNoCaseFold 判断字符串是否不含任何可大小写折叠的字符（如纯汉字、数字与标点），
// 满足时忽略大小写等价于精确子串匹配，可直接走零分配快路径。
func hasNoCaseFold(s string) bool {
	for _, r := range s {
		if unicode.SimpleFold(r) != r {
			return false
		}
	}
	return true
}

// utf16Cursor 在单行内单调推进 UTF-8 字节偏移并换算为 UTF-16 码元偏移，供前端直接切片高亮。
type utf16Cursor struct {
	text     string
	bytePos  int
	utf16Pos int
}

func (c *utf16Cursor) advanceTo(targetByte int) int {
	for c.bytePos < targetByte && c.bytePos < len(c.text) {
		r, size := utf8.DecodeRuneInString(c.text[c.bytePos:])
		c.bytePos += size
		if r > 0xffff {
			c.utf16Pos += 2
		} else {
			c.utf16Pos++
		}
	}
	return c.utf16Pos
}

func buildSnippet(line string, start, end int) (before, matchText, after string) {
	rawBefore := strings.TrimLeftFunc(line[:start], unicode.IsSpace)
	before, beforeClipped := takeLastRunes(rawBefore, snippetBeforeMaxRunes)
	if beforeClipped {
		before = "…" + before
	}

	rawMatch := line[start:end]
	matchText, matchClipped := takeFirstRunes(rawMatch, snippetMatchMaxRunes)
	if matchClipped {
		matchText += "…"
	}

	rawAfter := strings.TrimRightFunc(line[end:], unicode.IsSpace)
	after, afterClipped := takeFirstRunes(rawAfter, snippetAfterMaxRunes)
	if afterClipped {
		after += "…"
	}
	return before, matchText, after
}

func takeFirstRunes(s string, limit int) (string, bool) {
	if limit <= 0 || s == "" {
		return "", s != ""
	}
	for count, idx := 0, 0; idx < len(s); count++ {
		if count == limit {
			return s[:idx], true
		}
		_, size := utf8.DecodeRuneInString(s[idx:])
		idx += size
	}
	return s, false
}

func takeLastRunes(s string, limit int) (string, bool) {
	if limit <= 0 || s == "" {
		return "", s != ""
	}
	skip := utf8.RuneCountInString(s) - limit
	if skip <= 0 {
		return s, false
	}
	for count, idx := 0, 0; idx < len(s); count++ {
		if count == skip {
			return s[idx:], true
		}
		_, size := utf8.DecodeRuneInString(s[idx:])
		idx += size
	}
	return s, false
}
