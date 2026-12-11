package library

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"librikit/internal/apperr"
	"librikit/internal/storage"
	"librikit/libricore"
	"librikit/libricore/diagnose"
)

// ReadChapterWindow 按章内行边界流式分页读取单章正文（短句柄打开即关，适配三端特别是 Windows）。
func (m *Manager) ReadChapterWindow(
	bookID, chapterID string,
	fromLine, maxLines, maxBytes int,
) (ChapterWindow, error) {
	unlock, err := m.rlockBook(bookID)
	if err != nil {
		return ChapterWindow{}, err
	}
	defer unlock()

	dir, err := m.bookDir(bookID)
	if err != nil {
		return ChapterWindow{}, err
	}
	chPath, err := chapterFilePath(dir, chapterID)
	if err != nil {
		return ChapterWindow{}, err
	}
	if maxLines <= 0 || maxLines > MaxReadWindowLines {
		maxLines = MaxReadWindowLines
	}
	if maxBytes <= 0 || maxBytes > MaxReadWindowBytes {
		maxBytes = MaxReadWindowBytes
	}
	if fromLine < 0 {
		fromLine = 0
	}

	f, info, err := storage.OpenRegularFileNoFollow(chPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return ChapterWindow{}, apperr.Wrap(apperr.CodeNotFound, "chapter body not found", err)
		}
		return ChapterWindow{}, apperr.Wrap(apperr.CodeInternal, "open chapter body", err)
	}
	defer func() { _ = f.Close() }()

	if info.Size() == 0 {
		return ChapterWindow{
			ChapterID:  chapterID,
			StartLine:  0,
			EndLine:    -1,
			TotalLines: 0,
			Lines:      []string{},
		}, nil
	}

	br := bufio.NewReaderSize(f, 64*1024)
	lines := make([]string, 0, min(maxLines, 256))
	totalLines := 0
	collectedBytes := 0
	truncated := false

	// 零分配跳过 fromLine 之前的行。
	for totalLines < fromLine {
		hasLine, eof, skipErr := discardLine(br)
		if skipErr != nil {
			return ChapterWindow{}, apperr.Wrap(apperr.CodeInternal, "read chapter window", skipErr)
		}
		if hasLine {
			totalLines++
		}
		if eof {
			break
		}
	}

	if totalLines >= fromLine {
		for {
			rawLine, readErr := br.ReadString('\n')
			if readErr != nil && !errors.Is(readErr, io.EOF) {
				return ChapterWindow{}, apperr.Wrap(apperr.CodeInternal, "read chapter window", readErr)
			}
			if rawLine == "" && errors.Is(readErr, io.EOF) {
				break
			}
			line := strings.TrimSuffix(strings.TrimSuffix(rawLine, "\n"), "\r")
			if len(lines) < maxLines && (len(lines) == 0 || collectedBytes+len(line)+1 <= maxBytes) {
				lines = append(lines, line)
				collectedBytes += len(line) + 1
				totalLines++
				if errors.Is(readErr, io.EOF) {
					// 若文件末尾存在显式换行符（如 "a\n"），最后一行之后不再凭空追加幽灵空行。
					break
				}
				continue
			}
			truncated = true
			totalLines++
			if !errors.Is(readErr, io.EOF) {
				rem, countErr := countRemainingLines(br)
				if countErr != nil {
					return ChapterWindow{}, apperr.Wrap(apperr.CodeInternal, "count remaining chapter lines", countErr)
				}
				totalLines += rem
			}
			break
		}
	}

	startLine := min(fromLine, totalLines)
	endLine := startLine + len(lines) - 1
	nextLine := 0
	if truncated {
		nextLine = endLine + 1
	}
	return ChapterWindow{
		ChapterID:  chapterID,
		StartLine:  startLine,
		EndLine:    endLine,
		TotalLines: totalLines,
		Lines:      lines,
		HasPrev:    startLine > 0 && totalLines > 0,
		Truncated:  truncated,
		NextLine:   nextLine,
	}, nil
}

func discardLine(br *bufio.Reader) (hasLine bool, eof bool, err error) {
	for {
		frag, readErr := br.ReadSlice('\n')
		if len(frag) > 0 {
			hasLine = true
		}
		if errors.Is(readErr, bufio.ErrBufferFull) {
			continue
		}
		if errors.Is(readErr, io.EOF) {
			return hasLine, true, nil
		}
		return hasLine, false, readErr
	}
}

func countRemainingLines(r io.Reader) (int, error) {
	var buf [32 * 1024]byte
	lines := 0
	sawAny := false
	var lastByte byte
	for {
		n, err := r.Read(buf[:])
		if n > 0 {
			chunk := buf[:n]
			sawAny = true
			lines += bytes.Count(chunk, []byte{'\n'})
			lastByte = chunk[len(chunk)-1]
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return 0, err
		}
	}
	if sawAny && lastByte != '\n' {
		lines++
	}
	return lines, nil
}

