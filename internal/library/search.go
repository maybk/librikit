package library

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"librikit/internal/apperr"
	"librikit/internal/storage"
)

const (
	maxSearchLineBytes    = 4 * 1024 * 1024
	maxChapterCountCap    = 5000
	snippetBeforeMaxRunes = 20
	snippetMatchMaxRunes  = 80
	snippetAfterMaxRunes  = 44
	searchCancelCheckMask = 511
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

// SearchBook 在受管书籍当前活跃章节（含标题与正文，不含回收站）内执行按需流式只读搜索。
func (m *Manager) SearchBook(
	ctx context.Context,
	bookID string,
	req BookSearchRequest,
) (BookSearchResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return BookSearchResult{}, apperr.Wrap(apperr.CodeCanceled, "search canceled", err)
	}
	if len(req.Query) > MaxSearchQueryBytes {
		return BookSearchResult{}, apperr.New(apperr.CodeRuleTooLong, "search query too long")
	}

	var matcher *lineMatcher
	if req.Query != "" {
		compiled, err := compileLineMatcher(req.Query, req.MatchCase, req.Regex)
		if err != nil {
			return BookSearchResult{}, err
		}
		matcher = compiled
	}

	unlock, err := m.rlockBook(bookID)
	if err != nil {
		return BookSearchResult{}, err
	}
	defer unlock()

	state, err := m.loadStateLocked(bookID)
	if err != nil {
		return BookSearchResult{}, err
	}
	res := BookSearchResult{
		BookID:       bookID,
		BookRevision: state.Book.Revision,
		Query:        req.Query,
		Groups:       []BookSearchChapterGroup{},
	}
	if req.Query == "" {
		return res, nil
	}

	dir, err := m.bookDir(bookID)
	if err != nil {
		return BookSearchResult{}, err
	}

	maxMatches := req.MaxMatches
	if maxMatches <= 0 {
		maxMatches = DefaultSearchMaxMatches
	} else if maxMatches > HardSearchMaxMatches {
		maxMatches = HardSearchMaxMatches
	}
	singleChapter := req.ChapterID != ""
	maxPerChapter := DefaultSearchMaxPerChapter
	if singleChapter {
		maxPerChapter = maxMatches
	}

	br := bufio.NewReaderSize(nil, 64*1024)
	var lineBuf bytes.Buffer

	chapters := state.Outline.Chapters
	if singleChapter {
		idx := findChapterIndex(chapters, req.ChapterID)
		if idx < 0 {
			return BookSearchResult{}, apperr.New(apperr.CodeNotFound, "chapter not found").WithParam("chapterId", req.ChapterID)
		}
		if _, err := searchOneChapter(ctx, dir, chapters[idx], idx, matcher, maxMatches, maxPerChapter, br, &lineBuf, &res); err != nil {
			return BookSearchResult{}, err
		}
		if res.TotalMatches > res.ReturnedMatches {
			res.Truncated = true
		}
		return res, nil
	}

	for idx, ch := range chapters {
		if err := ctx.Err(); err != nil {
			return BookSearchResult{}, apperr.Wrap(apperr.CodeCanceled, "search canceled", err)
		}
		budgetExhausted, err := searchOneChapter(ctx, dir, ch, idx, matcher, maxMatches, maxPerChapter, br, &lineBuf, &res)
		if err != nil {
			return BookSearchResult{}, err
		}
		if budgetExhausted {
			res.Truncated = true
			break
		}
	}
	if res.TotalMatches > res.ReturnedMatches {
		res.Truncated = true
	}
	return res, nil
}

