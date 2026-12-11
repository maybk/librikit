import { createLiteralSearchMatcher, expandRegexReplacementTemplate } from '@/domain/workbench'
import type { BookReplaceRequest, BookReplaceResult } from '@/types/search'
import { deepClone } from '@/utils/clone'
import {
  byteLength,
  countLines,
  countRunes,
  recomputeStats,
  simpleHash,
  type PreviewBookRecord,
} from './fixtures/bookFixture'
import { isPreviewChapterModified } from './workbenchChapter'
import { refreshPreviewDiagnostics, syncPreviewChapterOrdinal } from './workbenchDiagnostics'

const MAX_QUERY_BYTES = 512
const MAX_REPLACE_BYTES = 16 * 1024

function replacePreviewLine(
  text: string,
  query: string,
  replacement: string,
  matchCase: boolean,
  regex: boolean,
  targetCol: number,
): { next: string; count: number } {
  if (!text || !query) return { next: text, count: 0 }
  if (!regex) {
    const spans = createLiteralSearchMatcher(query, matchCase).findAllSpans(text)
    if (spans.length === 0) return { next: text, count: 0 }
    if (targetCol >= 0) {
      if (targetCol >= spans.length) return { next: text, count: 0 }
      const [start, end] = spans[targetCol]!
      if (text.slice(start, end) === replacement) return { next: text, count: 0 }
      return { next: `${text.slice(0, start)}${replacement}${text.slice(end)}`, count: 1 }
    }
    let out = ''
    let pos = 0
    let count = 0
    for (const [start, end] of spans) {
      out += text.slice(pos, start) + replacement
      if (text.slice(start, end) !== replacement) count += 1
      pos = end
    }
    return count > 0 ? { next: out + text.slice(pos), count } : { next: text, count: 0 }
  }

  let compiled: RegExp
  try {
    compiled = new RegExp(query, matchCase ? 'gu' : 'giu')
  } catch {
    throw new Error(JSON.stringify({ code: 'rule.invalid_regex' }))
  }
  let out = ''
  let pos = 0
  let col = 0
  let count = 0
  let exec: RegExpExecArray | null
  while ((exec = compiled.exec(text)) !== null) {
    const start = exec.index
    const end = start + exec[0].length
    if (end === start) {
      const cp = text.codePointAt(compiled.lastIndex)
      if (cp === undefined) break
      compiled.lastIndex += cp > 0xffff ? 2 : 1
      continue
    }
    if (targetCol < 0 || col === targetCol) {
      const rep = expandRegexReplacementTemplate(replacement, exec)
      if (rep !== text.slice(start, end)) {
        out += text.slice(pos, start) + rep
        pos = end
        count += 1
      }
      if (targetCol >= 0) break
    }
    col += 1
  }
  return count > 0 ? { next: out + text.slice(pos), count } : { next: text, count: 0 }
}

