import { createLiteralSearchMatcher } from '@/domain/workbench'
import type {
  BookSearchChapterGroup,
  BookSearchMatch,
  BookSearchRequest,
  BookSearchResult,
} from '@/types/search'
import type { PreviewBookRecord } from './fixtures/bookFixture'

const MAX_QUERY_BYTES = 512
const DEFAULT_MAX_MATCHES = 500
const HARD_MAX_MATCHES = 2000
const DEFAULT_MAX_PER_CHAPTER = 50
const SNIPPET_BEFORE = 20
const SNIPPET_MATCH = 80
const SNIPPET_AFTER = 44

function createPreviewSpanFinder(
  query: string,
  matchCase: boolean,
  regex: boolean,
): (text: string) => Array<[number, number]> {
  if (!regex) {
    const literal = createLiteralSearchMatcher(query, matchCase)
    return (text) => literal.findAllSpans(text)
  }
  let compiled: RegExp
  try {
    compiled = new RegExp(query, matchCase ? 'gu' : 'giu')
  } catch {
    throw new Error(JSON.stringify({ code: 'rule.invalid_regex' }))
  }
  return (text: string) => {
    if (!text) return []
    compiled.lastIndex = 0
    const out: Array<[number, number]> = []
    let match: RegExpExecArray | null
    while ((match = compiled.exec(text)) !== null) {
      const start = match.index
      const end = start + match[0].length
      if (end === start) {
        const cp = text.codePointAt(compiled.lastIndex)
        if (cp === undefined) break
        compiled.lastIndex += cp > 0xffff ? 2 : 1
        continue
      }
      out.push([start, end])
    }
    compiled.lastIndex = 0
    return out
  }
}

function buildPreviewSnippet(
  text: string,
  start: number,
  end: number,
): { before: string; match: string; after: string } {
  const rawBefore = text.slice(0, start).trimStart()
  const beforeChars = Array.from(rawBefore)
  const before =
    beforeChars.length > SNIPPET_BEFORE
      ? `…${beforeChars.slice(beforeChars.length - SNIPPET_BEFORE).join('')}`
      : rawBefore

  const rawMatch = text.slice(start, end)
  const matchChars = Array.from(rawMatch)
  const match =
    matchChars.length > SNIPPET_MATCH ? `${matchChars.slice(0, SNIPPET_MATCH).join('')}…` : rawMatch

  const rawAfter = text.slice(end).trimEnd()
  const afterChars = Array.from(rawAfter)
  const after =
    afterChars.length > SNIPPET_AFTER ? `${afterChars.slice(0, SNIPPET_AFTER).join('')}…` : rawAfter

  return { before, match, after }
}

export function searchPreviewBook(
  rec: PreviewBookRecord,
  req: BookSearchRequest,
): BookSearchResult {
  const query = req.query ?? ''
  if (new TextEncoder().encode(query).length > MAX_QUERY_BYTES) {
    throw new Error(JSON.stringify({ code: 'rule.too_long' }))
  }

  const base: BookSearchResult = {
    bookId: rec.book.id,
    bookRevision: rec.book.revision,
    query,
    totalMatches: 0,
    returnedMatches: 0,
    matchedChapters: 0,
    truncated: false,
    groups: [],
  }
  if (!query) return base

  const findSpans = createPreviewSpanFinder(query, Boolean(req.matchCase), Boolean(req.regex))

  const maxMatches = Math.min(
    HARD_MAX_MATCHES,
    req.maxMatches && req.maxMatches > 0 ? req.maxMatches : DEFAULT_MAX_MATCHES,
  )
  const singleChapter = Boolean(req.chapterId)
  const maxPerChapter = singleChapter ? maxMatches : DEFAULT_MAX_PER_CHAPTER

  const targets = singleChapter
    ? rec.outline.chapters
        .map((ch, idx) => ({ ch, idx }))
        .filter((item) => item.ch.id === req.chapterId)
    : rec.outline.chapters.map((ch, idx) => ({ ch, idx }))

  if (singleChapter && targets.length === 0) {
    throw new Error(JSON.stringify({ code: 'not_found' }))
  }

  let budgetExhausted = false
  for (const { ch, idx } of targets) {
    let group: BookSearchChapterGroup | null = null
    const ensureGroup = (): BookSearchChapterGroup => {
      if (!group) {
        group = {
          chapterId: ch.id,
          chapterTitle: ch.title,
          chapterIndex: idx,
          totalInBook: 0,
          matches: [],
        }
        base.groups.push(group)
        base.matchedChapters += 1
      }
      return group
    }

    const pushSpans = (lineNo: number, inTitle: boolean, text: string): boolean => {
      const spans = findSpans(text)
      for (let col = 0; col < spans.length; col += 1) {
        if (base.returnedMatches >= maxMatches) {
          budgetExhausted = true
          base.truncated = true
          return true
        }
        const g = ensureGroup()
        g.totalInBook += 1
        base.totalMatches += 1
        if (g.matches.length < maxPerChapter) {
          const [start, end] = spans[col]!
          const snippet = buildPreviewSnippet(text, start, end)
          const hit: BookSearchMatch = {
            chapterId: ch.id,
            line: lineNo,
            inTitle,
            before: snippet.before,
            match: snippet.match,
            after: snippet.after,
            matchCol: col,
            start,
            end,
          }
          g.matches.push(hit)
          base.returnedMatches += 1
        }
      }
      return false
    }

    if (ch.hasTitleLine && ch.title && pushSpans(-1, true, ch.title)) break
    const body = rec.bodies.get(ch.id) ?? ''
    if (body) {
      const lines = body.split('\n')
      let stopped = false
      for (let lineNo = 0; lineNo < lines.length; lineNo += 1) {
        if (pushSpans(lineNo, false, lines[lineNo]!)) {
          stopped = true
          break
        }
      }
      if (stopped) break
    }
    if (budgetExhausted) break
  }

  if (base.totalMatches > base.returnedMatches) {
    base.truncated = true
  }
  return base
}