func searchOneChapter(
	ctx context.Context,
	bookDir string,
	ch ChapterEntry,
	chIdx int,
	matcher *lineMatcher,
	maxMatches int,
	maxPerChapter int,
	br *bufio.Reader,
	lineBuf *bytes.Buffer,
	res *BookSearchResult,
) (budgetExhausted bool, err error) {
	var group *BookSearchChapterGroup
	ensureGroup := func() *BookSearchChapterGroup {
		if group == nil {
			res.Groups = append(res.Groups, BookSearchChapterGroup{
				ChapterID:    ch.ID,
				ChapterTitle: ch.Title,
				ChapterIndex: chIdx,
				Matches:      []BookSearchMatch{},
			})
			res.MatchedChapters++
			group = &res.Groups[len(res.Groups)-1]
		}
		return group
	}

	chapterCountCap := max(maxPerChapter, maxChapterCountCap)
	recordMatches := func(lineNo int, inTitle bool, text string, spans [][2]int) (stopChapter bool, stopAll bool) {
		for col, span := range spans {
			if res.ReturnedMatches >= maxMatches {
				res.Truncated = true
				return true, true
			}
			g := ensureGroup()
			if g.TotalInBook >= chapterCountCap {
				res.Truncated = true
				return true, false
			}
			g.TotalInBook++
			res.TotalMatches++
			if len(g.Matches) < maxPerChapter {
				before, matchText, after := buildSnippet(text, span[0], span[1])
				g.Matches = append(g.Matches, BookSearchMatch{
					ChapterID: ch.ID,
					Line:      lineNo,
					InTitle:   inTitle,
					Before:    before,
					Match:     matchText,
					After:     after,
					MatchCol:  col,
				})
				res.ReturnedMatches++
			}
		}
		return false, false
	}

	if ch.HasTitleLine && ch.Title != "" {
		if spans := matcher.findAll(ch.Title); len(spans) > 0 {
			if stopCh, stopAll := recordMatches(-1, true, ch.Title, spans); stopAll || stopCh {
				return stopAll, nil
			}
		}
	}

	chPath, err := chapterFilePath(bookDir, ch.ID)
	if err != nil {
		return false, err
	}
	f, info, err := storage.OpenRegularFileNoFollow(chPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, apperr.Wrap(apperr.CodeInternal, "open chapter for search", err)
	}
	defer func() { _ = f.Close() }()
	if info.Size() == 0 {
		return false, nil
	}

	br.Reset(f)
	defer br.Reset(nil)
	lineNo := 0
	for {
		if lineNo&searchCancelCheckMask == 0 {
			if err := ctx.Err(); err != nil {
				return false, apperr.Wrap(apperr.CodeCanceled, "search canceled", err)
			}
		}
		line, eof, readErr := readBoundedLine(br, lineBuf, maxSearchLineBytes)
		if readErr != nil {
			return false, apperr.Wrap(apperr.CodeInternal, "read chapter for search", readErr)
		}
		if eof && line == "" {
			break
		}
		if spans := matcher.findAll(line); len(spans) > 0 {
			if stopCh, stopAll := recordMatches(lineNo, false, line, spans); stopAll || stopCh {
				return stopAll, nil
			}
		}
		lineNo++
		if eof {
			break
		}
	}
	return false, nil
}

func readBoundedLine(br *bufio.Reader, buf *bytes.Buffer, maxBytes int) (line string, eof bool, err error) {
	buf.Reset()
	sawAny := false
	exceeded := false
	for {
		frag, readErr := br.ReadSlice('\n')
		if len(frag) > 0 {
			sawAny = true
			if !exceeded {
				if buf.Len()+len(frag) <= maxBytes {
					buf.Write(frag)
				} else {
					remain := maxBytes - buf.Len()
					if remain > 0 {
						buf.Write(frag[:remain])
					}
					exceeded = true
				}
			}
		}
		if errors.Is(readErr, bufio.ErrBufferFull) {
			continue
		}
		if errors.Is(readErr, io.EOF) {
			eof = true
			break
		}
		if readErr != nil {
			return "", false, readErr
		}
		break
	}
	if !sawAny {
		return "", true, nil
	}
	raw := buf.Bytes()
	if len(raw) > 0 && raw[len(raw)-1] == '\n' {
		raw = raw[:len(raw)-1]
	}
	if len(raw) > 0 && raw[len(raw)-1] == '\r' {
		raw = raw[:len(raw)-1]
	}
	if exceeded {
		raw = trimTrailingPartialUTF8(raw)
	}
	return string(raw), eof, nil
}

func trimTrailingPartialUTF8(b []byte) []byte {
	for len(b) > 0 && !utf8.Valid(b[max(0, len(b)-4):]) {
		b = b[:len(b)-1]
	}
	return b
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
