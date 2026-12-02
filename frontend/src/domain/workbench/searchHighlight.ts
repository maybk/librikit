import type { HighlightSegment, LocalChapterMatch } from '@/types/search'

export interface SearchMatcherOptions {
  matchCase: boolean
  regex: boolean
}

export interface CompiledSearchMatcher {
  readonly query: string
  readonly matchCase: boolean
  readonly regex: boolean
  findAllSpans(text: string): Array<[number, number]>
}

export type CompileSearchMatcherResult =
  | { ok: true; matcher: CompiledSearchMatcher }
  | { ok: false; error: string }

const RE2_INLINE_CASE_PREFIX = /^\(\?i\)/
const RE2_INLINE_GROUP_PREFIX = /^\(\?i:([\s\S]*)\)$/

/**
 * 温和翻译常见 Go RE2 内联大小写标志，确保后端 RE2 命中的正则在前端高亮渲染时也能正确工作。
 */
function normalizeJsRegexSource(
  rawPattern: string,
  matchCase: boolean,
): {
  source: string
  ignoreCase: boolean
} {
  if (!matchCase) return { source: rawPattern, ignoreCase: true }
  if (RE2_INLINE_CASE_PREFIX.test(rawPattern)) {
    return { source: rawPattern.replace(RE2_INLINE_CASE_PREFIX, ''), ignoreCase: true }
  }
  const grouped = rawPattern.match(RE2_INLINE_GROUP_PREFIX)
  if (grouped?.[1] !== undefined) {
    return { source: grouped[1], ignoreCase: true }
  }
  return { source: rawPattern, ignoreCase: false }
}

function findLiteralSpans(
  text: string,
  query: string,
  matchCase: boolean,
  lowerQuery: string,
  fallbackRegex: RegExp | null,
): Array<[number, number]> {
  if (!text || !query) return []
  if (matchCase) {
    const out: Array<[number, number]> = []
    let pos = 0
    while (pos <= text.length - query.length) {
      const idx = text.indexOf(query, pos)
      if (idx < 0) break
      out.push([idx, idx + query.length])
      pos = idx + query.length
    }
    return out
  }

  const lowerText = text.toLowerCase()
  if (lowerText.length === text.length) {
    const out: Array<[number, number]> = []
    let pos = 0
    while (pos <= lowerText.length - lowerQuery.length) {
      const idx = lowerText.indexOf(lowerQuery, pos)
      if (idx < 0) break
      out.push([idx, idx + lowerQuery.length])
      pos = idx + lowerQuery.length
    }
    return out
  }

  // 少数 Unicode 字符小写化后 UTF-16 长度会变化，回退正则忽略大小写保证偏移精确。
  return fallbackRegex ? findRegexSpans(text, fallbackRegex) : []
}

function findRegexSpans(text: string, re: RegExp): Array<[number, number]> {
  if (!text) return []
  re.lastIndex = 0
  const out: Array<[number, number]> = []
  let match: RegExpExecArray | null
  while ((match = re.exec(text)) !== null) {
    const start = match.index
    const end = start + match[0].length
    if (end === start) {
      // 跳过零宽匹配并按完整码点前进，杜绝 ^ / .* 等正则死循环。
      const cp = text.codePointAt(re.lastIndex)
      if (cp === undefined) break
      re.lastIndex += cp > 0xffff ? 2 : 1
      continue
    }
    out.push([start, end])
  }
  re.lastIndex = 0
  return out
}

export function compileSearchMatcher(
  query: string,
  options: SearchMatcherOptions,
): CompileSearchMatcherResult {
  if (!query) {
    return {
      ok: true,
      matcher: {
        query,
        matchCase: options.matchCase,
        regex: options.regex,
        findAllSpans: () => [],
      },
    }
  }

  if (!options.regex) {
    const lowerQuery = options.matchCase ? query : query.toLowerCase()
    const fallbackRegex = options.matchCase
      ? null
      : new RegExp(query.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'), 'giu')
    return {
      ok: true,
      matcher: {
        query,
        matchCase: options.matchCase,
        regex: false,
        findAllSpans: (text) =>
          findLiteralSpans(text, query, options.matchCase, lowerQuery, fallbackRegex),
      },
    }
  }

  try {
    const { source, ignoreCase } = normalizeJsRegexSource(query, options.matchCase)
    const flags = ignoreCase ? 'giu' : 'gu'
    const compiled = new RegExp(source, flags)
    return {
      ok: true,
      matcher: {
        query,
        matchCase: options.matchCase,
        regex: true,
        findAllSpans: (text) => findRegexSpans(text, compiled),
      },
    }
  } catch (err) {
    const message = err instanceof Error ? err.message : String(err)
    return { ok: false, error: message }
  }
}

export function findMatchesInChapter(
  title: string,
  hasTitleLine: boolean,
  lines: readonly string[],
  startLine: number,
  matcher: CompiledSearchMatcher,
  maxMatches = 2000,
): { matches: LocalChapterMatch[]; truncated: boolean } {
  if (!matcher.query) return { matches: [], truncated: false }
  const matches: LocalChapterMatch[] = []
  let truncated = false

  if (hasTitleLine && title && startLine === 0) {
    const spans = matcher.findAllSpans(title)
    for (let col = 0; col < spans.length; col += 1) {
      if (matches.length >= maxMatches) {
        truncated = true
        return { matches, truncated }
      }
      matches.push({ line: -1, matchCol: col, inTitle: true })
    }
  }

  for (let i = 0; i < lines.length; i += 1) {
    const lineText = lines[i]
    if (!lineText) continue
    const spans = matcher.findAllSpans(lineText)
    for (let col = 0; col < spans.length; col += 1) {
      if (matches.length >= maxMatches) {
        truncated = true
        return { matches, truncated }
      }
      matches.push({ line: startLine + i, matchCol: col })
    }
  }
  return { matches, truncated }
}

/**
 * 将单行文本切分为纯文本与高亮片段数组，供模板 v-for 渲染 <mark>，严禁使用 v-html。
 */
export function splitHighlightSegments(
  text: string,
  matcher: CompiledSearchMatcher | null,
  activeMatchCol: number | null = null,
): HighlightSegment[] {
  if (!text) return []
  if (!matcher || !matcher.query) {
    return [{ text, matched: false, active: false }]
  }
  const spans = matcher.findAllSpans(text)
  if (spans.length === 0) {
    return [{ text, matched: false, active: false }]
  }
  const segments: HighlightSegment[] = []
  let cursor = 0
  for (let col = 0; col < spans.length; col += 1) {
    const [start, end] = spans[col]!
    if (start > cursor) {
      segments.push({ text: text.slice(cursor, start), matched: false, active: false })
    }
    segments.push({
      text: text.slice(start, end),
      matched: true,
      active: activeMatchCol !== null && col === activeMatchCol,
    })
    cursor = end
  }
  if (cursor < text.length) {
    segments.push({ text: text.slice(cursor), matched: false, active: false })
  }
  return segments
}

export function buildSearchMatchKey(chapterId: string, line: number, matchCol: number): string {
  return `${chapterId}:${line}:${matchCol}`
}
