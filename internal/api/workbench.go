package api

import (
	"context"

	"librikit/internal/apperr"
	"librikit/internal/i18n"
	"librikit/internal/library"
	"librikit/internal/service"
	"librikit/internal/session"
	"librikit/internal/storage"
	"librikit/internal/task"
	"librikit/libricore"
	"librikit/libricore/clean"
)

// WorkbenchAPI 暴露给前端的受管书库、章节编辑、结构整理、清洗与导出预览接口。
type WorkbenchAPI struct {
	svc          *service.Service
	onBookUpdate func(bookID string, revision uint64, part string)
}

// NewWorkbenchAPI 创建工作台 Wails 服务。
func NewWorkbenchAPI(svc *service.Service, onBookUpdate func(string, uint64, string)) *WorkbenchAPI {
	return &WorkbenchAPI{svc: svc, onBookUpdate: onBookUpdate}
}

func (a *WorkbenchAPI) SupportedCharsets() []string {
	return a.svc.SupportedCharsets()
}

func (a *WorkbenchAPI) BuiltinCleanRules() []clean.BuiltinDef {
	return a.svc.BuiltinCleanRules()
}

func (a *WorkbenchAPI) ParseBookFilename(path string) storage.BookMetadataPatch {
	return a.svc.ParseBookFilename(path)
}

func (a *WorkbenchAPI) ListBooks() ([]library.BookSummary, error) {
	return a.svc.ListBooks()
}

func (a *WorkbenchAPI) ImportBook(path string, meta storage.BookMetadataPatch, encoding string) (library.BookState, error) {
	return a.svc.ImportBook(context.Background(), path, meta, encoding)
}

func (a *WorkbenchAPI) ImportBookPaths(paths []string) (library.ImportPathsResult, error) {
	return a.svc.ImportBookPaths(context.Background(), paths)
}

func (a *WorkbenchAPI) UpdateBookMeta(bookID string, patch storage.BookMetadataPatch) (library.BookManifest, error) {
	manifest, err := a.svc.UpdateBookMeta(bookID, patch)
	if err == nil {
		a.notify(manifest.ID, manifest.Revision, "meta")
	}
	return manifest, err
}

func (a *WorkbenchAPI) DeleteBook(bookID string) error {
	return a.svc.DeleteBook(bookID)
}

func (a *WorkbenchAPI) OpenBook(bookID string) (service.BookSessionSnapshot, error) {
	return a.svc.OpenBook(context.Background(), bookID)
}

func (a *WorkbenchAPI) CloseBook(bookID string) error {
	return a.svc.CloseBook(bookID)
}

func (a *WorkbenchAPI) ReadChapterWindow(bookID, chapterID string, fromLine, maxLines, maxBytes int) (library.ChapterWindow, error) {
	return a.svc.ReadChapterWindow(bookID, chapterID, fromLine, maxLines, maxBytes)
}

func (a *WorkbenchAPI) ReadChapterForEdit(bookID, chapterID string) (library.ChapterEditContent, error) {
	return a.svc.ReadChapterForEdit(bookID, chapterID)
}

func (a *WorkbenchAPI) SearchBook(bookID string, req library.BookSearchRequest) (library.BookSearchResult, error) {
	return a.svc.SearchBook(context.Background(), bookID, req)
}

func (a *WorkbenchAPI) ReplaceBook(bookID string, req library.BookReplaceRequest) (library.BookReplaceResult, error) {
	res, err := a.svc.ReplaceBook(context.Background(), bookID, req)
	if err == nil && res.ReplacedMatches > 0 {
		reason := "chapter"
		if res.ReplacedTitles > 0 || res.ReplacedChapters > 1 {
			reason = "outline"
		}
		a.notify(res.State.Book.ID, res.State.Book.Revision, reason)
	}
	return res, err
}

func (a *WorkbenchAPI) SaveChapterContent(bookID, chapterID string, title *string, body string) (library.ChapterMutationResult, error) {
	res, err := a.svc.SaveChapterContent(bookID, chapterID, title, body)
	if err == nil {
		a.notify(res.Book.ID, res.Book.Revision, "chapter")
	}
	return res, err
}

func (a *WorkbenchAPI) DiffChapter(bookID, chapterID string) (library.ChapterDiff, error) {
	return a.svc.DiffChapter(bookID, chapterID)
}

func (a *WorkbenchAPI) RevertChapterHunk(bookID, chapterID string, hunkIndex int, expectedRevision uint64) (service.RevertChapterHunkResult, error) {
	res, err := a.svc.RevertChapterHunk(bookID, chapterID, hunkIndex, expectedRevision)
	if err == nil {
		a.notify(res.Book.ID, res.Book.Revision, "chapter")
	}
	return res, err
}

func (a *WorkbenchAPI) RevertChapter(bookID, chapterID string) (library.ChapterMutationResult, error) {
	res, err := a.svc.RevertChapter(bookID, chapterID)
	if err == nil {
		a.notify(res.Book.ID, res.Book.Revision, "chapter")
	}
	return res, err
}

