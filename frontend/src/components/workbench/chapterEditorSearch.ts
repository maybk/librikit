import { SearchQuery } from '@codemirror/search'
import type { EditorState } from '@codemirror/state'
import type { Panel } from '@codemirror/view'
import { expandRegexReplacementTemplate } from '@/domain/workbench'
import type { EditorSearchMetrics, EditorSearchParams } from '@/types/search'

const MAX_SEARCH_METRICS_MATCHES = 2000

export const EMPTY_EDITOR_SEARCH_METRICS: EditorSearchMetrics = {
  currentIndex: -1,
  totalCount: 0,
  truncated: false,
  invalidRegex: false,
}

export interface EditorSearchScanResult {
  metrics: EditorSearchMetrics
  nearestRange: { from: number; to: number } | null
  exactMatch: boolean
}

export interface EditorReplaceChange {
  from: number
  to: number
  insert: string
}

/** 隐藏原生 CM6 搜索表单容器，零可见 DOM 激活 @codemirror/search 视口高亮与撤销栈。 */
export function createHiddenSearchPanel(): Panel {
  const dom = document.createElement('div')
  dom.hidden = true
  dom.style.display = 'none'
  dom.setAttribute('aria-hidden', 'true')
  return { dom }
}

/**
 * 构造 CM6 SearchQuery：始终传 `literal: true`，确保非正则搜索与正则替换文本都不会意外转义 `\n`/`\t`，
 * 与 Go 后端及全书行内预览保持 100% 语义一致（正则搜索仍直接解析 `search` 字段）。
 */
export function buildEditorSearchQuery(params: EditorSearchParams): SearchQuery {
  return new SearchQuery({
    search: params.query,
    replace: params.replace,
    caseSensitive: params.matchCase,
    regexp: params.regex,
    literal: true,
  })
}

/**
 * 按与 Go 后端同源的规则计算单段匹配替换文本（支持字面量纯替换，以及正则 `$$`/`$&`/`$0..$N`/`${N}`/`${name}`/`$name`）。
 */
export function computeEditorReplacement(
  matchedText: string,
  params: EditorSearchParams,
): string | null {
  if (!params.regex) return params.replace
  try {
    const re = new RegExp(params.query, params.matchCase ? 'u' : 'iu')
    const exec = re.exec(matchedText)
    if (!exec) return params.replace
    return expandRegexReplacementTemplate(params.replace, exec)
  } catch {
    return null
  }
}

/**
 * 收集文档中全部非空匹配替换变更（跳过零宽匹配，防止 `^` / `a*` 在每字符间误插）。
 */
export function collectEditorReplaceAllChanges(
  state: EditorState,
  params: EditorSearchParams,
): EditorReplaceChange[] {
  if (!params.open || !params.query) return []
  let re: RegExp | null = null
  if (params.regex) {
    try {
      re = new RegExp(params.query, params.matchCase ? 'u' : 'iu')
    } catch {
      return []
    }
  }
  const sq = buildEditorSearchQuery(params)
  if (!sq.valid) return []

  const changes: EditorReplaceChange[] = []
  const cursor = sq.getCursor(state)
  for (let step = cursor.next(); !step.done; step = cursor.next()) {
    const { from, to } = step.value
    if (from === to) continue
    const slice = state.sliceDoc(from, to)
    let insert = params.replace
    if (re) {
      const exec = re.exec(slice)
      if (exec) insert = expandRegexReplacementTemplate(params.replace, exec)
    }
    if (insert !== slice) {
      changes.push({ from, to, insert })
    }
  }
  return changes
}

export function scanEditorSearchMatches(
  state: EditorState,
  params: EditorSearchParams,
): EditorSearchScanResult {
  if (!params.open || !params.query) {
    return { metrics: EMPTY_EDITOR_SEARCH_METRICS, nearestRange: null, exactMatch: false }
  }
  if (params.regex) {
    try {
      new RegExp(params.query, params.matchCase ? 'u' : 'iu')
    } catch {
      return {
        metrics: { currentIndex: -1, totalCount: 0, truncated: false, invalidRegex: true },
        nearestRange: null,
        exactMatch: false,
      }
    }
  }
  const sq = buildEditorSearchQuery(params)
  if (!sq.valid) {
    return { metrics: EMPTY_EDITOR_SEARCH_METRICS, nearestRange: null, exactMatch: false }
  }

  const sel = state.selection.main
  const cursor = sq.getCursor(state)
  let totalCount = 0
  let truncated = false
  let currentIndex = -1
  let exactMatch = false
  let firstRange: { from: number; to: number } | null = null
  let nearestAfter: { from: number; to: number } | null = null

  for (let step = cursor.next(); !step.done; step = cursor.next()) {
    const { from, to } = step.value
    if (from === to) continue
    if (totalCount >= MAX_SEARCH_METRICS_MATCHES) {
      truncated = true
      break
    }
    if (!firstRange) firstRange = { from, to }
    if (!nearestAfter && from >= sel.from) nearestAfter = { from, to }
    if (sel.from === from && sel.to === to) {
      currentIndex = totalCount
      exactMatch = true
    } else if (currentIndex < 0 && sel.from >= from && sel.to <= to) {
      currentIndex = totalCount
    }
    totalCount += 1
  }

  return {
    metrics: { currentIndex, totalCount, truncated, invalidRegex: false },
    nearestRange: nearestAfter ?? firstRange,
    exactMatch,
  }
}
