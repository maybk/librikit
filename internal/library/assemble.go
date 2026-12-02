package library

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"librikit/internal/apperr"
	"librikit/internal/storage"
	"librikit/libricore"
	"librikit/libricore/pipeline"
)

// BuildChaptersInput 将受管书籍组装为 libricore/pipeline.ChaptersInput，
// 供预览规划与输出渲染预览复用。
func (m *Manager) BuildChaptersInput(bookID, fallbackOutputDir string) (pipeline.ChaptersInput, BookState, error) {
	unlock, err := m.rlockBook(bookID)
	if err != nil {
		return pipeline.ChaptersInput{}, BookState{}, err
	}
	defer unlock()
	return m.buildChaptersInputLocked(bookID, fallbackOutputDir)
}

// FreezeChaptersInput 在读锁保护下将受管书籍所有活跃章节冻结拷贝到独立快照目录，
// 供后台导出任务全程隔离只读使用，避免前端并发编辑/删章/重识别引发竞态。
func (m *Manager) FreezeChaptersInput(
	ctx context.Context,
	bookID, fallbackOutputDir, snapshotDir string,
) (pipeline.ChaptersInput, BookState, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	unlock, err := m.rlockBook(bookID)
	if err != nil {
		return pipeline.ChaptersInput{}, BookState{}, err
	}
	defer unlock()

	input, state, err := m.buildChaptersInputLocked(bookID, fallbackOutputDir)
	if err != nil {
		return pipeline.ChaptersInput{}, BookState{}, err
	}
	if err := storage.EnsurePrivateDir(snapshotDir); err != nil {
		return pipeline.ChaptersInput{}, BookState{}, apperr.Wrap(apperr.CodeInternal, "prepare export snapshot dir", err)
	}
	ok := false
	defer func() {
		if !ok {
			_ = storage.RemoveAllWithRetry(snapshotDir)
		}
	}()

	for i := range input.Chapters {
		if ctx.Err() != nil {
			return pipeline.ChaptersInput{}, BookState{}, libricore.WrapError(libricore.CodeCanceled, "export snapshot canceled", ctx.Err())
		}
		src := input.Chapters[i].BodyPath
		dst := filepath.Join(snapshotDir, input.Chapters[i].ID+".txt")
		// 所有章节写入均采用临时文件原子替换（绝不原地覆盖），因此同卷硬链接即可安全冻结不可变快照，跨卷自动回退流式复制。
		if err := storage.LinkOrCopyStagedContext(ctx, src, dst, 0o600); err != nil {
			return pipeline.ChaptersInput{}, BookState{}, apperr.Wrap(apperr.CodeInternal, "freeze chapter to export snapshot", err)
		}
		input.Chapters[i].BodyPath = dst
	}
	ok = true
	return input, state, nil
}

func (m *Manager) buildChaptersInputLocked(bookID, fallbackOutputDir string) (pipeline.ChaptersInput, BookState, error) {
	state, err := m.loadStateLocked(bookID)
	if err != nil {
		return pipeline.ChaptersInput{}, BookState{}, err
	}
	dir, err := m.bookDir(bookID)
	if err != nil {
		return pipeline.ChaptersInput{}, BookState{}, err
	}

	chapters := make([]pipeline.ChapterInput, 0, len(state.Outline.Chapters))
	for _, ch := range state.Outline.Chapters {
		chPath, pathErr := chapterFilePath(dir, ch.ID)
		if pathErr != nil {
			return pipeline.ChaptersInput{}, BookState{}, pathErr
		}
		headingLine := ""
		if ch.HasTitleLine {
			headingLine = ch.Title
			if ch.RawTitle != "" && ch.Title == ch.OriginalDisplay {
				headingLine = ch.RawTitle
			}
		}
		chapters = append(chapters, pipeline.ChapterInput{
			ID:   ch.ID,
			Kind: ch.Kind,
			Title: libricore.Title{
				Raw:        headingLine,
				Display:    ch.Title,
				Ordinal:    cloneIntPtr(ch.Ordinal),
				OrdinalEnd: cloneIntPtr(ch.OrdinalEnd),
				Line:       -1,
			},
			Level:        ch.Level,
			HasTitleLine: ch.HasTitleLine,
			HeadingLine:  headingLine,
			BodyPath:     chPath,
			BodyBytes:    ch.Bytes,
			BodyLines:    ch.Lines,
			Runes:        ch.Runes,
			HasMetadata:  true,
			RuleID:       ch.RuleID,
			Confidence:   ch.Confidence,
		})
	}

	outputBaseDir := m.resolveSafeOutputBaseDir(state.Book.Source.OriginDir, fallbackOutputDir)
	var protectedInputs []string
	if origin := strings.TrimSpace(state.Book.Source.OriginPath); origin != "" {
		if info, statErr := os.Stat(origin); statErr == nil && info.Mode().IsRegular() {
			protectedInputs = []string{origin}
		}
	}

	return pipeline.ChaptersInput{
		Name:                state.Book.Name,
		Format:              state.Book.Source.Format,
		Style:               state.Book.OutlineStyle,
		Encoding:            state.Book.Source.Encoding,
		Chapters:            chapters,
		OutputBaseDir:       outputBaseDir,
		ProtectedInputPaths: protectedInputs,
		CacheDir:            m.scratchDir,
	}, state, nil
}

func (m *Manager) resolveSafeOutputBaseDir(originDir, fallbackDir string) string {
	for _, candidate := range []string{originDir, fallbackDir} {
		cleaned := filepath.Clean(strings.TrimSpace(candidate))
		if cleaned == "" || cleaned == "." || !filepath.IsAbs(cleaned) {
			continue
		}
		if m.ContainsPath(cleaned) {
			continue
		}
		if info, err := os.Stat(cleaned); err == nil && info.IsDir() {
			return cleaned
		}
	}
	return ""
}

// ContainsPath 判断给定路径是否位于受管书库根目录之内（解析现有符号链接并按平台区分大小写）。
func (m *Manager) ContainsPath(target string) bool {
	cleaned := strings.TrimSpace(target)
	if cleaned == "" {
		return false
	}
	base, err1 := canonicalizePath(m.booksDir)
	absTarget, err2 := canonicalizePath(cleaned)
	if err1 != nil || err2 != nil {
		return false
	}
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		base = strings.ToLower(base)
		absTarget = strings.ToLower(absTarget)
	}
	rel, err := filepath.Rel(base, absTarget)
	if err != nil {
		return false
	}
	return rel == "." || (!strings.HasPrefix(rel, "..") && !filepath.IsAbs(rel))
}

// canonicalizePath 解析绝对路径并尽量解析已存在祖先目录中的符号链接，用于路径归属安全判定。
func canonicalizePath(p string) (string, error) {
	abs, err := filepath.Abs(filepath.Clean(p))
	if err != nil {
		return "", err
	}
	if resolved, evalErr := filepath.EvalSymlinks(abs); evalErr == nil {
		return filepath.Clean(resolved), nil
	}
	var tail []string
	cur := abs
	for {
		parent := filepath.Dir(cur)
		if parent == cur {
			return abs, nil
		}
		tail = append(tail, filepath.Base(cur))
		cur = parent
		if resolved, evalErr := filepath.EvalSymlinks(cur); evalErr == nil {
			parts := make([]string, 0, len(tail)+1)
			parts = append(parts, resolved)
			for _, seg := range slices.Backward(tail) {
				parts = append(parts, seg)
			}
			return filepath.Clean(filepath.Join(parts...)), nil
		}
	}
}
