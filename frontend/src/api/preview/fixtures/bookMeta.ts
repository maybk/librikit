import type { BookMetadataPatch } from '@/types/workbench'

const NOISE_TOKEN =
  '精校全本|精校版|精校|校对版|校对|全本|完结版|完结|全集|未删节|无删减|完整版|修订版|珍藏版|典藏版|出版版|带番外|含番外|番外全|txt下载|TXT下载|TXT|txt'

const RE_FILE_EXT = /\.[A-Za-z0-9]{1,8}$/
const RE_NOISE_BRACKET = new RegExp(
  `[(（\\[【]\\s*(?:${NOISE_TOKEN})(?:[\\s+·&/_\\-、，,]*(?:${NOISE_TOKEN}))*\\s*[)）\\]】]`,
  'gi',
)
const RE_TRAILING_NOISE = new RegExp(`(?:[\\s_\\-]+(?:${NOISE_TOKEN}))+$`, 'i')
const RE_MULTI_SPACE = /\s{2,}/g
const RE_AUTHOR_KEYWORD =
  /^(.+?)(?:[\s_-]*_作者_|[\s_-]*作者[：:\s]+|[\s_-]*著[：:]+|\s+by\s+)\s*(.+)$/i
const RE_REST_AUTHOR_KEY = /(?:_作者_|作者[：:\s]+|著[：:\s]+|\bby\s+)\s*(.+)/i
const RE_TRAILING_PAREN = /^(.+?)\s*[（(]([^）)]+)[）)]$/
const RE_ANY_PAREN = /[（(]([^）)]+)[）)]/
const RE_TRAILING_ZHU = /\s*著$/
const BOOK_BRACKETS = [
  /《([^》]+)》/,
  /「([^」]+)」/,
  /『([^』]+)』/,
  /〈([^〉]+)〉/,
  /【([^】]+)】/,
]

function normalizeControlAndSpace(raw: string): string {
  let out = ''
  for (const ch of raw) {
    const code = ch.codePointAt(0) ?? 0
    if (code === 0x09 || code === 0x0a || code === 0x0d) {
      out += ' '
    } else if (code < 0x20 || (code >= 0x7f && code <= 0x9f)) {
      continue
    } else {
      out += ch
    }
  }
  return out.replace(RE_MULTI_SPACE, ' ').trim()
}

function stripNoise(input: string): string {
  let cur = normalizeControlAndSpace(input)
  for (let i = 0; i < 4; i++) {
    const next = cur
      .replace(RE_NOISE_BRACKET, ' ')
      .replace(RE_TRAILING_NOISE, '')
      .replace(RE_MULTI_SPACE, ' ')
      .trim()
    if (next === cur) break
    cur = next
  }
  return cur
}

function cleanPart(raw: string, stripAuthorTail = false): string {
  let text = stripAuthorTail
    ? stripNoise(raw).replace(RE_TRAILING_ZHU, '')
    : normalizeControlAndSpace(raw)
  text = text
    .trim()
    .replace(/^[-_·|｜/\\:：]+|[-_·|｜/\\:：]+$/g, '')
    .replace(RE_MULTI_SPACE, ' ')
    .trim()
  return text
}

function extractAuthorFromRest(rest: string): string {
  const cleaned = stripNoise(rest)
  if (!cleaned) return ''
  const kw = cleaned.match(RE_REST_AUTHOR_KEY)
  if (kw?.[1]) return kw[1]
  const paren = cleaned.match(RE_ANY_PAREN)
  if (paren?.[1]) return paren[1]
  if (RE_TRAILING_ZHU.test(cleaned)) return cleaned.replace(RE_TRAILING_ZHU, '')
  return ''
}

/** 浏览器预览模式使用的文件名解析器，与 Go `storage.ParseBookFilename` 保持规则对齐。 */
export function parsePreviewBookFilename(filePath: string): BookMetadataPatch {
  const normalized = filePath.trim().replace(/[\\/]+$/, '')
  const base = normalized.split(/[\\/]/).pop()?.trim() ?? ''
  if (!base || base === '.' || base === '..') return { name: '', author: '', genre: '' }
  const stem =
    normalizeControlAndSpace(base.replace(RE_FILE_EXT, '')) || normalizeControlAndSpace(base)
  const cleaned = stripNoise(stem)
  if (!cleaned) return { name: stem, author: '', genre: '' }

  for (const re of BOOK_BRACKETS) {
    const match = cleaned.match(re)
    if (match?.[1]) {
      const title = cleanPart(match[1])
      if (!title) continue
      const rest =
        `${cleaned.slice(0, match.index ?? 0)} ${cleaned.slice((match.index ?? 0) + match[0].length)}`.trim()
      return { name: title, author: cleanPart(extractAuthorFromRest(rest), true), genre: '' }
    }
  }

  const kw = cleaned.match(RE_AUTHOR_KEYWORD)
  if (kw?.[1]) {
    const title = cleanPart(kw[1])
    if (title) return { name: title, author: cleanPart(kw[2] ?? '', true), genre: '' }
  }

  const paren = cleaned.match(RE_TRAILING_PAREN)
  if (paren?.[1]) {
    const title = cleanPart(paren[1])
    if (title) return { name: title, author: cleanPart(paren[2] ?? '', true), genre: '' }
  }

  for (const sep of ['#', '-']) {
    const parts = cleaned.split(sep)
    if (parts.length !== 2) continue
    const title = cleanPart(parts[0] ?? '')
    const author = cleanPart(parts[1] ?? '', true)
    if (title && author) return { name: title, author, genre: '' }
  }

  return { name: cleanPart(cleaned) || stem, author: '', genre: '' }
}