// ReadChapterForEdit 加载单章完整正文供编辑模式使用，超过安全上限时拒绝并返回结构化错误。
func (m *Manager) ReadChapterForEdit(bookID, chapterID string) (ChapterEditContent, error) {
	unlock, err := m.rlockBook(bookID)
	if err != nil {
		return ChapterEditContent{}, err
	}
	defer unlock()

	state, err := m.loadStateLocked(bookID)
	if err != nil {
		return ChapterEditContent{}, err
	}
	idx := findChapterIndex(state.Outline.Chapters, chapterID)
	if idx < 0 {
		return ChapterEditContent{}, apperr.New(apperr.CodeNotFound, "chapter not found").WithParam("chapterId", chapterID)
	}
	ch := state.Outline.Chapters[idx]
	if ch.Bytes > MaxEditChapterBytes || ch.Lines > MaxEditChapterLines {
		return ChapterEditContent{}, apperr.New(apperr.CodeChapterTooLargeToEdit, "chapter exceeds edit limit").
			WithParam("chapterId", chapterID)
	}

	dir, err := m.bookDir(bookID)
	if err != nil {
		return ChapterEditContent{}, err
	}
	chPath, err := chapterFilePath(dir, chapterID)
	if err != nil {
		return ChapterEditContent{}, err
	}
	raw, err := storage.ReadRegularFileBounded(chPath, MaxEditChapterBytes)
	if err != nil {
		if errors.Is(err, storage.ErrFileTooLarge) {
			return ChapterEditContent{}, apperr.New(apperr.CodeChapterTooLargeToEdit, "chapter exceeds edit limit").
				WithParam("chapterId", chapterID)
		}
		return ChapterEditContent{}, apperr.Wrap(apperr.CodeNotFound, "read chapter for edit", err)
	}
	text := normalizeLF(string(raw))
	if countTextLines(text) > MaxEditChapterLines {
		return ChapterEditContent{}, apperr.New(apperr.CodeChapterTooLargeToEdit, "chapter exceeds edit line limit").
			WithParam("chapterId", chapterID)
	}
	return ChapterEditContent{
		Chapter:      ch,
		Text:         text,
		BookRevision: state.Book.Revision,
	}, nil
}

// SaveChapterContent 原子保存单章正文与可选标题更新，同步维护字数、行数、SHA-256 与编辑标记。
func (m *Manager) SaveChapterContent(
	bookID, chapterID string,
	title *string,
	body string,
) (ChapterMutationResult, error) {
	normBody := normalizeLF(body)
	if len(normBody) > MaxSaveChapterBytes {
		return ChapterMutationResult{}, apperr.New(apperr.CodeChapterTooLargeToEdit, "chapter body exceeds save limit")
	}

	unlock, err := m.lockBook(bookID)
	if err != nil {
		return ChapterMutationResult{}, err
	}
	defer unlock()

	dir, err := m.bookDir(bookID)
	if err != nil {
		return ChapterMutationResult{}, err
	}
	state, err := m.loadStateLocked(bookID)
	if err != nil {
		return ChapterMutationResult{}, err
	}
	idx := findChapterIndex(state.Outline.Chapters, chapterID)
	if idx < 0 {
		return ChapterMutationResult{}, apperr.New(apperr.CodeNotFound, "chapter not found").WithParam("chapterId", chapterID)
	}

	ch := &state.Outline.Chapters[idx]
	bodyBytes := []byte(normBody)
	newSHA := storage.SHA256Hex(bodyBytes)
	bodyChanged := newSHA != ch.ContentSHA256 || int64(len(bodyBytes)) != ch.Bytes
	titleChanged := false

	if title != nil {
		nextTitle := strings.TrimSpace(*title)
		if nextTitle != "" && nextTitle != ch.Title {
			ch.Title = nextTitle
			refreshChapterOrdinal(ch)
			titleChanged = true
		}
	}
	if !bodyChanged && !titleChanged {
		return ChapterMutationResult{Book: state.Book, Chapter: *ch}, nil
	}

	if bodyChanged {
		if err := ensureBaselineLocked(dir, ch); err != nil {
			return ChapterMutationResult{}, err
		}
		chPath, pathErr := chapterFilePath(dir, chapterID)
		if pathErr != nil {
			return ChapterMutationResult{}, pathErr
		}
		if err := storage.WritePrivateFile(chPath, bodyBytes); err != nil {
			return ChapterMutationResult{}, apperr.Wrap(apperr.CodeInternal, "save chapter body", err)
		}
		ch.Lines = countTextLines(normBody)
		ch.Bytes = int64(len(bodyBytes))
		ch.ContentSHA256 = newSHA
		cleanupBaselineIfUnmodified(dir, *ch)
	}
	ch.Edited = isChapterModified(*ch)
	ch.Runes = countChapterRunes(ch.Title, ch.HasTitleLine, normBody)
	now := m.nowRFC3339()
	ch.UpdatedAt = now

	if err := refreshBookDiagnostics(context.Background(), dir, &state.Book, state.Outline, diagRefreshOptions{
		touchedIDs:     idSet(chapterID),
		bodyCheckedIDs: idSet(chapterID),
	}); err != nil {
		return ChapterMutationResult{}, err
	}
	state.Book.Stats = recomputeBookStats(state.Outline, state.Book.Stats.CleanAppliedCount, state.Book.Stats.StructureModified)
	state.Book.Revision++
	state.Book.UpdatedAt = now

	if err := writeJSONPrivate(filepath.Join(dir, outlineFileName), state.Outline); err != nil {
		return ChapterMutationResult{}, apperr.Wrap(apperr.CodeInternal, "save book outline", err)
	}
	if err := writeJSONPrivate(filepath.Join(dir, manifestFileName), state.Book); err != nil {
		return ChapterMutationResult{}, apperr.Wrap(apperr.CodeInternal, "save book manifest", err)
	}
	return ChapterMutationResult{Book: state.Book, Chapter: *ch}, nil
}

