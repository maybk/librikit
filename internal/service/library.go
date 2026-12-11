package service

import (
	"context"

	"librikit/internal/apperr"
	"librikit/internal/library"
	"librikit/internal/preset"
	"librikit/internal/storage"
	"librikit/libricore"
	"librikit/libricore/merge"
	"librikit/libricore/pipeline"
)

// BookSessionSnapshot 返回打开一本受管书籍时工作台所需的完整初始状态。
type BookSessionSnapshot struct {
	Book            library.BookManifest     `json:"book"`
	Outline         library.BookOutline      `json:"outline"`
	Recipe          libricore.Recipe         `json:"recipe"`
	ReadingPosition *library.ReadingPosition `json:"readingPosition,omitempty"`
	Plan            *pipeline.PlanPreview    `json:"plan,omitempty"`
	PlanError       string                   `json:"planError,omitempty"`
}

// SplitChapterResult 返回拆章后的受管书籍最新状态与新生成章节 ID。
type SplitChapterResult struct {
	State        library.BookState `json:"state"`
	NewChapterID string            `json:"newChapterId"`
}

// MergeChaptersResult 返回合章或并入后的受管书籍最新状态与宿主章节 ID。
type MergeChaptersResult struct {
	State         library.BookState `json:"state"`
	HostChapterID string            `json:"hostChapterId"`
}

// ApplyCleanResult 返回全书清洗应用落盘后的书籍最新状态与清洗统计报告。
type ApplyCleanResult struct {
	State  library.BookState       `json:"state"`
	Report library.BookCleanReport `json:"report"`
}

// RevertChapterHunkResult 返回撤回单个差异块后的增量章节状态与剩余章节差异。
type RevertChapterHunkResult struct {
	Book    library.BookManifest `json:"book"`
	Chapter library.ChapterEntry `json:"chapter"`
	Diff    library.ChapterDiff  `json:"diff"`
}

// --- 受管书库管理 ---

func (s *Service) ListBooks() ([]library.BookSummary, error) {
	return s.libraryMgr.ListBooks()
}

func (s *Service) ParseBookFilename(path string) storage.BookMetadataPatch {
	title, author := storage.ParseBookFilename(path)
	return storage.BookMetadataPatch{Name: title, Author: author}
}

func (s *Service) ImportBook(
	ctx context.Context,
	path string,
	meta storage.BookMetadataPatch,
	encoding string,
) (library.BookState, error) {
	if err := s.guardExternalPath(path); err != nil {
		return library.BookState{}, err
	}
	return s.libraryMgr.ImportFile(ctx, path, meta, encoding, s.defaultRecognitionSpec(), s.presetStore.ExtraRuleDefs())
}

func (s *Service) ImportBookPaths(ctx context.Context, paths []string) (library.ImportPathsResult, error) {
	if err := s.guardExternalPaths(paths); err != nil {
		return library.ImportPathsResult{}, err
	}
	scanned, err := merge.Scan(ctx, paths)
	if err != nil {
		return library.ImportPathsResult{}, err
	}
	if err := s.guardScannedFiles(scanned); err != nil {
		return library.ImportPathsResult{}, err
	}
	res, err := s.libraryMgr.ImportScanned(ctx, scanned, s.defaultRecognitionSpec(), s.presetStore.ExtraRuleDefs())
	if err != nil {
		return res, err
	}
	s.localizeImportPathsResult(&res)
	return res, nil
}

func (s *Service) ImportMergedBook(ctx context.Context, req MergeOpenRequest) (library.BookState, error) {
	for _, f := range req.Files {
		if err := s.guardExternalPath(f.Path); err != nil {
			return library.BookState{}, err
		}
	}
	return s.libraryMgr.ImportMerged(
		ctx,
		req.Name,
		req.Files,
		req.Options,
		s.defaultRecognitionSpec(),
		s.presetStore.ExtraRuleDefs(),
	)
}

func (s *Service) UpdateBookMeta(bookID string, patch storage.BookMetadataPatch) (library.BookManifest, error) {
	manifest, err := s.libraryMgr.UpdateBookMeta(bookID, patch)
	if err == nil {
		s.sessionMgr.InvalidateBook(bookID)
	}
	return manifest, err
}

// DeleteBook 在确认无活跃后台导出任务后释放计算缓存并永久删除受管书籍目录（绝不触碰外部原文件）。
func (s *Service) DeleteBook(bookID string) error {
	if s.taskMgr.HasActiveTasksForBook(bookID) {
		return apperr.New(apperr.CodeBookBusy, "book has active export tasks").WithParam("bookId", bookID)
	}
	s.sessionMgr.CloseBook(bookID)
	return s.libraryMgr.DeleteBook(bookID)
}

