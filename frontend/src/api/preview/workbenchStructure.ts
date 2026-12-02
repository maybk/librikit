import { MANUAL_SPLIT_RULE_ID } from '@/domain/workbench'
import type { HeadingLevel, RecognitionSpec } from '@/types/recipe'
import type {
  AttachDirection,
  BookState,
  ChapterEntry,
  MergeChaptersResult,
  SplitChapterResult,
  TrashedChapter,
} from '@/types/workbench'
import { deepClone } from '@/utils/clone'
import { validateRecognitionSpec } from '@/validate/recipe'
import {
  byteLength,
  countLines,
  countRunes,
  recomputeStats,
  simpleHash,
  type PreviewBookRecord,
} from './fixtures/bookFixture'
import { refreshPreviewDiagnostics, syncPreviewChapterOrdinal } from './workbenchDiagnostics'

function bumpRecord(
  rec: PreviewBookRecord,
  markStructureModified = false,
  touchedIds?: ReadonlySet<string>,
): string {
  const now = new Date().toISOString()
  refreshPreviewDiagnostics(rec, touchedIds)
  rec.book.stats = recomputeStats(
    rec.outline,
    rec.book.stats.cleanAppliedCount,
    Boolean(rec.book.stats.structureModified) || markStructureModified,
  )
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
  rec.baselines.delete(orig.id)
  if (orig.kind === 'full_text') {
    orig.kind = 'front_matter'
    orig.title = ''
    orig.rawTitle = ''
    orig.originalDisplay = ''
    orig.hasTitleLine = false
    orig.ordinal = null
  }
  orig.lines = leftLines.length
  orig.bytes = byteLength(leftBody)
  orig.runes = countRunes(leftBody) + (orig.hasTitleLine ? countRunes(orig.title) : 0)
  orig.contentSha256 = simpleHash(leftBody)
  orig.originalSha256 = orig.contentSha256
  orig.originalDisplay = orig.title
  orig.edited = false
  orig.updatedAt = now

  const rightSha = simpleHash(rightBody)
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
    contentSha256: rightSha,
    originalSha256: rightSha,
    ruleId: MANUAL_SPLIT_RULE_ID,
    confidence: 1,
    edited: false,
    cleaned: orig.cleaned,
    updatedAt: now,
  }
  syncPreviewChapterOrdinal(rightEntry, true)
  rec.outline.chapters.splice(idx + 1, 0, rightEntry)
  bumpRecord(rec, true, new Set([orig.id, newId]))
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
  for (let offset = 0; offset < indices.length; offset += 1) {
    const ch = rec.outline.chapters[indices[offset]!]!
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
    rec.baselines.delete(id)
    if (id !== host.id) rec.bodies.delete(id)
  }
  const nextTitle = title.trim() || host.title
  const titleChanged = nextTitle !== host.title
  host.title = nextTitle
  syncPreviewChapterOrdinal(host, titleChanged)
  host.lines = countLines(mergedBody)
  host.bytes = byteLength(mergedBody)
  host.runes = countRunes(mergedBody) + (host.hasTitleLine ? countRunes(host.title) : 0)
  host.contentSha256 = simpleHash(mergedBody)
  host.originalSha256 = host.contentSha256
  host.originalDisplay = host.title
  host.edited = false

  rec.outline.chapters.splice(indices[0]!, indices.length, host)
  host.updatedAt = bumpRecord(rec, true, new Set([host.id]))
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
  const hadItems = rec.outline.trash.length > 0
  for (const item of rec.outline.trash) {
    rec.bodies.delete(item.id)
    rec.baselines.delete(item.id)
  }
  rec.outline.trash = []
  bumpRecord(rec, hadItems)
  return deepClone({ book: rec.book, outline: rec.outline })
}

export function reRecognizePreviewBook(
  rec: PreviewBookRecord,
  encoding: string,
  spec: RecognitionSpec,
  acknowledgeReset: boolean,
): BookState {
  if (validateRecognitionSpec(spec)) {
    throw new Error(JSON.stringify({ code: 'recipe.invalid' }))
  }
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
  rec.baselines.clear()
  rec.book.diagnostics = deepClone(rec.originalDiagnostics)
  refreshPreviewDiagnostics(rec)
  rec.book.sourceRevision += 1
  const now = new Date().toISOString()
  rec.book.stats = recomputeStats(rec.outline, 0)
  rec.book.revision += 1
  rec.book.updatedAt = now
  return deepClone({ book: rec.book, outline: rec.outline })
}