// EditChapterMeta 更新单章的展示标题与/或层级，不改写正文文件。
func (m *Manager) EditChapterMeta(
	bookID, chapterID string,
	title *string,
	level *libricore.Level,
) (ChapterMutationResult, error) {
	if level != nil && !level.Valid() {
		return ChapterMutationResult{}, apperr.New(apperr.CodeInvalidConfig, "invalid chapter level")
	}
	unlock, err := m.lockBook(bookID)
	if err != nil {
		return ChapterMutationResult{}, err
	}
	defer unlock()

	dir, err := m.bookDir(bookID)
	if err != nil {
		return ChapterMutationResult{}, err
	}
	state, err := m.loadStateLocked(bookID)
	if err != nil {
		return ChapterMutationResult{}, err
	}
	idx := findChapterIndex(state.Outline.Chapters, chapterID)
	if idx < 0 {
		return ChapterMutationResult{}, apperr.New(apperr.CodeNotFound, "chapter not found").WithParam("chapterId", chapterID)
	}
	ch := &state.Outline.Chapters[idx]
	changed := false
	levelChanged := false
	if title != nil {
		nextTitle := strings.TrimSpace(*title)
		if nextTitle != "" && nextTitle != ch.Title {
			oldLen := 0
			if ch.HasTitleLine {
				oldLen = utf8.RuneCountInString(ch.Title)
			}
			ch.Title = nextTitle
			refreshChapterOrdinal(ch)
			if ch.HasTitleLine {
				ch.Runes = max(0, ch.Runes-oldLen) + utf8.RuneCountInString(nextTitle)
			}
			changed = true
		}
	}
	if level != nil && *level != ch.Level {
		ch.Level = *level
		changed = true
		levelChanged = true
	}
	if !changed {
		return ChapterMutationResult{Book: state.Book, Chapter: *ch}, nil
	}

	now := m.nowRFC3339()
	ch.Edited = isChapterModified(*ch)
	ch.UpdatedAt = now
	var bodyChecked map[string]struct{}
	if chapterBodyRunes(*ch) <= diagnose.AuthorNoteMaxBodyRunes {
		bodyChecked = idSet(chapterID)
	}
	if err := refreshBookDiagnostics(context.Background(), dir, &state.Book, state.Outline, diagRefreshOptions{
		touchedIDs:     idSet(chapterID),
		bodyCheckedIDs: bodyChecked,
	}); err != nil {
		return ChapterMutationResult{}, err
	}
	state.Book.Stats = recomputeBookStats(state.Outline, state.Book.Stats.CleanAppliedCount, state.Book.Stats.StructureModified || levelChanged)
	state.Book.Revision++
	state.Book.UpdatedAt = now

	if err := writeJSONPrivate(filepath.Join(dir, outlineFileName), state.Outline); err != nil {
		return ChapterMutationResult{}, apperr.Wrap(apperr.CodeInternal, "save book outline", err)
	}
	if err := writeJSONPrivate(filepath.Join(dir, manifestFileName), state.Book); err != nil {
		return ChapterMutationResult{}, apperr.Wrap(apperr.CodeInternal, "save book manifest", err)
	}
	return ChapterMutationResult{Book: state.Book, Chapter: *ch}, nil
}

func findChapterIndex(chapters []ChapterEntry, id string) int {
	for i := range chapters {
		if chapters[i].ID == id {
			return i
		}
	}
	return -1
}

func normalizeLF(s string) string {
	if !strings.ContainsRune(s, '\r') {
		return s
	}
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}

func countTextLines(s string) int {
	if s == "" {
		return 0
	}
	return strings.Count(s, "\n") + 1
}

func splitLinesNormalized(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(normalizeLF(s), "\n")
}