// OpenBook 打开受管书籍，刷新最近打开时间、自动收敛历史诊断并装配已保存配方与续读位置。
func (s *Service) OpenBook(ctx context.Context, bookID string) (BookSessionSnapshot, error) {
	state, err := s.libraryMgr.OpenBook(ctx, bookID)
	if err != nil {
		return BookSessionSnapshot{}, err
	}
	recipe := s.loadOrDefaultBookRecipe(bookID, state.Book.Recognition)
	pos := resolveValidReadingPosition(s.libraryMgr, bookID, state.Outline.Chapters)
	return BookSessionSnapshot{
		Book:            state.Book,
		Outline:         state.Outline,
		Recipe:          recipe,
		ReadingPosition: pos,
	}, nil
}

func resolveValidReadingPosition(mgr *library.Manager, bookID string, chapters []library.ChapterEntry) *library.ReadingPosition {
	pos, err := mgr.LoadReadingPosition(bookID)
	if err != nil || pos == nil {
		return nil
	}
	for _, ch := range chapters {
		if ch.ID != pos.ChapterID {
			continue
		}
		clamped := *pos
		if ch.Lines <= 0 {
			clamped.Line = 0
		} else if clamped.Line >= ch.Lines {
			clamped.Line = ch.Lines - 1
		}
		return &clamped
	}
	return nil
}

func (s *Service) SaveReadingPosition(bookID, chapterID string, line int) error {
	_, err := s.libraryMgr.SaveReadingPosition(bookID, chapterID, line)
	return err
}

func (s *Service) CloseBook(bookID string) error {
	s.sessionMgr.CloseBook(bookID)
	return nil
}

// --- 章节读写、编辑、结构调整与回收站 ---

func (s *Service) ReadChapterWindow(
	bookID, chapterID string,
	fromLine, maxLines, maxBytes int,
) (library.ChapterWindow, error) {
	return s.libraryMgr.ReadChapterWindow(bookID, chapterID, fromLine, maxLines, maxBytes)
}

func (s *Service) ReadChapterForEdit(bookID, chapterID string) (library.ChapterEditContent, error) {
	return s.libraryMgr.ReadChapterForEdit(bookID, chapterID)
}

func (s *Service) SearchBook(
	ctx context.Context,
	bookID string,
	req library.BookSearchRequest,
) (library.BookSearchResult, error) {
	return s.sessionMgr.SearchBook(ctx, bookID, req)
}

func (s *Service) ReplaceBook(
	ctx context.Context,
	bookID string,
	req library.BookReplaceRequest,
) (library.BookReplaceResult, error) {
	res, err := s.libraryMgr.ReplaceBook(ctx, bookID, req)
	if err == nil && res.ReplacedMatches > 0 {
		s.sessionMgr.InvalidateBook(bookID)
	}
	return res, err
}

func (s *Service) SaveChapterContent(
	bookID, chapterID string,
	title *string,
	body string,
) (library.ChapterMutationResult, error) {
	res, err := s.libraryMgr.SaveChapterContent(bookID, chapterID, title, body)
	if err == nil {
		s.sessionMgr.InvalidateBook(bookID)
	}
	return res, err
}

func (s *Service) DiffChapter(bookID, chapterID string) (library.ChapterDiff, error) {
	return s.libraryMgr.DiffChapter(bookID, chapterID)
}

func (s *Service) RevertChapterHunk(
	bookID, chapterID string,
	hunkIndex int,
	expectedRevision uint64,
) (RevertChapterHunkResult, error) {
	mut, chDiff, err := s.libraryMgr.RevertChapterHunk(bookID, chapterID, hunkIndex, expectedRevision)
	if err != nil {
		return RevertChapterHunkResult{}, err
	}
	s.sessionMgr.InvalidateBook(bookID)
	return RevertChapterHunkResult{Book: mut.Book, Chapter: mut.Chapter, Diff: chDiff}, nil
}

func (s *Service) RevertChapter(bookID, chapterID string) (library.ChapterMutationResult, error) {
	res, err := s.libraryMgr.RevertChapter(bookID, chapterID)
	if err == nil {
		s.sessionMgr.InvalidateBook(bookID)
	}
	return res, err
}

func (s *Service) EditChapterMeta(
	bookID, chapterID string,
	title *string,
	level *libricore.Level,
) (library.ChapterMutationResult, error) {
	res, err := s.libraryMgr.EditChapterMeta(bookID, chapterID, title, level)
	if err == nil {
		s.sessionMgr.InvalidateBook(bookID)
	}
	return res, err
}

func (s *Service) SplitChapter(
	bookID, chapterID string,
	splitLine int,
	newTitle string,
	level libricore.Level,
) (SplitChapterResult, error) {
	state, newID, err := s.libraryMgr.SplitChapter(bookID, chapterID, splitLine, newTitle, level)
	if err != nil {
		return SplitChapterResult{}, err
	}
	s.sessionMgr.InvalidateBook(bookID)
	return SplitChapterResult{State: state, NewChapterID: newID}, nil
}