export function replacePreviewBook(
  rec: PreviewBookRecord,
  req: BookReplaceRequest,
): BookReplaceResult {
  const query = req.query ?? ''
  if (!query) throw new Error(JSON.stringify({ code: 'invalid_config' }))
  if (
    byteLength(query) > MAX_QUERY_BYTES ||
    byteLength(req.replacement ?? '') > MAX_REPLACE_BYTES
  ) {
    throw new Error(JSON.stringify({ code: 'rule.too_long' }))
  }
  if (req.scope === 'match' && req.expectedRevision && req.expectedRevision !== rec.book.revision) {
    throw new Error(JSON.stringify({ code: 'book.revision_conflict' }))
  }
  const matchCase = Boolean(req.matchCase)
  const regex = Boolean(req.regex)
  const bodyReplacement = (req.replacement ?? '').replace(/\r\n/g, '\n').replace(/\r/g, '\n')
  const titleReplacement = bodyReplacement.includes('\n')
    ? bodyReplacement.replace(/\n/g, ' ')
    : bodyReplacement
  if (regex) {
    try {
      new RegExp(query, matchCase ? 'gu' : 'giu')
    } catch {
      throw new Error(JSON.stringify({ code: 'rule.invalid_regex' }))
    }
  }

  const targets =
    req.scope === 'all'
      ? rec.outline.chapters
      : rec.outline.chapters.filter((ch) => ch.id === req.chapterId)
  if (req.scope !== 'all' && targets.length === 0) {
    throw new Error(JSON.stringify({ code: 'not_found' }))
  }

  const now = new Date().toISOString()
  let replacedMatches = 0
  let replacedTitles = 0
  let skippedEmptyTitles = 0
  const changedIds: string[] = []

  for (const ch of targets) {
    let chTitleChanged = false
    let chBodyChanged = false
    const prevBody = rec.bodies.get(ch.id) ?? ''
    let nextBody = prevBody

    const shouldCheckTitle =
      ch.hasTitleLine &&
      Boolean(ch.title) &&
      (req.scope !== 'match' || (req.inTitle && (req.line ?? -1) < 0))
    if (shouldCheckTitle) {
      const targetCol = req.scope === 'match' ? (req.matchCol ?? 0) : -1
      const { next, count } = replacePreviewLine(
        ch.title,
        query,
        titleReplacement,
        matchCase,
        regex,
        targetCol,
      )
      if (count > 0) {
        const trimmed = next.trim()
        if (!trimmed) {
          skippedEmptyTitles += 1
        } else if (trimmed !== ch.title) {
          if (!ch.originalDisplay) ch.originalDisplay = ch.title
          ch.title = trimmed
          syncPreviewChapterOrdinal(ch, true)
          chTitleChanged = true
          replacedTitles += count
          replacedMatches += count
        }
      }
    }

    const shouldCheckBody = req.scope !== 'match' || (!req.inTitle && (req.line ?? -1) >= 0)
    if (shouldCheckBody && prevBody) {
      const lines = prevBody.split('\n')
      if (req.scope === 'match') {
        const lineNo = req.line ?? -1
        if (lineNo >= 0 && lineNo < lines.length) {
          const { next, count } = replacePreviewLine(
            lines[lineNo]!,
            query,
            bodyReplacement,
            matchCase,
            regex,
            req.matchCol ?? 0,
          )
          if (count > 0) {
            lines[lineNo] = next
            nextBody = lines.join('\n')
            chBodyChanged = true
            replacedMatches += count
          }
        }
      } else {
        let localCount = 0
        for (let i = 0; i < lines.length; i += 1) {
          const { next, count } = replacePreviewLine(
            lines[i]!,
            query,
            bodyReplacement,
            matchCase,
            regex,
            -1,
          )
          if (count > 0) {
            lines[i] = next
            localCount += count
          }
        }
        if (localCount > 0) {
          nextBody = lines.join('\n')
          chBodyChanged = true
          replacedMatches += localCount
        }
      }
    }

    if (!chTitleChanged && !chBodyChanged) continue
    if (chBodyChanged) {
      if (
        !rec.baselines.has(ch.id) &&
        ch.originalSha256 &&
        ch.contentSha256 === ch.originalSha256
      ) {
        rec.baselines.set(ch.id, prevBody)
      }
      rec.bodies.set(ch.id, nextBody)
      ch.lines = countLines(nextBody)
      ch.bytes = byteLength(nextBody)
      ch.contentSha256 = simpleHash(nextBody)
      if (ch.originalSha256 && ch.contentSha256 === ch.originalSha256) {
        rec.baselines.delete(ch.id)
      }
    }
    ch.edited = isPreviewChapterModified(ch)
    ch.runes = countRunes(nextBody) + (ch.hasTitleLine ? countRunes(ch.title) : 0)
    ch.updatedAt = now
    changedIds.push(ch.id)
  }

  if (changedIds.length > 0) {
    refreshPreviewDiagnostics(rec, new Set(changedIds))
    rec.book.stats = recomputeStats(
      rec.outline,
      rec.book.stats.cleanAppliedCount,
      Boolean(rec.book.stats.structureModified),
    )
    rec.book.revision += 1
    rec.book.updatedAt = now
  }

  return {
    state: deepClone({ book: rec.book, outline: rec.outline }),
    replacedMatches,
    replacedChapters: changedIds.length,
    replacedTitles,
    skippedEmptyTitles,
    changedChapterIds: changedIds,
  }
}
