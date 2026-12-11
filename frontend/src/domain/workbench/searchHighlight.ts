import type {
  HighlightSegment,
  HighlightSpan,
  LocalChapterMatch,
  TextHighlightSpec,
} from '@/types/search'

export interface LiteralSearchMatcher {
  readonly query: string
  readonly matchCase: boolean
  findAllSpans(text: string): Array<[number, number]>
}

function findLiteralSpans(
  text: string,
  query: string,
  matchCase: boolean,
  lowerQuery: string,
  unicodeFoldRegex: RegExp | null,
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

  // 少数 Unicode 字符小写化后 UTF-16 长度变化，仅对已转义字面量回退正则保证偏移精确。
  if (!unicodeFoldRegex) return []
  unicodeFoldRegex.lastIndex = 0
  const out: Array<[number, number]> = []
  let match: RegExpExecArray | null
  while ((match = unicodeFoldRegex.exec(text)) !== null) {
    const start = match.index
    const end = start + match[0].length
    if (end > start) out.push([start, end])
  }
  unicodeFoldRegex.lastIndex = 0
  return out
}

/** 构造纯字面量搜索匹配器（无用户正则解析与回溯风险）；正则搜索统一由 Go RE2 后端执行。 */
export function createLiteralSearchMatcher(
  query: string,
  matchCase: boolean,
): LiteralSearchMatcher {
  if (!query) {
    return { query, matchCase, findAllSpans: () => [] }
  }
  const lowerQuery = matchCase ? query : query.toLowerCase()
  const unicodeFoldRegex = matchCase
    ? null
    : new RegExp(query.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'), 'giu')
  return {
    query,
    matchCase,
    findAllSpans: (text) => findLiteralSpans(text, query, matchCase, lowerQuery, unicodeFoldRegex),
  }
}

export function findLiteralMatchesInChapter(
  title: string,
  hasTitleLine: boolean,
  lines: readonly string[],
  startLine: number,
  matcher: LiteralSearchMatcher,
  maxMatches = 2000,
): { matches: LocalChapterMatch[]; truncated: boolean } {
  if (!matcher.query) return { matches: [], truncated: false }
  const matches: LocalChapterMatch[] = []

  if (hasTitleLine && title && startLine === 0) {
    const spans = matcher.findAllSpans(title)
    for (let col = 0; col < spans.length; col += 1) {
      if (matches.length >= maxMatches) {
        return { matches, truncated: true }
      }
      const [start, end] = spans[col]!
      matches.push({ line: -1, matchCol: col, inTitle: true, start, end })
    }
  }

  for (let i = 0; i < lines.length; i += 1) {
    const lineText = lines[i]
    if (!lineText) continue
    const spans = matcher.findAllSpans(lineText)
    for (let col = 0; col < spans.length; col += 1) {
      if (matches.length >= maxMatches) {
        return { matches, truncated: true }
      }
      const [start, end] = spans[col]!
      matches.push({ line: startLine + i, matchCol: col, start, end })
    }
  }
  return { matches, truncated: false }
}

export function groupHighlightSpansByLine(
  matches: readonly {
    line: number
    inTitle?: boolean
    start: number
    end: number
    matchCol: number
  }[],
): ReadonlyMap<number, readonly HighlightSpan[]> {
  const grouped = new Map<number, HighlightSpan[]>()
  for (const hit of matches) {
    if (hit.end <= hit.start) continue
    const key = hit.inTitle ? -1 : hit.line
    let bucket = grouped.get(key)
    if (!bucket) {
      bucket = []
      grouped.set(key, bucket)
    }
    bucket.push({ start: hit.start, end: hit.end, matchCol: hit.matchCol })
  }
  return grouped
}

/**
 * 按预计算 UTF-16 区间将单行文本切分为纯文本与高亮片段数组（支持阅读态剥离行首缩进偏移）。
 */
export function splitHighlightSegmentsBySpans(
  text: string,
  spans: readonly HighlightSpan[] | null | undefined,
  activeMatchCol: number | null = null,
  offsetShift = 0,
): HighlightSegment[] {
  if (!text) return []
  if (!spans || spans.length === 0) {
    return [{ text, matched: false, active: false }]
  }
  const segments: HighlightSegment[] = []
  let cursor = 0
  for (const span of spans) {
    const start = Math.max(cursor, span.start - offsetShift)
    const end = Math.min(text.length, span.end - offsetShift)
    if (end <= start) continue
    if (start > cursor) {
      segments.push({ text: text.slice(cursor, start), matched: false, active: false })
    }
    segments.push({
      text: text.slice(start, end),
      matched: true,
      active: activeMatchCol !== null && span.matchCol === activeMatchCol,
    })
    cursor = end
  }
  if (segments.length === 0) {
    return [{ text, matched: false, active: false }]
  }
  if (cursor < text.length) {
    segments.push({ text: text.slice(cursor), matched: false, active: false })
  }
  return segments
}

/**
 * 将单行文本按字面量匹配器切分为纯文本与高亮片段数组，严禁使用 v-html。
 */
export function splitHighlightSegments(
  text: string,
  matcher: LiteralSearchMatcher | null,
  activeMatchCol: number | null = null,
): HighlightSegment[] {
  if (!text) return []
  if (!matcher || !matcher.query) {
    return [{ text, matched: false, active: false }]
  }
  const rawSpans = matcher.findAllSpans(text)
  if (rawSpans.length === 0) {
    return [{ text, matched: false, active: false }]
  }
  const spans: HighlightSpan[] = rawSpans.map(([start, end], matchCol) => ({
    start,
    end,
    matchCol,
  }))
  return splitHighlightSegmentsBySpans(text, spans, activeMatchCol)
}

export function buildTextHighlightSpec(input: {
  regex: boolean
  query: string
  matchCase: boolean
  lineSpans: ReadonlyMap<number, readonly HighlightSpan[]>
  activeLine: number | null
  activeMatchCol: number | null
  activeInTitle: boolean
}): TextHighlightSpec {
  const active = {
    activeLine: input.activeLine,
    activeMatchCol: input.activeMatchCol,
    activeInTitle: input.activeInTitle,
  }
  return input.regex
    ? { mode: 'spans', lineSpans: input.lineSpans, ...active }
    : { mode: 'literal', query: input.query, matchCase: input.matchCase, ...active }
}

export function buildSearchMatchKey(chapterId: string, line: number, matchCol: number): string {
  return `${chapterId}:${line}:${matchCol}`
}

/**
 * 与后端 Go `expandRegexTemplate` 及 CodeMirror `RegExpQuery` 保持一致的正则替换模板展开。
 * 支持 `$$`、`$0`/`$&`、`$1..$N`（仅吞 ASCII 数字，避免 `$1门` 误解析）、`${N}`、`${name}` 与 `$name`。
 */
export function expandRegexReplacementTemplate(template: string, match: RegExpExecArray): string {
  if (!template.includes('$')) return template
  const groupCount = match.length
  const groups = match.groups
  let out = ''
  for (let i = 0; i < template.length;) {
    if (template[i] !== '$' || i + 1 >= template.length) {
      out += template[i]
      i += 1
      continue
    }
    const next = template[i + 1]!
    if (next === '$') {
      out += '$'
      i += 2
      continue
    }
    if (next === '&') {
      out += match[0] ?? ''
      i += 2
      continue
    }
    if (next === '{') {
      const closeIdx = template.indexOf('}', i + 2)
      if (closeIdx <= i + 2) {
        out += '$'
        i += 1
        continue
      }
      const key = template.slice(i + 2, closeIdx)
      if (/^\d{1,4}$/.test(key)) {
        const idx = Number(key)
        if (idx >= 0 && idx < groupCount) {
          out += match[idx] ?? ''
          i = closeIdx + 1
          continue
        }
      } else if (groups && Object.prototype.hasOwnProperty.call(groups, key)) {
        out += groups[key] ?? ''
        i = closeIdx + 1
        continue
      }
      out += template.slice(i, closeIdx + 1)
      i = closeIdx + 1
      continue
    }
    if (next >= '0' && next <= '9') {
      let end = i + 2
      while (end < template.length && template[end]! >= '0' && template[end]! <= '9') {
        end += 1
      }
      const digits = template.slice(i + 1, end)
      let matchedLen = 0
      let matchedIdx = -1
      for (let len = digits.length; len > 0; len -= 1) {
        const idx = Number(digits.slice(0, len))
        if (idx >= 0 && idx < groupCount) {
          matchedLen = len
          matchedIdx = idx
          break
        }
      }
      if (matchedLen > 0) {
        out += (match[matchedIdx] ?? '') + digits.slice(matchedLen)
      } else {
        out += `$${digits}`
      }
      i = end
      continue
    }
    if ((next >= 'a' && next <= 'z') || (next >= 'A' && next <= 'Z') || next === '_') {
      let end = i + 2
      while (end < template.length && /^[A-Za-z0-9_]$/.test(template[end]!)) {
        end += 1
      }
      const name = template.slice(i + 1, end)
      if (groups && Object.prototype.hasOwnProperty.call(groups, name)) {
        out += groups[name] ?? ''
      } else {
        out += template.slice(i, end)
      }
      i = end
      continue
    }
    out += '$'
    i += 1
  }
  return out
}

/**
 * 预编译单次查询的替换预览函数（正则仅编译一次），非法正则或空查询返回 null。
 */
export function createSearchReplacementPreviewer(
  query: string,
  replacement: string,
  matchCase: boolean,
  regex: boolean,
): ((matchText: string) => string) | null {
  if (!query) return null
  if (!regex) return () => replacement
  let re: RegExp
  try {
    re = new RegExp(query, matchCase ? 'u' : 'iu')
  } catch {
    return null
  }
  return (matchText: string) => {
    const exec = re.exec(matchText)
    return exec ? expandRegexReplacementTemplate(replacement, exec) : replacement
  }
}

/**
 * 计算单条搜索命中在指定替换文本下的行内预览结果；非法正则或空查询返回 null。
 */
export function previewSearchReplacement(
  matchText: string,
  query: string,
  replacement: string,
  matchCase: boolean,
  regex: boolean,
): string | null {
  const previewer = createSearchReplacementPreviewer(query, replacement, matchCase, regex)
  return previewer ? previewer(matchText) : null
}
