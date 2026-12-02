import type { WorkbenchPort } from '@/api/ports'
import type { CleanSpec, HeadingLevel, Recipe, RecognitionSpec } from '@/types/recipe'
import type { BookSearchRequest, BookSearchResult } from '@/types/search'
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
import { deepClone } from '@/utils/clone'
import {
  createPreviewBookRecord,
  createSeedPreviewLibrary,
  PREVIEW_BUILTIN_CLEAN_DEFS,
  PREVIEW_SUPPORTED_CHARSETS,
  recomputeStats,
  toBookSummary,
  type PreviewBookRecord,
} from './fixtures/bookFixture'
import { parsePreviewBookFilename } from './fixtures/bookMeta'
import { addPreviewTask } from './tasks'
import {
  diffPreviewChapter,
  editPreviewChapterMeta,
  readPreviewChapterForEdit,
  readPreviewChapterWindow,
  revertPreviewChapter,
  revertPreviewChapterHunk,
  savePreviewChapterContent,
} from './workbenchChapter'
import { applyPreviewClean, runPreviewClean } from './workbenchClean'
import { buildPreviewPlan, renderPreviewOutput } from './workbenchPlan'
import { searchPreviewBook } from './workbenchSearch'
import {
  attachPreviewChapter,
  deletePreviewChapters,
  emptyPreviewTrash,
  mergePreviewChapters,
  reRecognizePreviewBook,
  restorePreviewChapters,
  splitPreviewChapter,
} from './workbenchStructure'

const libraryBooks = new Map<string, PreviewBookRecord>()
const bookListeners = new Set<(event: BookUpdatedEvent) => void>()

function seedIfEmpty() {
  if (libraryBooks.size > 0) return
  for (const rec of createSeedPreviewLibrary()) libraryBooks.set(rec.book.id, rec)
}

export function resetPreviewWorkbench() {
  libraryBooks.clear()
  for (const rec of createSeedPreviewLibrary()) libraryBooks.set(rec.book.id, rec)
}

export function registerPreviewBook(record: PreviewBookRecord): BookState {
  seedIfEmpty()
  libraryBooks.set(record.book.id, record)
  return deepClone({ book: record.book, outline: record.outline })
}

function requireBook(bookId: string): PreviewBookRecord {
  seedIfEmpty()
  const rec = libraryBooks.get(bookId)
  if (!rec) throw new Error(JSON.stringify({ code: 'not_found' }))
  return rec
}

function emitUpdated(rec: PreviewBookRecord, part: string) {
  for (const listener of bookListeners) {
    listener({ bookId: rec.book.id, revision: rec.book.revision, part })
  }
}

function bumpBook(rec: PreviewBookRecord, cleanCount = rec.book.stats.cleanAppliedCount) {
  const now = new Date().toISOString()
  rec.book.stats = recomputeStats(
    rec.outline,
    cleanCount,
    Boolean(rec.book.stats.structureModified),
  )
  rec.book.revision += 1
  rec.book.updatedAt = now
  return now
}