func (a *WorkbenchAPI) EditChapterMeta(bookID, chapterID string, title *string, level *libricore.Level) (library.ChapterMutationResult, error) {
	res, err := a.svc.EditChapterMeta(bookID, chapterID, title, level)
	if err == nil {
		a.notify(res.Book.ID, res.Book.Revision, "outline")
	}
	return res, err
}

func (a *WorkbenchAPI) SplitChapter(bookID, chapterID string, splitLine int, newTitle string, level libricore.Level) (service.SplitChapterResult, error) {
	res, err := a.svc.SplitChapter(bookID, chapterID, splitLine, newTitle, level)
	if err == nil {
		a.notify(res.State.Book.ID, res.State.Book.Revision, "outline")
	}
	return res, err
}

func (a *WorkbenchAPI) MergeChapters(bookID string, chapterIDs []string, title string) (service.MergeChaptersResult, error) {
	res, err := a.svc.MergeChapters(bookID, chapterIDs, title)
	if err == nil {
		a.notify(res.State.Book.ID, res.State.Book.Revision, "outline")
	}
	return res, err
}

func (a *WorkbenchAPI) AttachChapter(bookID, chapterID, direction string) (service.MergeChaptersResult, error) {
	res, err := a.svc.AttachChapter(bookID, chapterID, direction)
	if err == nil {
		a.notify(res.State.Book.ID, res.State.Book.Revision, "outline")
	}
	return res, err
}

func (a *WorkbenchAPI) DeleteChapters(bookID string, chapterIDs []string) (library.BookState, error) {
	state, err := a.svc.DeleteChapters(bookID, chapterIDs)
	if err == nil {
		a.notify(state.Book.ID, state.Book.Revision, "outline")
	}
	return state, err
}

func (a *WorkbenchAPI) RestoreChapters(bookID string, chapterIDs []string) (library.BookState, error) {
	state, err := a.svc.RestoreChapters(bookID, chapterIDs)
	if err == nil {
		a.notify(state.Book.ID, state.Book.Revision, "outline")
	}
	return state, err
}

func (a *WorkbenchAPI) EmptyTrash(bookID string) (library.BookState, error) {
	state, err := a.svc.EmptyBookTrash(bookID)
	if err == nil {
		a.notify(state.Book.ID, state.Book.Revision, "trash")
	}
	return state, err
}

func (a *WorkbenchAPI) InspectReRecognizeImpact(bookID string) (library.ReRecognizeImpact, error) {
	return a.svc.InspectReRecognizeImpact(bookID)
}

func (a *WorkbenchAPI) ReRecognize(bookID, encoding string, spec libricore.RecognitionSpec, acknowledgeReset bool) (library.BookState, error) {
	state, err := a.svc.ReRecognizeBook(context.Background(), bookID, encoding, spec, acknowledgeReset)
	if err == nil {
		a.notify(state.Book.ID, state.Book.Revision, "recognize")
	}
	return state, err
}

func (a *WorkbenchAPI) PreviewClean(bookID string, spec libricore.CleanSpec) (library.BookCleanReport, error) {
	return a.svc.PreviewBookClean(context.Background(), bookID, spec)
}

func (a *WorkbenchAPI) ApplyClean(bookID string, spec libricore.CleanSpec) (service.ApplyCleanResult, error) {
	res, err := a.svc.ApplyBookClean(context.Background(), bookID, spec)
	if err == nil {
		a.notify(res.State.Book.ID, res.State.Book.Revision, "clean")
	}
	return res, err
}

func (a *WorkbenchAPI) SaveRecipe(bookID string, recipe libricore.Recipe) error {
	return a.svc.SaveBookRecipe(bookID, recipe)
}

func (a *WorkbenchAPI) SaveReadingPosition(bookID, chapterID string, line int) error {
	return a.svc.SaveReadingPosition(bookID, chapterID, line)
}

func (a *WorkbenchAPI) PreviewPlan(bookID string, recipe libricore.Recipe) (session.PlanResult, error) {
	res, err := a.svc.PreviewBookPlan(context.Background(), bookID, recipe)
	if res.BookID != "" {
		a.notify(res.BookID, res.BookRevision, "plan")
	}
	if err != nil && res.BookID != "" {
		code := apperr.CodeOf(err)
		if code != apperr.CodeCanceled && code != apperr.CodeNotFound && code != apperr.CodeInternal {
			loc := i18n.LocalizeError(apperr.From(err), a.svc.Language())
			if loc != nil && loc.Message != "" {
				res.PlanError = loc.Message
			} else if loc != nil && loc.Title != "" {
				res.PlanError = loc.Title
			}
			return res, nil
		}
	}
	return res, err
}

func (a *WorkbenchAPI) PreviewOutput(bookID string, recipe libricore.Recipe, fileIndex int, isTOC bool, maxBytes int) (service.OutputPreviewResult, error) {
	return a.svc.PreviewBookOutput(context.Background(), bookID, recipe, fileIndex, isTOC, maxBytes)
}

func (a *WorkbenchAPI) ExecuteExport(bookID string, recipe libricore.Recipe) (task.Summary, error) {
	return a.svc.ExecuteBookExport(context.Background(), bookID, recipe)
}

func (a *WorkbenchAPI) notify(bookID string, revision uint64, part string) {
	if a.onBookUpdate != nil {
		a.onBookUpdate(bookID, revision, part)
	}
}
