package library

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"unicode/utf8"

	"librikit/internal/apperr"
	"librikit/internal/storage"
)

const (
	maxSearchLineBytes    = 4 * 1024 * 1024
	maxChapterCountCap    = 5000
	searchCancelCheckMask = 511
)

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
		cursor := utf16Cursor{text: text}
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
				startUTF16 := cursor.advanceTo(span[0])
				endUTF16 := cursor.advanceTo(span[1])
				before, matchText, after := buildSnippet(text, span[0], span[1])
				g.Matches = append(g.Matches, BookSearchMatch{
					ChapterID: ch.ID,
					Line:      lineNo,
					InTitle:   inTitle,
					Before:    before,
					Match:     matchText,
					After:     after,
					MatchCol:  col,
					Start:     startUTF16,
					End:       endUTF16,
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