export const workbenchApi: WorkbenchPort = {
  async listBooks(): Promise<BookSummary[]> {
    seedIfEmpty()
    return Array.from(libraryBooks.values())
      .map((rec) => toBookSummary(rec.book))
      .sort((a, b) => b.lastOpenedAt.localeCompare(a.lastOpenedAt))
  },

  async parseBookFilename(path: string): Promise<BookMetadataPatch> {
    return parsePreviewBookFilename(path)
  },

  async importBook(path: string, meta: BookMetadataPatch, encoding = ''): Promise<BookState> {
    seedIfEmpty()
    const rec = createPreviewBookRecord({
      originPath: path,
      name: meta.name,
      author: meta.author,
      genre: meta.genre,
      encoding: encoding || undefined,
    })
    libraryBooks.set(rec.book.id, rec)
    return deepClone({ book: rec.book, outline: rec.outline })
  },

  async importBookPaths(paths: string[]): Promise<ImportPathsResult> {
    seedIfEmpty()
    const imported: BookSummary[] = []
    for (const p of paths) {
      const trimmed = p.trim()
      if (!trimmed) continue
      const rec = createPreviewBookRecord({ originPath: trimmed })
      libraryBooks.set(rec.book.id, rec)
      imported.push(toBookSummary(rec.book))
    }
    return { imported, failed: [] }
  },

  async updateBookMeta(bookId: string, patch: BookMetadataPatch): Promise<BookManifest> {
    const rec = requireBook(bookId)
    const name = patch.name.trim()
    if (!name) throw new Error(JSON.stringify({ code: 'invalid_config' }))
    rec.book.name = name
    rec.book.author = patch.author.trim() || undefined
    rec.book.genre = patch.genre.trim() || undefined
    bumpBook(rec)
    emitUpdated(rec, 'meta')
    return deepClone(rec.book)
  },

  async deleteBook(bookId: string): Promise<void> {
    requireBook(bookId)
    libraryBooks.delete(bookId)
  },

  async openBook(bookId: string): Promise<BookSessionSnapshot> {
    const rec = requireBook(bookId)
    rec.book.lastOpenedAt = new Date().toISOString()
    return deepClone({ book: rec.book, outline: rec.outline, recipe: rec.recipe })
  },

  async closeBook(_bookId: string): Promise<void> {},

  async readChapterWindow(
    bookId: string,
    chapterId: string,
    fromLine: number,
    maxLines = 10_000,
    maxBytes = 1024 * 1024,
  ): Promise<ChapterWindow> {
    return readPreviewChapterWindow(requireBook(bookId), chapterId, fromLine, maxLines, maxBytes)
  },

  async readChapterForEdit(bookId: string, chapterId: string): Promise<ChapterEditContent> {
    return readPreviewChapterForEdit(requireBook(bookId), chapterId)
  },

  async searchBook(bookId: string, req: BookSearchRequest): Promise<BookSearchResult> {
    return searchPreviewBook(requireBook(bookId), req)
  },

  async saveChapterContent(
    bookId: string,
    chapterId: string,
    title: string | null,
    body: string,
  ): Promise<ChapterMutationResult> {
    const rec = requireBook(bookId)
    const res = savePreviewChapterContent(rec, chapterId, title, body)
    if (res.changed) emitUpdated(rec, 'chapter')
    return res.result
  },

  async diffChapter(bookId: string, chapterId: string): Promise<ChapterDiff> {
    return diffPreviewChapter(requireBook(bookId), chapterId)
  },

  async revertChapterHunk(
    bookId: string,
    chapterId: string,
    hunkIndex: number,
    expectedRevision: number,
  ): Promise<RevertChapterHunkResult> {
    const rec = requireBook(bookId)
    const res = revertPreviewChapterHunk(rec, chapterId, hunkIndex, expectedRevision)
    emitUpdated(rec, 'chapter')
    return res
  },

  async revertChapter(bookId: string, chapterId: string): Promise<ChapterMutationResult> {
    const rec = requireBook(bookId)
    const res = revertPreviewChapter(rec, chapterId)
    if (res.changed) emitUpdated(rec, 'chapter')
    return res.result
  },

  async editChapterMeta(
    bookId: string,
    chapterId: string,
    title: string | null,
    level: HeadingLevel | null,
  ): Promise<ChapterMutationResult> {
    const rec = requireBook(bookId)
    const res = editPreviewChapterMeta(rec, chapterId, title, level)
    emitUpdated(rec, 'outline')
    return res
  },

  async splitChapter(
    bookId: string,
    chapterId: string,
    splitLine: number,
    newTitle: string,
    level: HeadingLevel,
  ): Promise<SplitChapterResult> {
    const rec = requireBook(bookId)
    const res = splitPreviewChapter(rec, chapterId, splitLine, newTitle, level)
    emitUpdated(rec, 'outline')
    return res
  },

  async mergeChapters(
    bookId: string,
    chapterIds: string[],
    title = '',
  ): Promise<MergeChaptersResult> {
    const rec = requireBook(bookId)
    const res = mergePreviewChapters(rec, chapterIds, title, 0)
    emitUpdated(rec, 'outline')
    return res
  },

  async attachChapter(
    bookId: string,
    chapterId: string,
    direction: AttachDirection,
  ): Promise<MergeChaptersResult> {
    const rec = requireBook(bookId)
    const res = attachPreviewChapter(rec, chapterId, direction)
    emitUpdated(rec, 'outline')
    return res
  },

  async deleteChapters(bookId: string, chapterIds: string[]): Promise<BookState> {
    const rec = requireBook(bookId)
    const state = deletePreviewChapters(rec, chapterIds)
    emitUpdated(rec, 'outline')
    return state
  },

  async restoreChapters(bookId: string, chapterIds: string[]): Promise<BookState> {
    const rec = requireBook(bookId)
    const state = restorePreviewChapters(rec, chapterIds)
    emitUpdated(rec, 'outline')
    return state
  },

  async emptyTrash(bookId: string): Promise<BookState> {
    const rec = requireBook(bookId)
    const state = emptyPreviewTrash(rec)
    emitUpdated(rec, 'trash')
    return state
  },

  async inspectReRecognizeImpact(bookId: string): Promise<ReRecognizeImpact> {
    const rec = requireBook(bookId)
    return {
      editedChapters: rec.book.stats.editedChapters,
      trashedChapters: rec.book.stats.trashedChapters,
      cleanAppliedCount: rec.book.stats.cleanAppliedCount,
      runningTasks: 0,
    }
  },

  async reRecognize(
    bookId: string,
    encoding: string,
    spec: RecognitionSpec,
    acknowledgeReset: boolean,
  ): Promise<BookState> {
    const rec = requireBook(bookId)
    const state = reRecognizePreviewBook(rec, encoding, spec, acknowledgeReset)
    emitUpdated(rec, 'recognize')
    return state
  },

  async previewClean(bookId: string, spec: CleanSpec): Promise<BookCleanReport> {
    return runPreviewClean(requireBook(bookId), spec).report
  },

  async applyClean(bookId: string, spec: CleanSpec): Promise<ApplyCleanResult> {
    const rec = requireBook(bookId)
    const { result, changed } = applyPreviewClean(rec, spec)
    if (changed) emitUpdated(rec, 'clean')
    return result
  },

  async saveRecipe(bookId: string, recipe: Recipe): Promise<void> {
    requireBook(bookId).recipe = deepClone(recipe)
  },

  async previewPlan(bookId: string, recipe: Recipe): Promise<BookPlanResult> {
    return buildPreviewPlan(requireBook(bookId), recipe)
  },

  async previewOutput(
    bookId: string,
    recipe: Recipe,
    fileIndex: number,
    isToc: boolean,
    maxBytes = 128 * 1024,
  ): Promise<OutputPreviewResult> {
    return renderPreviewOutput(requireBook(bookId), recipe, fileIndex, isToc, maxBytes)
  },

  async executeExport(bookId: string, recipe: Recipe) {
    const rec = requireBook(bookId)
    const planRes = buildPreviewPlan(rec, recipe)
    if (!planRes.plan || planRes.planError) {
      throw new Error(JSON.stringify({ code: planRes.planError || 'recipe.invalid' }))
    }
    const now = new Date().toISOString()
    const files = planRes.plan.files.map((f) => ({
      path: `${planRes.plan!.outputDir}/${f.fileName}`,
      fileName: f.fileName,
      size: f.estimatedLen,
      segmentIndex: f.index,
    }))
    return addPreviewTask({
      id: `task-${Date.now()}`,
      bookId: rec.book.id,
      kind: 'single',
      name: rec.book.name,
      status: 'completed',
      stage: 'write',
      progress: 100,
      revision: 2,
      attempt: 1,
      outputFormat: recipe.output.format,
      splitMode: recipe.split.mode,
      sourcePath: rec.book.source.originPath,
      encoding: rec.book.source.encoding.charset,
      recipe: deepClone(recipe),
      outputDir: planRes.plan.outputDir,
      files,
      fileCount: files.length,
      totalSize: files.reduce((sum, f) => sum + f.size, 0),
      createdAt: now,
      updatedAt: now,
      finishedAt: now,
    })
  },

  async supportedCharsets(): Promise<string[]> {
    return [...PREVIEW_SUPPORTED_CHARSETS]
  },

  async builtinCleanRules(): Promise<BuiltinCleanDef[]> {
    return PREVIEW_BUILTIN_CLEAN_DEFS.map((d) => deepClone(d))
  },

  subscribeBookUpdated(listener: (event: BookUpdatedEvent) => void): () => void {
    bookListeners.add(listener)
    return () => {
      bookListeners.delete(listener)
    }
  },
}
