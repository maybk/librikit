import * as WorkbenchAPI from '@bindings/librikit/internal/api/workbenchapi'
import { Events } from '@wailsio/runtime'
import type { WorkbenchPort } from '@/api/ports'
import type { CleanSpec, HeadingLevel, Recipe, RecognitionSpec } from '@/types/recipe'
import type {
  BookReplaceRequest,
  BookReplaceResult,
  BookSearchRequest,
  BookSearchResult,
} from '@/types/search'
import type {
  ApplyCleanResult,
  AttachDirection,
  BookCleanReport,
  BookManifest,
  BookMetadataPatch,
  BookPlanResult,
  BookSessionSnapshot,
  BookState,
  BookSummary,
  BookUpdatedEvent,
  BuiltinCleanDef,
  ChapterDiff,
  ChapterEditContent,
  ChapterMutationResult,
  ChapterWindow,
  ImportPathsResult,
  MergeChaptersResult,
  OutputPreviewResult,
  ReRecognizeImpact,
  RevertChapterHunkResult,
  SplitChapterResult,
} from '@/types/workbench'
import { SESSION_UPDATED_EVENT } from './events'
import { normalizeTaskSummary } from './mappers/taskPresetMapper'
import {
  normalizeBookManifest,
  normalizeBookState,
  normalizeBookSummary,
  normalizeChapterEditContent,
  normalizeChapterWindow,
  normalizeImportPathsResult,
  normalizeMergeChaptersResult,
  normalizeReRecognizeImpact,
  normalizeSplitChapterResult,
  toNativeCleanSpec,
  toNativeLevel,
  toNativeRecipe,
  toNativeRecognitionSpec,
} from './mappers/workbenchMapper'
import {
  normalizeApplyCleanResult,
  normalizeBookCleanReport,
  normalizeBookPlanResult,
  normalizeBookReplaceResult,
  normalizeBookSearchResult,
  normalizeBookSessionSnapshot,
  normalizeBuiltinCleanDef,
  normalizeChapterDiff,
  normalizeChapterMutationResult,
  normalizeOutputPreview,
  normalizeRevertChapterHunkResult,
  toNativeBookReplaceRequest,
  toNativeBookSearchRequest,
} from './mappers/workbenchPreviewMapper'

