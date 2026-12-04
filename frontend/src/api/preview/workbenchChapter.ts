import type { HeadingLevel } from '@/types/recipe'
import type {
  ChapterDiff,
  ChapterEditContent,
  ChapterEntry,
  ChapterMutationResult,
  ChapterWindow,
  ReadingPosition,
  RevertChapterHunkResult,
} from '@/types/workbench'
import { deepClone } from '@/utils/clone'
import {
  byteLength,
  countLines,
  countRunes,
  recomputeStats,
  simpleHash,
  type PreviewBookRecord,
} from './fixtures/bookFixture'
import { comparePreviewText, revertPreviewHunk } from './previewDiff'
import { refreshPreviewDiagnostics, syncPreviewChapterOrdinal } from './workbenchDiagnostics'

const MAX_EDIT_BYTES = 512 * 1024
const MAX_EDIT_LINES = 10_000

export function isPreviewChapterModified(ch: ChapterEntry): boolean {
  const bodyChanged = Boolean(ch.originalSha256) && ch.contentSha256 !== ch.originalSha256
  const titleChanged =
    ch.hasTitleLine && Boolean(ch.originalDisplay) && ch.title !== ch.originalDisplay
  return bodyChanged || titleChanged
}

function syncChapterBaseline(rec: PreviewBookRecord, ch: ChapterEntry) {
  ch.edited = isPreviewChapterModified(ch)
  if (ch.originalSha256 && ch.contentSha256 === ch.originalSha256) {
    rec.baselines.delete(ch.id)
  }
}

export function readPreviewChapterWindow(
  rec: PreviewBookRecord,
  chapterId: string,
  fromLine: number,
  maxLines = 10_000,
  maxBytes = 1024 * 1024,
): ChapterWindow {
  const body = rec.bodies.get(chapterId)
  if (body === undefined) throw new Error(JSON.stringify({ code: 'not_found' }))
  if (body === '') {
    return {
      chapterId,
      startLine: 0,
      endLine: -1,
      totalLines: 0,
      lines: [],
      hasPrev: false,
      truncated: false,
      nextLine: 0,
    }
  }
  const allLines = body.split('\n')
  const start = Math.max(0, Math.min(fromLine, allLines.length))
  const picked: string[] = []
  let bytes = 0
  let truncated = false
  for (let i = start; i < allLines.length; i += 1) {
    const line = allLines[i]!
    if (picked.length >= maxLines || (picked.length > 0 && bytes + line.length + 1 > maxBytes)) {
      truncated = true
      break
    }
    picked.push(line)
    bytes += line.length + 1
  }
  const endLine = start + picked.length - 1
  return {
    chapterId,
    startLine: start,
    endLine,
    totalLines: allLines.length,
    lines: picked,
    hasPrev: start > 0 && allLines.length > 0,
    truncated,
    nextLine: truncated ? endLine + 1 : 0,
  }
}

export function readPreviewChapterForEdit(
  rec: PreviewBookRecord,
  chapterId: string,
): ChapterEditContent {
  const ch = rec.outline.chapters.find((c) => c.id === chapterId)
  if (!ch) throw new Error(JSON.stringify({ code: 'not_found' }))
  const text = rec.bodies.get(chapterId) ?? ''
  if (byteLength(text) > MAX_EDIT_BYTES || countLines(text) > MAX_EDIT_LINES) {
    throw new Error(JSON.stringify({ code: 'book.chapter_too_large' }))
  }
  return { chapter: deepClone(ch), text, bookRevision: rec.book.revision }
}

