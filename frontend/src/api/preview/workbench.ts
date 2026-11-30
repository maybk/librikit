import type { WorkbenchPort } from '@/api/ports'
import type { CleanSpec, HeadingLevel, Recipe, RecognitionSpec } from '@/types/recipe'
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
  ChapterEditContent,
  ChapterWindow,
  ImportPathsResult,
  MergeChaptersResult,
  OutputPreviewResult,
  ReRecognizeImpact,
  SplitChapterResult,
} from '@/types/workbench'
import { deepClone } from '@/utils/clone'
import { validateRecognitionSpec } from '@/validate/recipe'
import {
  byteLength,
  countLines,
  countRunes,
  createPreviewBookRecord,
  createSeedPreviewLibrary,
  PREVIEW_BUILTIN_CLEAN_DEFS,
  PREVIEW_SUPPORTED_CHARSETS,
  recomputeStats,
  simpleHash,
  toBookSummary,
  type PreviewBookRecord,
} from './fixtures/bookFixture'
import { parsePreviewBookFilename } from './fixtures/bookMeta'
import { addPreviewTask } from './tasks'
import {
  editPreviewChapterMeta,
  readPreviewChapterForEdit,
  readPreviewChapterWindow,
  savePreviewChapterContent,
} from './workbenchChapter'
import { runPreviewClean } from './workbenchClean'
import { buildPreviewPlan, renderPreviewOutput } from './workbenchPlan'
import {
  attachPreviewChapter,
  deletePreviewChapters,
  emptyPreviewTrash,
  mergePreviewChapters,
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
  rec.book.stats = recomputeStats(rec.outline, cleanCount)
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
    maxLines = 400,
    maxBytes = 256 * 1024,
  ): Promise<ChapterWindow> {
    return readPreviewChapterWindow(requireBook(bookId), chapterId, fromLine, maxLines, maxBytes)
  },

  async readChapterForEdit(bookId: string, chapterId: string): Promise<ChapterEditContent> {
    return readPreviewChapterForEdit(requireBook(bookId), chapterId)
  },

  async saveChapterContent(
    bookId: string,
    chapterId: string,
    title: string | null,
    body: string,
  ): Promise<BookState> {
    const rec = requireBook(bookId)
    const res = savePreviewChapterContent(rec, chapterId, title, body)
    if (res.changed) emitUpdated(rec, 'chapter')
    return res.state
  },

  async editChapterMeta(
    bookId: string,
    chapterId: string,
    title: string | null,
    level: HeadingLevel | null,
  ): Promise<BookState> {
    const rec = requireBook(bookId)
    const state = editPreviewChapterMeta(rec, chapterId, title, level)
    emitUpdated(rec, 'outline')
    return state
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
    if (validateRecognitionSpec(spec)) {
      throw new Error(JSON.stringify({ code: 'recipe.invalid' }))
    }
    const rec = requireBook(bookId)
    const hasImpact =
      rec.book.stats.editedChapters > 0 ||
      rec.book.stats.trashedChapters > 0 ||
      rec.book.stats.cleanAppliedCount > 0
    if (hasImpact && !acknowledgeReset) {
      throw new Error(JSON.stringify({ code: 'book.reset_confirmation_required' }))
    }
    if (encoding.trim() && !rec.book.source.isMerged) {
      rec.book.source.encoding = { charset: encoding.trim(), confidence: 1, method: 'manual' }
    }
    rec.book.recognition = deepClone(spec)
    rec.outline.chapters = deepClone(rec.originalChapters)
    rec.outline.trash = []
    rec.bodies = new Map(rec.originalBodies)
    rec.book.sourceRevision += 1
    bumpBook(rec, 0)
    emitUpdated(rec, 'recognize')
    return deepClone({ book: rec.book, outline: rec.outline })
  },

  async previewClean(bookId: string, spec: CleanSpec): Promise<BookCleanReport> {
    return runPreviewClean(requireBook(bookId), spec).report
  },

  async applyClean(bookId: string, spec: CleanSpec): Promise<ApplyCleanResult> {
    const rec = requireBook(bookId)
    const { report, cleanedBodies } = runPreviewClean(rec, spec)
    if (report.changed) {
      const now = new Date().toISOString()
      for (const ch of rec.outline.chapters) {
        const nextBody = cleanedBodies.get(ch.id)
        if (nextBody === undefined) continue
        rec.bodies.set(ch.id, nextBody)
        ch.lines = countLines(nextBody)
        ch.bytes = byteLength(nextBody)
        ch.runes = countRunes(nextBody) + (ch.hasTitleLine ? countRunes(ch.title) : 0)
        ch.contentSha256 = simpleHash(nextBody)
        ch.cleaned = true
        ch.updatedAt = now
      }
      bumpBook(rec, rec.book.stats.cleanAppliedCount + 1)
      emitUpdated(rec, 'clean')
    }
    return { state: deepClone({ book: rec.book, outline: rec.outline }), report }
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
      sourcePath: rec.book.source.originPath,
      encoding: rec.book.source.encoding.charset,
      recipe: deepClone(recipe),
      outputDir: planRes.plan.outputDir,
      files,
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