export const workbenchApi: WorkbenchPort = {
  async listBooks(): Promise<BookSummary[]> {
    const items = await WorkbenchAPI.ListBooks()
    return Array.isArray(items) ? items.map(normalizeBookSummary) : []
  },

  async parseBookFilename(path: string): Promise<BookMetadataPatch> {
    const parsed = await WorkbenchAPI.ParseBookFilename(path)
    return {
      name: parsed?.name ?? '',
      author: parsed?.author ?? '',
      genre: parsed?.genre ?? '',
    }
  },

  async importBook(path: string, meta: BookMetadataPatch, encoding = ''): Promise<BookState> {
    return normalizeBookState(
      await WorkbenchAPI.ImportBook(
        path,
        { name: meta.name, author: meta.author, genre: meta.genre },
        encoding,
      ),
    )
  },

  async importBookPaths(paths: string[]): Promise<ImportPathsResult> {
    return normalizeImportPathsResult(await WorkbenchAPI.ImportBookPaths(paths))
  },

  async updateBookMeta(bookId: string, patch: BookMetadataPatch): Promise<BookManifest> {
    return normalizeBookManifest(
      await WorkbenchAPI.UpdateBookMeta(bookId, {
        name: patch.name,
        author: patch.author,
        genre: patch.genre,
      }),
    )
  },

  async deleteBook(bookId: string): Promise<void> {
    await WorkbenchAPI.DeleteBook(bookId)
  },

  async openBook(bookId: string): Promise<BookSessionSnapshot> {
    return normalizeBookSessionSnapshot(await WorkbenchAPI.OpenBook(bookId))
  },

  async closeBook(bookId: string): Promise<void> {
    await WorkbenchAPI.CloseBook(bookId)
  },

  async readChapterWindow(
    bookId: string,
    chapterId: string,
    fromLine: number,
    maxLines = 10_000,
    maxBytes = 1024 * 1024,
  ): Promise<ChapterWindow> {
    return normalizeChapterWindow(
      await WorkbenchAPI.ReadChapterWindow(bookId, chapterId, fromLine, maxLines, maxBytes),
    )
  },

  async readChapterForEdit(bookId: string, chapterId: string): Promise<ChapterEditContent> {
    return normalizeChapterEditContent(await WorkbenchAPI.ReadChapterForEdit(bookId, chapterId))
  },

  async searchBook(bookId: string, req: BookSearchRequest): Promise<BookSearchResult> {
    return normalizeBookSearchResult(
      await WorkbenchAPI.SearchBook(bookId, toNativeBookSearchRequest(req)),
    )
  },

  async replaceBook(bookId: string, req: BookReplaceRequest): Promise<BookReplaceResult> {
    return normalizeBookReplaceResult(
      await WorkbenchAPI.ReplaceBook(bookId, toNativeBookReplaceRequest(req)),
    )
  },

  async saveChapterContent(
    bookId: string,
    chapterId: string,
    title: string | null,
    body: string,
  ): Promise<ChapterMutationResult> {
    return normalizeChapterMutationResult(
      await WorkbenchAPI.SaveChapterContent(bookId, chapterId, title, body),
    )
  },

  async diffChapter(bookId: string, chapterId: string): Promise<ChapterDiff> {
    return normalizeChapterDiff(await WorkbenchAPI.DiffChapter(bookId, chapterId))
  },

  async revertChapterHunk(
    bookId: string,
    chapterId: string,
    hunkIndex: number,
    expectedRevision: number,
  ): Promise<RevertChapterHunkResult> {
    return normalizeRevertChapterHunkResult(
      await WorkbenchAPI.RevertChapterHunk(bookId, chapterId, hunkIndex, expectedRevision),
    )
  },

  async revertChapter(bookId: string, chapterId: string): Promise<ChapterMutationResult> {
    return normalizeChapterMutationResult(await WorkbenchAPI.RevertChapter(bookId, chapterId))
  },

  async editChapterMeta(
    bookId: string,
    chapterId: string,
    title: string | null,
    level: HeadingLevel | null,
  ): Promise<ChapterMutationResult> {
    return normalizeChapterMutationResult(
      await WorkbenchAPI.EditChapterMeta(bookId, chapterId, title, toNativeLevel(level)),
    )
  },

  async splitChapter(
    bookId: string,
    chapterId: string,
    splitLine: number,
    newTitle: string,
    level: HeadingLevel,
  ): Promise<SplitChapterResult> {
    return normalizeSplitChapterResult(
      await WorkbenchAPI.SplitChapter(
        bookId,
        chapterId,
        splitLine,
        newTitle,
        toNativeLevel(level) ?? 3,
      ),
    )
  },

  async mergeChapters(
    bookId: string,
    chapterIds: string[],
    title = '',
  ): Promise<MergeChaptersResult> {
    return normalizeMergeChaptersResult(await WorkbenchAPI.MergeChapters(bookId, chapterIds, title))
  },

  async attachChapter(
    bookId: string,
    chapterId: string,
    direction: AttachDirection,
  ): Promise<MergeChaptersResult> {
    return normalizeMergeChaptersResult(
      await WorkbenchAPI.AttachChapter(bookId, chapterId, direction),
    )
  },

  async deleteChapters(bookId: string, chapterIds: string[]): Promise<BookState> {
    return normalizeBookState(await WorkbenchAPI.DeleteChapters(bookId, chapterIds))
  },

  async restoreChapters(bookId: string, chapterIds: string[]): Promise<BookState> {
    return normalizeBookState(await WorkbenchAPI.RestoreChapters(bookId, chapterIds))
  },

  async emptyTrash(bookId: string): Promise<BookState> {
    return normalizeBookState(await WorkbenchAPI.EmptyTrash(bookId))
  },

  async inspectReRecognizeImpact(bookId: string): Promise<ReRecognizeImpact> {
    return normalizeReRecognizeImpact(await WorkbenchAPI.InspectReRecognizeImpact(bookId))
  },

  async reRecognize(
    bookId: string,
    encoding: string,
    spec: RecognitionSpec,
    acknowledgeReset: boolean,
  ): Promise<BookState> {
    return normalizeBookState(
      await WorkbenchAPI.ReRecognize(
        bookId,
        encoding,
        toNativeRecognitionSpec(spec),
        acknowledgeReset,
      ),
    )
  },

  async previewClean(bookId: string, spec: CleanSpec): Promise<BookCleanReport> {
    return normalizeBookCleanReport(
      await WorkbenchAPI.PreviewClean(bookId, toNativeCleanSpec(spec)),
    )
  },

  async applyClean(bookId: string, spec: CleanSpec): Promise<ApplyCleanResult> {
    return normalizeApplyCleanResult(await WorkbenchAPI.ApplyClean(bookId, toNativeCleanSpec(spec)))
  },

  async saveRecipe(bookId: string, recipe: Recipe): Promise<void> {
    await WorkbenchAPI.SaveRecipe(bookId, toNativeRecipe(recipe))
  },

  async saveReadingPosition(bookId: string, chapterId: string, line: number): Promise<void> {
    await WorkbenchAPI.SaveReadingPosition(bookId, chapterId, line)
  },

  async previewPlan(bookId: string, recipe: Recipe): Promise<BookPlanResult> {
    return normalizeBookPlanResult(await WorkbenchAPI.PreviewPlan(bookId, toNativeRecipe(recipe)))
  },

  async previewOutput(
    bookId: string,
    recipe: Recipe,
    fileIndex: number,
    isToc: boolean,
    maxBytes = 128 * 1024,
  ): Promise<OutputPreviewResult> {
    return normalizeOutputPreview(
      await WorkbenchAPI.PreviewOutput(bookId, toNativeRecipe(recipe), fileIndex, isToc, maxBytes),
    )
  },

  async executeExport(bookId: string, recipe: Recipe) {
    return normalizeTaskSummary(await WorkbenchAPI.ExecuteExport(bookId, toNativeRecipe(recipe)))
  },

  async supportedCharsets(): Promise<string[]> {
    const list = await WorkbenchAPI.SupportedCharsets()
    return Array.isArray(list) ? list : ['UTF-8', 'GB18030']
  },

  async builtinCleanRules(): Promise<BuiltinCleanDef[]> {
    const defs = await WorkbenchAPI.BuiltinCleanRules()
    return Array.isArray(defs) ? defs.map(normalizeBuiltinCleanDef) : []
  },

  subscribeBookUpdated(listener: (event: BookUpdatedEvent) => void): () => void {
    return Events.On(SESSION_UPDATED_EVENT, (ev) => {
      const data = ev?.data
      if (!data || typeof data !== 'object') return
      const bookId = typeof data.sessionId === 'string' ? data.sessionId : ''
      if (!bookId) return
      listener({
        bookId,
        revision: typeof data.revision === 'number' ? data.revision : 0,
        part: typeof data.part === 'string' ? data.part : '',
      })
    })
  },
}