export function savePreviewChapterContent(
  rec: PreviewBookRecord,
  chapterId: string,
  title: string | null,
  body: string,
): { result: ChapterMutationResult; changed: boolean } {
  const ch = rec.outline.chapters.find((c) => c.id === chapterId)
  if (!ch) throw new Error(JSON.stringify({ code: 'not_found' }))
  const norm = body.replace(/\r\n/g, '\n').replace(/\r/g, '\n')
  const prevBody = rec.bodies.get(chapterId) ?? ''
  const nextTitle = title !== null ? title.trim() : ''
  const titleChanged = Boolean(nextTitle && nextTitle !== ch.title)
  const bodyChanged = norm !== prevBody
  if (!bodyChanged && !titleChanged) {
    return { result: deepClone({ book: rec.book, chapter: ch }), changed: false }
  }
  if (bodyChanged && !rec.baselines.has(chapterId)) {
    if (ch.originalSha256 && ch.contentSha256 === ch.originalSha256) {
      rec.baselines.set(chapterId, prevBody)
    }
  }
  if (titleChanged) {
    ch.title = nextTitle
    syncPreviewChapterOrdinal(ch, true)
  }
  if (bodyChanged) {
    rec.bodies.set(chapterId, norm)
    ch.lines = countLines(norm)
    ch.bytes = byteLength(norm)
    ch.contentSha256 = simpleHash(norm)
  }
  syncChapterBaseline(rec, ch)
  const now = new Date().toISOString()
  ch.runes = countRunes(norm) + (ch.hasTitleLine ? countRunes(ch.title) : 0)
  ch.updatedAt = now
  refreshPreviewDiagnostics(rec, new Set([chapterId]))
  rec.book.stats = recomputeStats(
    rec.outline,
    rec.book.stats.cleanAppliedCount,
    Boolean(rec.book.stats.structureModified),
  )
  rec.book.revision += 1
  rec.book.updatedAt = now
  return { result: deepClone({ book: rec.book, chapter: ch }), changed: true }
}

export function editPreviewChapterMeta(
  rec: PreviewBookRecord,
  chapterId: string,
  title: string | null,
  level: HeadingLevel | null,
): ChapterMutationResult {
  const ch = rec.outline.chapters.find((c) => c.id === chapterId)
  if (!ch) throw new Error(JSON.stringify({ code: 'not_found' }))
  const nextTitle = title !== null ? title.trim() : ''
  const titleChanged = Boolean(nextTitle && nextTitle !== ch.title)
  if (titleChanged) {
    ch.title = nextTitle
    syncPreviewChapterOrdinal(ch, true)
  }
  const levelChanged = level !== null && level !== ch.level
  if (level !== null) ch.level = level
  syncChapterBaseline(rec, ch)
  const body = rec.bodies.get(chapterId) ?? ''
  const now = new Date().toISOString()
  ch.runes = countRunes(body) + (ch.hasTitleLine ? countRunes(ch.title) : 0)
  ch.updatedAt = now
  refreshPreviewDiagnostics(rec, new Set([chapterId]))
  rec.book.stats = recomputeStats(
    rec.outline,
    rec.book.stats.cleanAppliedCount,
    Boolean(rec.book.stats.structureModified) || levelChanged,
  )
  rec.book.revision += 1
  rec.book.updatedAt = now
  return deepClone({ book: rec.book, chapter: ch })
}

export function diffPreviewChapter(rec: PreviewBookRecord, chapterId: string): ChapterDiff {
  const ch = rec.outline.chapters.find((c) => c.id === chapterId)
  if (!ch) throw new Error(JSON.stringify({ code: 'not_found' }))
  const currentBody = rec.bodies.get(chapterId) ?? ''
  const hasBaseline = rec.baselines.has(chapterId)
  const originalBody = hasBaseline ? (rec.baselines.get(chapterId) ?? '') : currentBody
  const bodyDifferent = Boolean(ch.originalSha256) && ch.contentSha256 !== ch.originalSha256
  const titleChanged =
    ch.hasTitleLine && Boolean(ch.originalDisplay) && ch.title !== ch.originalDisplay
  const canRevert = (bodyDifferent && hasBaseline) || titleChanged

  const diffRes =
    bodyDifferent && hasBaseline
      ? comparePreviewText(originalBody, currentBody)
      : { changed: false, addedLines: 0, deletedLines: 0, hunks: [] }

  return {
    bookId: rec.book.id,
    bookRevision: rec.book.revision,
    chapterId,
    canRevert,
    titleChanged,
    originalTitle: ch.originalDisplay || ch.title,
    currentTitle: ch.title,
    bodyChanged: diffRes.changed,
    addedLines: diffRes.addedLines,
    deletedLines: diffRes.deletedLines,
    truncated: false,
    hunks: diffRes.hunks,
  }
}

