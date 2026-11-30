import type { HeadingLevel } from '@/types/recipe'
import type { BookState, ChapterEditContent, ChapterWindow } from '@/types/workbench'
import { deepClone } from '@/utils/clone'
import {
  byteLength,
  countLines,
  countRunes,
  recomputeStats,
  simpleHash,
  type PreviewBookRecord,
} from './fixtures/bookFixture'

const MAX_EDIT_BYTES = 512 * 1024
const MAX_EDIT_LINES = 10_000

export function readPreviewChapterWindow(
  rec: PreviewBookRecord,
  chapterId: string,
  fromLine: number,
  maxLines = 400,
  maxBytes = 256 * 1024,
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
): { state: BookState; changed: boolean } {
  const ch = rec.outline.chapters.find((c) => c.id === chapterId)
  if (!ch) throw new Error(JSON.stringify({ code: 'not_found' }))
  const norm = body.replace(/\r\n/g, '\n').replace(/\r/g, '\n')
  const prevBody = rec.bodies.get(chapterId) ?? ''
  const nextTitle = title !== null ? title.trim() : ''
  const titleChanged = Boolean(nextTitle && nextTitle !== ch.title)
  const bodyChanged = norm !== prevBody
  if (!bodyChanged && !titleChanged) {
    return { state: deepClone({ book: rec.book, outline: rec.outline }), changed: false }
  }
  if (titleChanged) ch.title = nextTitle
  if (bodyChanged) {
    rec.bodies.set(chapterId, norm)
    ch.lines = countLines(norm)
    ch.bytes = byteLength(norm)
    ch.contentSha256 = simpleHash(norm)
    ch.edited = true
  }
  const now = new Date().toISOString()
  ch.runes = countRunes(norm) + (ch.hasTitleLine ? countRunes(ch.title) : 0)
  ch.updatedAt = now
  rec.book.stats = recomputeStats(rec.outline, rec.book.stats.cleanAppliedCount)
  rec.book.revision += 1
  rec.book.updatedAt = now
  return { state: deepClone({ book: rec.book, outline: rec.outline }), changed: true }
}

export function editPreviewChapterMeta(
  rec: PreviewBookRecord,
  chapterId: string,
  title: string | null,
  level: HeadingLevel | null,
): BookState {
  const ch = rec.outline.chapters.find((c) => c.id === chapterId)
  if (!ch) throw new Error(JSON.stringify({ code: 'not_found' }))
  if (title !== null && title.trim()) ch.title = title.trim()
  if (level !== null) ch.level = level
  const body = rec.bodies.get(chapterId) ?? ''
  const now = new Date().toISOString()
  ch.runes = countRunes(body) + (ch.hasTitleLine ? countRunes(ch.title) : 0)
  ch.updatedAt = now
  rec.book.stats = recomputeStats(rec.outline, rec.book.stats.cleanAppliedCount)
  rec.book.revision += 1
  rec.book.updatedAt = now
  return deepClone({ book: rec.book, outline: rec.outline })
}
