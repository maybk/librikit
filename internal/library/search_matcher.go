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
		return &lineMatcher{matchCase: matchCase, re: re}, nil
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