export function revertPreviewChapterHunk(
  rec: PreviewBookRecord,
  chapterId: string,
  hunkIndex: number,
  expectedRevision: number,
): RevertChapterHunkResult {
  const ch = rec.outline.chapters.find((c) => c.id === chapterId)
  if (!ch) throw new Error(JSON.stringify({ code: 'not_found' }))
  if (expectedRevision > 0 && expectedRevision !== rec.book.revision) {
    throw new Error(JSON.stringify({ code: 'book.revision_conflict' }))
  }
  const baseline = rec.baselines.get(chapterId)
  if (baseline === undefined) {
    throw new Error(JSON.stringify({ code: 'not_found' }))
  }
  const currentBody = rec.bodies.get(chapterId) ?? ''
  const nextBody = revertPreviewHunk(baseline, currentBody, hunkIndex)
  if (nextBody === null) {
    throw new Error(JSON.stringify({ code: 'invalid_config' }))
  }
  rec.bodies.set(chapterId, nextBody)
  ch.lines = countLines(nextBody)
  ch.bytes = byteLength(nextBody)
  ch.runes = countRunes(nextBody) + (ch.hasTitleLine ? countRunes(ch.title) : 0)
  ch.contentSha256 = simpleHash(nextBody)
  syncChapterBaseline(rec, ch)
  const now = new Date().toISOString()
  ch.updatedAt = now
  refreshPreviewDiagnostics(rec)
  rec.book.stats = recomputeStats(
    rec.outline,
    rec.book.stats.cleanAppliedCount,
    Boolean(rec.book.stats.structureModified),
  )
  rec.book.revision += 1
  rec.book.updatedAt = now
  return {
    book: deepClone(rec.book),
    chapter: deepClone(ch),
    diff: diffPreviewChapter(rec, chapterId),
  }
}

export function revertPreviewChapter(
  rec: PreviewBookRecord,
  chapterId: string,
): { result: ChapterMutationResult; changed: boolean } {
  const ch = rec.outline.chapters.find((c) => c.id === chapterId)
  if (!ch) throw new Error(JSON.stringify({ code: 'not_found' }))
  let changed = false
  if (rec.baselines.has(chapterId)) {
    const baseline = rec.baselines.get(chapterId) ?? ''
    rec.bodies.set(chapterId, baseline)
    ch.lines = countLines(baseline)
    ch.bytes = byteLength(baseline)
    ch.contentSha256 = simpleHash(baseline)
    rec.baselines.delete(chapterId)
    changed = true
  }
  if (ch.hasTitleLine && ch.originalDisplay && ch.title !== ch.originalDisplay) {
    ch.title = ch.originalDisplay
    syncPreviewChapterOrdinal(ch, true)
    changed = true
  }
  if (!changed && !ch.edited) {
    return { result: deepClone({ book: rec.book, chapter: ch }), changed: false }
  }
  ch.edited = false
  const body = rec.bodies.get(chapterId) ?? ''
  const now = new Date().toISOString()
  ch.runes = countRunes(body) + (ch.hasTitleLine ? countRunes(ch.title) : 0)
  ch.updatedAt = now
  refreshPreviewDiagnostics(rec)
  rec.book.stats = recomputeStats(
    rec.outline,
    rec.book.stats.cleanAppliedCount,
    Boolean(rec.book.stats.structureModified),
  )
  rec.book.revision += 1
  rec.book.updatedAt = now
  return { result: deepClone({ book: rec.book, chapter: ch }), changed: true }
}

export function resolvePreviewReadingPosition(rec: PreviewBookRecord): ReadingPosition | null {
  const pos = rec.readingPosition
  if (!pos) return null
  const ch = rec.outline.chapters.find((c) => c.id === pos.chapterId)
  if (!ch) return null
  const clamped = ch.lines <= 0 ? 0 : Math.min(Math.max(0, pos.line), ch.lines - 1)
  return { chapterId: pos.chapterId, line: clamped, updatedAt: pos.updatedAt }
}

export function savePreviewReadingPosition(
  rec: PreviewBookRecord,
  chapterId: string,
  line: number,
): void {
  if (!chapterId.trim() || line < 0) throw new Error(JSON.stringify({ code: 'invalid_config' }))
  rec.readingPosition = { chapterId, line: Math.trunc(line), updatedAt: new Date().toISOString() }
}
