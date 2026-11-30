import { MANUAL_SPLIT_RULE_ID } from '@/domain/workbench'
import type { HeadingLevel } from '@/types/recipe'
import type {
  AttachDirection,
  BookState,
  ChapterEntry,
  MergeChaptersResult,
  SplitChapterResult,
  TrashedChapter,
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

function bumpRecord(rec: PreviewBookRecord): string {
  const now = new Date().toISOString()
  rec.book.stats = recomputeStats(rec.outline, rec.book.stats.cleanAppliedCount)
  rec.book.revision += 1
  rec.book.updatedAt = now
  return now
}

export function splitPreviewChapter(
  rec: PreviewBookRecord,
  chapterId: string,
  splitLine: number,
  newTitle: string,
  level: HeadingLevel,
): SplitChapterResult {
  const idx = rec.outline.chapters.findIndex((c) => c.id === chapterId)
  if (idx < 0) throw new Error(JSON.stringify({ code: 'not_found' }))
  const orig = rec.outline.chapters[idx]!
  const lines = (rec.bodies.get(chapterId) ?? '').split('\n')
  const minLine = orig.hasTitleLine ? 0 : 1
  if (splitLine < minLine || splitLine >= lines.length) {
    throw new Error(JSON.stringify({ code: 'invalid_config' }))
  }
  const leftLines = lines.slice(0, splitLine)
  const anchor = lines[splitLine] ?? ''
  const trimmedNew = newTitle.trim()
  const trimmedAnchor = anchor.trim()
  const stripAnchor = !trimmedNew || trimmedNew === trimmedAnchor
  const rightTitle = trimmedNew || trimmedAnchor || 'Untitled'
  const rightLines = stripAnchor ? lines.slice(splitLine + 1) : lines.slice(splitLine)

  const leftBody = leftLines.join('\n')
  const rightBody = rightLines.join('\n')
  const newId = `ch-split-${Date.now()}-${Math.random().toString(16).slice(2, 6)}`
  rec.bodies.set(orig.id, leftBody)
  rec.bodies.set(newId, rightBody)

  const now = new Date().toISOString()
  orig.lines = leftLines.length
  orig.bytes = byteLength(leftBody)
  orig.runes = countRunes(leftBody) + (orig.hasTitleLine ? countRunes(orig.title) : 0)
  orig.contentSha256 = simpleHash(leftBody)
  orig.updatedAt = now

  const rightEntry: ChapterEntry = {
    id: newId,
    kind: 'heading',
    title: rightTitle,
    rawTitle: stripAnchor ? anchor : rightTitle,
    originalDisplay: rightTitle,
    level,
    hasTitleLine: true,
    runes: countRunes(rightBody) + countRunes(rightTitle),
    lines: rightLines.length,
    bytes: byteLength(rightBody),
    contentSha256: simpleHash(rightBody),
    ruleId: MANUAL_SPLIT_RULE_ID,
    confidence: 1,
    edited: orig.edited,
    cleaned: orig.cleaned,
    updatedAt: now,
  }
  rec.outline.chapters.splice(idx + 1, 0, rightEntry)
  bumpRecord(rec)
  return {
    state: deepClone({ book: rec.book, outline: rec.outline }),
    newChapterId: newId,
  }
}

export function attachPreviewChapter(
  rec: PreviewBookRecord,
  chapterId: string,
  direction: AttachDirection,
): MergeChaptersResult {
  const idx = rec.outline.chapters.findIndex((c) => c.id === chapterId)
  if (idx < 0) throw new Error(JSON.stringify({ code: 'not_found' }))
  if (direction === 'previous') {
    if (idx === 0) throw new Error(JSON.stringify({ code: 'plan.dangling_attach' }))
    const target = rec.outline.chapters[idx - 1]!
    return mergePreviewChapters(rec, [target.id, chapterId], target.title, 0)
  }
  if (idx + 1 >= rec.outline.chapters.length) {
    throw new Error(JSON.stringify({ code: 'plan.dangling_attach' }))
  }
  const target = rec.outline.chapters[idx + 1]!
  return mergePreviewChapters(rec, [chapterId, target.id], target.title, 1)
}

export function mergePreviewChapters(
  rec: PreviewBookRecord,
  chapterIds: string[],
  title: string,
  hostOffset: number,
): MergeChaptersResult {
  const indices = chapterIds
    .map((id) => rec.outline.chapters.findIndex((c) => c.id === id))
    .sort((a, b) => a - b)
  if (indices.length < 2 || indices.some((i) => i < 0)) {
    throw new Error(JSON.stringify({ code: 'invalid_config' }))
  }
  for (let i = 1; i < indices.length; i += 1) {
    if (indices[i]! !== indices[i - 1]! + 1) {
      throw new Error(JSON.stringify({ code: 'invalid_config' }))
    }
  }
  const host = rec.outline.chapters[indices[hostOffset]!]!
  const parts: string[] = []
  let anyEdited = false
  for (let offset = 0; offset < indices.length; offset += 1) {
    const ch = rec.outline.chapters[indices[offset]!]!
    if (ch.edited) anyEdited = true
    let body = rec.bodies.get(ch.id) ?? ''
    if (offset !== hostOffset && ch.hasTitleLine) {
      const heading = ch.title.trim()
      if (heading) body = body ? `${heading}\n${body}` : heading
    }
    if (body) parts.push(body)
  }
  const mergedBody = parts.join('\n')
  rec.bodies.set(host.id, mergedBody)
  for (const id of chapterIds) {
    if (id !== host.id) rec.bodies.delete(id)
  }
  host.title = title.trim() || host.title
  host.lines = countLines(mergedBody)
  host.bytes = byteLength(mergedBody)
  host.runes = countRunes(mergedBody) + (host.hasTitleLine ? countRunes(host.title) : 0)
  host.contentSha256 = simpleHash(mergedBody)
  host.edited = anyEdited
  host.updatedAt = bumpRecord(rec)

  rec.outline.chapters.splice(indices[0]!, indices.length, host)
  rec.book.stats = recomputeStats(rec.outline, rec.book.stats.cleanAppliedCount)
  return {
    state: deepClone({ book: rec.book, outline: rec.outline }),
    hostChapterId: host.id,
  }
}

export function deletePreviewChapters(rec: PreviewBookRecord, chapterIds: string[]): BookState {
  const targets = new Set(chapterIds)
  if (targets.size === 0) throw new Error(JSON.stringify({ code: 'invalid_config' }))
  if (targets.size >= rec.outline.chapters.length) {
    throw new Error(JSON.stringify({ code: 'book.last_chapter' }))
  }
  const now = new Date().toISOString()
  const added: TrashedChapter[] = []
  const remaining: ChapterEntry[] = []
  rec.outline.chapters.forEach((ch, idx) => {
    if (targets.has(ch.id)) {
      added.push({ ...ch, deletedAt: now, originalIndex: idx })
    } else {
      remaining.push(ch)
    }
  })
  rec.outline.chapters = remaining
  rec.outline.trash = [...added, ...rec.outline.trash]
  bumpRecord(rec)
  return deepClone({ book: rec.book, outline: rec.outline })
}

export function restorePreviewChapters(rec: PreviewBookRecord, chapterIds: string[]): BookState {
  const restoreAll = chapterIds.length === 0
  const wanted = new Set(chapterIds)
  const toRestore = rec.outline.trash
    .filter((item) => restoreAll || wanted.has(item.id))
    .sort((a, b) => a.originalIndex - b.originalIndex)
  if (toRestore.length === 0) return deepClone({ book: rec.book, outline: rec.outline })

  const restoredIds = new Set(toRestore.map((i) => i.id))
  rec.outline.trash = rec.outline.trash.filter((item) => !restoredIds.has(item.id))
  for (const item of toRestore) {
    const { deletedAt: _d, originalIndex, ...entry } = item
    const insertAt = Math.max(0, Math.min(originalIndex, rec.outline.chapters.length))
    rec.outline.chapters.splice(insertAt, 0, entry)
  }
  bumpRecord(rec)
  return deepClone({ book: rec.book, outline: rec.outline })
}

export function emptyPreviewTrash(rec: PreviewBookRecord): BookState {
  for (const item of rec.outline.trash) rec.bodies.delete(item.id)
  rec.outline.trash = []
  bumpRecord(rec)
  return deepClone({ book: rec.book, outline: rec.outline })
}