func (s *Service) MergeChapters(bookID string, chapterIDs []string, title string) (MergeChaptersResult, error) {
	state, hostID, err := s.libraryMgr.MergeChapters(bookID, chapterIDs, title)
	if err != nil {
		return MergeChaptersResult{}, err
	}
	s.sessionMgr.InvalidateBook(bookID)
	return MergeChaptersResult{State: state, HostChapterID: hostID}, nil
}

func (s *Service) AttachChapter(bookID, chapterID, direction string) (MergeChaptersResult, error) {
	state, hostID, err := s.libraryMgr.AttachChapter(bookID, chapterID, direction)
	if err != nil {
		return MergeChaptersResult{}, err
	}
	s.sessionMgr.InvalidateBook(bookID)
	return MergeChaptersResult{State: state, HostChapterID: hostID}, nil
}

func (s *Service) DeleteChapters(bookID string, chapterIDs []string) (library.BookState, error) {
	state, err := s.libraryMgr.DeleteChapters(bookID, chapterIDs)
	if err == nil {
		s.sessionMgr.InvalidateBook(bookID)
	}
	return state, err
}

func (s *Service) RestoreChapters(bookID string, chapterIDs []string) (library.BookState, error) {
	state, err := s.libraryMgr.RestoreChapters(bookID, chapterIDs)
	if err == nil {
		s.sessionMgr.InvalidateBook(bookID)
	}
	return state, err
}

func (s *Service) EmptyBookTrash(bookID string) (library.BookState, error) {
	state, err := s.libraryMgr.EmptyTrash(bookID)
	if err == nil {
		s.sessionMgr.InvalidateBook(bookID)
	}
	return state, err
}

// --- 重识别、全书清洗与书籍配方持久化 ---

func (s *Service) InspectReRecognizeImpact(bookID string) (library.ReRecognizeImpact, error) {
	return s.libraryMgr.InspectReRecognizeImpact(bookID, s.taskMgr.ActiveTaskCountForBook(bookID))
}

func (s *Service) ReRecognizeBook(
	ctx context.Context,
	bookID, encoding string,
	spec libricore.RecognitionSpec,
	acknowledgeReset bool,
) (library.BookState, error) {
	if s.taskMgr.HasActiveTasksForBook(bookID) {
		return library.BookState{}, apperr.New(apperr.CodeBookBusy, "book has active export tasks").WithParam("bookId", bookID)
	}
	state, _, err := s.libraryMgr.ReRecognize(ctx, bookID, encoding, spec, s.presetStore.ExtraRuleDefs(), acknowledgeReset)
	if err != nil {
		return library.BookState{}, err
	}
	s.sessionMgr.CloseBook(bookID)
	return state, nil
}

func (s *Service) PreviewBookClean(ctx context.Context, bookID string, spec libricore.CleanSpec) (library.BookCleanReport, error) {
	resolved, _, err := s.presetStore.ResolveRecipe(libricore.Recipe{
		Version: libricore.RecipeVersion,
		Clean:   spec,
		Output:  libricore.DefaultRecipe().Output,
	})
	if err != nil {
		return library.BookCleanReport{}, err
	}
	return s.libraryMgr.PreviewClean(ctx, bookID, resolved.Clean)
}

func (s *Service) ApplyBookClean(ctx context.Context, bookID string, spec libricore.CleanSpec) (ApplyCleanResult, error) {
	resolved, _, err := s.presetStore.ResolveRecipe(libricore.Recipe{
		Version: libricore.RecipeVersion,
		Clean:   spec,
		Output:  libricore.DefaultRecipe().Output,
	})
	if err != nil {
		return ApplyCleanResult{}, err
	}
	state, report, err := s.libraryMgr.ApplyClean(ctx, bookID, resolved.Clean)
	if err != nil {
		return ApplyCleanResult{}, err
	}
	s.sessionMgr.CloseBook(bookID)
	return ApplyCleanResult{State: state, Report: report}, nil
}

func (s *Service) SaveBookRecipe(bookID string, recipe libricore.Recipe) error {
	if err := s.guardOutputLocation(recipe.Output.Location); err != nil {
		return err
	}
	return s.libraryMgr.SaveBookRecipe(bookID, recipe)
}

func (s *Service) loadOrDefaultBookRecipe(bookID string, recognition libricore.RecognitionSpec) libricore.Recipe {
	if saved, ok, err := s.libraryMgr.LoadBookRecipe(bookID); err == nil && ok {
		saved.Recognition = recognition
		return saved
	}
	recipe := s.defaultRecipe()
	recipe.Recognition = recognition
	return recipe
}

func (s *Service) defaultRecipe() libricore.Recipe {
	cfg, err := s.settingsStore.Get()
	if err == nil && cfg.DefaultRecipe != "" {
		if item, pErr := s.presetStore.Get(cfg.DefaultRecipe); pErr == nil && item.Kind == preset.KindRecipe {
			return item.ToRecipe()
		}
	}
	return libricore.DefaultRecipe()
}

func (s *Service) defaultRecognitionSpec() libricore.RecognitionSpec {
	return s.defaultRecipe().Recognition
}
