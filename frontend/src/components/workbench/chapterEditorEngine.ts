import { defaultKeymap, history, historyField, historyKeymap } from '@codemirror/commands'
import {
  closeSearchPanel,
  findNext,
  findPrevious,
  highlightSelectionMatches,
  openSearchPanel,
  search,
  selectNextOccurrence,
  setSearchQuery,
} from '@codemirror/search'
import { EditorSelection, EditorState, type Extension } from '@codemirror/state'
import { drawSelection, EditorView, keymap, panels, placeholder } from '@codemirror/view'
import {
  buildEditorSearchQuery,
  collectEditorReplaceAllChanges,
  computeEditorReplacement,
  createHiddenSearchPanel,
  EMPTY_EDITOR_SEARCH_METRICS,
  scanEditorSearchMatches,
} from '@/components/workbench/chapterEditorSearch'
import { t } from '@/lib/i18n'
import type {
  EditorSearchController,
  EditorSearchMetrics,
  EditorSearchParams,
} from '@/types/search'

const MAX_CACHED_CHAPTER_STATES = 8
const MAX_PREFILL_SELECTION_LEN = 120
const SERIALIZED_STATE_FIELDS = { history: historyField }

interface CachedChapterState {
  json: unknown
  doc: string
  epoch: number
}

const chapterStateCache = new Map<string, CachedChapterState>()

export function clearChapterEditorCache(): void {
  chapterStateCache.clear()
}

function pruneStaleCacheEntries(epoch: number): void {
  for (const [key, entry] of chapterStateCache) {
    if (entry.epoch !== epoch) {
      chapterStateCache.delete(key)
    }
  }
}

function readCachedState(
  key: string,
  doc: string,
  epoch: number,
  extensions: Extension[],
): EditorState | null {
  const hit = chapterStateCache.get(key)
  if (!hit || hit.doc !== doc || hit.epoch !== epoch) {
    if (hit) chapterStateCache.delete(key)
    return null
  }
  chapterStateCache.delete(key)
  chapterStateCache.set(key, hit)
  try {
    return EditorState.fromJSON(hit.json, { extensions }, SERIALIZED_STATE_FIELDS)
  } catch {
    chapterStateCache.delete(key)
    return null
  }
}

function writeCachedState(key: string, state: EditorState, epoch: number): void {
  chapterStateCache.delete(key)
  if (chapterStateCache.size >= MAX_CACHED_CHAPTER_STATES) {
    const oldest = chapterStateCache.keys().next().value
    if (oldest !== undefined) chapterStateCache.delete(oldest)
  }
  chapterStateCache.set(key, {
    json: state.toJSON(SERIALIZED_STATE_FIELDS),
    doc: state.doc.toString(),
    epoch,
  })
}

const chapterEditorTheme = EditorView.theme({
  '&': {
    height: '100%',
    display: 'flex',
    flexDirection: 'column',
    fontSize: 'var(--reading-body-size, 15px)',
    fontFamily: 'var(--app-font-sans)',
    backgroundColor: 'var(--card)',
    color: 'var(--foreground)',
    borderRadius: 'var(--radius-md)',
    border: '1px solid var(--border)',
    overflow: 'hidden',
    transition: 'border-color 150ms ease, box-shadow 150ms ease',
  },
  '&.cm-focused': {
    outline: 'none',
    borderColor: 'var(--ring)',
    boxShadow: '0 0 0 2px color-mix(in oklab, var(--ring) 25%, transparent)',
  },
  '.cm-scroller': {
    flex: '1 1 auto',
    minHeight: '0',
    overflow: 'auto',
    fontFamily: 'inherit',
    lineHeight: 'var(--reading-body-leading, 1.72)',
  },
  '.cm-content': {
    padding: '14px 18px',
    caretColor: 'var(--tone-brand-solid)',
    minHeight: '100%',
  },
  '.cm-line': {
    padding: '1px 0',
  },
  '.cm-cursor, .cm-dropCursor': {
    borderLeftColor: 'var(--tone-brand-solid)',
    borderLeftWidth: '2px',
  },
  '&.cm-focused .cm-selectionBackground, .cm-selectionBackground, .cm-content ::selection': {
    backgroundColor: 'var(--selection-bg)',
  },
  '.cm-selectionMatch': {
    backgroundColor: 'color-mix(in oklab, var(--tone-warning-solid) 14%, transparent)',
    borderRadius: '2px',
    paddingBlock: '1.5px 2.5px',
    boxDecorationBreak: 'clone',
    '-webkit-box-decoration-break': 'clone',
  },
  '.cm-searchMatch': {
    backgroundColor: 'var(--search-match-bg)',
    borderRadius: '2px',
    paddingBlock: '1.5px 2.5px',
    boxDecorationBreak: 'clone',
    '-webkit-box-decoration-break': 'clone',
  },
  '.cm-searchMatch.cm-searchMatch-selected': {
    backgroundColor: 'var(--search-match-active-bg)',
  },
  '.cm-placeholder': {
    color: 'var(--muted-foreground)',
  },
})

export interface ChapterEditorEngineOptions {
  parent: HTMLElement
  chapterKey: string
  initialDoc: string
  cacheEpoch?: number
  onDocChange: (nextDoc: string) => void
  onSave: () => void
  onBlur: () => void
  onCloseSearch?: () => void
  onSearchMetrics?: (metrics: EditorSearchMetrics) => void
}

export interface ChapterEditorEngine extends EditorSearchController {
  switchChapter: (chapterKey: string, doc: string) => void
  syncExternalDoc: (doc: string) => void
  setCacheEpoch: (epoch: number) => void
  destroy: () => void
}

export function createChapterEditorEngine(opts: ChapterEditorEngineOptions): ChapterEditorEngine {
  let activeKey = opts.chapterKey
  let activeEpoch = opts.cacheEpoch ?? 0
  let isSyncing = false
  pruneStaleCacheEntries(activeEpoch)
  // 离屏容器托管 @codemirror/search 的 Headless 占位面板，避免 .cm-panels-bottom 进入可见 DOM
  // 或在 display:none 时让 CM6 coveredMargins 返回 bottom=0 导致拖选自动向下滚。
  const hiddenPanelContainer = document.createElement('div')
  let activeSearch: EditorSearchParams = {
    open: false,
    query: '',
    replace: '',
    matchCase: false,
    regex: false,
  }

  const readSingleLineSelection = (targetView: EditorView): string | undefined => {
    const sel = targetView.state.selection.main
    if (sel.empty || sel.to - sel.from > MAX_PREFILL_SELECTION_LEN) return undefined
    const raw = targetView.state.sliceDoc(sel.from, sel.to).trim()
    if (!raw || raw.includes('\n') || raw.includes('\r')) return undefined
    return raw
  }

  const emitMetrics = (targetView: EditorView): EditorSearchMetrics => {
    const { metrics } = scanEditorSearchMatches(targetView.state, activeSearch)
    opts.onSearchMetrics?.(metrics)
    return metrics
  }

  const runFindStep = (step: typeof findNext) => (targetView: EditorView) => {
    if (!activeSearch.open || !activeSearch.query) return false
    return step(targetView)
  }

  const buildExtensions = (): Extension[] => [
    drawSelection({ cursorBlinkRate: 1100 }),
    EditorView.lineWrapping,
    history(),
    panels({ bottomContainer: hiddenPanelContainer }),
    search({ createPanel: createHiddenSearchPanel }),
    highlightSelectionMatches(),
    placeholder(t('workbench.editor.bodyPlaceholder')),
    chapterEditorTheme,
    EditorView.contentAttributes.of({
      'aria-label': t('workbench.editor.bodyAria'),
      'data-testid': 'chapter-editor-body',
    }),
    // 搜索/替换唤起快捷键统一归口外层 useWorkbenchSearchShortcuts（捕获阶段），
    // 此处仅维护编辑器局部操作键，避免双轨维护与平台键位分歧。
    keymap.of([
      {
        key: 'Mod-s',
        preventDefault: true,
        run: () => {
          opts.onSave()
          return true
        },
      },
      {
        key: 'Escape',
        run: () => {
          if (!activeSearch.open) return false
          opts.onCloseSearch?.()
          return true
        },
      },
      { key: 'F3', run: runFindStep(findNext) },
      { key: 'Shift-F3', run: runFindStep(findPrevious) },
      { key: 'Mod-g', run: runFindStep(findNext) },
      { key: 'Mod-Shift-g', run: runFindStep(findPrevious) },
      { key: 'Mod-d', run: selectNextOccurrence },
      ...historyKeymap,
      ...defaultKeymap,
    ]),
    EditorView.updateListener.of((update) => {
      if (update.docChanged && !isSyncing) {
        opts.onDocChange(update.state.doc.toString())
      }
      if (activeSearch.open && (update.docChanged || update.selectionSet)) {
        emitMetrics(update.view)
      }
    }),
    EditorView.domEventHandlers({
      blur: () => {
        opts.onBlur()
      },
    }),
  ]

  const makeState = (doc: string): EditorState =>
    EditorState.create({ doc, extensions: buildExtensions() })

  const resolveState = (key: string, doc: string): EditorState =>
    readCachedState(key, doc, activeEpoch, buildExtensions()) ?? makeState(doc)

  const view = new EditorView({
    state: resolveState(activeKey, opts.initialDoc),
    parent: opts.parent,
  })

  const setSearchState = (params: EditorSearchParams, snapToMatch = false): EditorSearchMetrics => {
    activeSearch = { ...params }
    if (!params.open) {
      closeSearchPanel(view)
      opts.onSearchMetrics?.(EMPTY_EDITOR_SEARCH_METRICS)
      return EMPTY_EDITOR_SEARCH_METRICS
    }
    openSearchPanel(view)
    view.dispatch({ effects: setSearchQuery.of(buildEditorSearchQuery(params)) })

    const scanned = scanEditorSearchMatches(view.state, activeSearch)
    if (snapToMatch && !scanned.exactMatch && scanned.nearestRange) {
      const { from, to } = scanned.nearestRange
      view.dispatch({
        selection: EditorSelection.single(from, to),
        effects: EditorView.scrollIntoView(EditorSelection.range(from, to), { y: 'center' }),
      })
      return emitMetrics(view)
    }
    opts.onSearchMetrics?.(scanned.metrics)
    return scanned.metrics
  }

  const switchChapter = (chapterKey: string, doc: string) => {
    if (chapterKey === activeKey) {
      syncExternalDoc(doc)
      return
    }
    if (activeKey) writeCachedState(activeKey, view.state, activeEpoch)
    activeKey = chapterKey
    isSyncing = true
    try {
      view.setState(resolveState(chapterKey, doc))
    } finally {
      isSyncing = false
    }
    if (activeSearch.open) setSearchState(activeSearch, false)
  }

  const setCacheEpoch = (epoch: number) => {
    if (epoch === activeEpoch) return
    activeEpoch = epoch
    pruneStaleCacheEntries(epoch)
  }

  const syncExternalDoc = (doc: string) => {
    if (view.composing || view.state.doc.toString() === doc) return
    if (activeKey) chapterStateCache.delete(activeKey)
    const prevScrollTop = view.scrollDOM.scrollTop
    isSyncing = true
    try {
      view.setState(makeState(doc))
    } finally {
      isSyncing = false
    }
    view.scrollDOM.scrollTop = prevScrollTop
    if (activeSearch.open) setSearchState(activeSearch, false)
  }

  return {
    switchChapter,
    syncExternalDoc,
    setCacheEpoch,
    setSearchState,
    findNext: () => {
      if (!activeSearch.open || !activeSearch.query) return
      findNext(view)
      emitMetrics(view)
    },
    findPrev: () => {
      if (!activeSearch.open || !activeSearch.query) return
      findPrevious(view)
      emitMetrics(view)
    },
    replaceCurrent: () => {
      if (!activeSearch.open || !activeSearch.query) return false
      const scanned = scanEditorSearchMatches(view.state, activeSearch)
      if (scanned.metrics.invalidRegex || scanned.metrics.totalCount === 0) return false
      const target = scanned.exactMatch ? view.state.selection.main : scanned.nearestRange
      if (!target || target.from === target.to) return false
      const slice = view.state.sliceDoc(target.from, target.to)
      const insert = computeEditorReplacement(slice, activeSearch)
      if (insert === null) return false
      if (insert === slice) {
        findNext(view)
        emitMetrics(view)
        return false
      }
      const nextAnchor = target.from + insert.length
      view.dispatch({
        changes: { from: target.from, to: target.to, insert },
        selection: EditorSelection.cursor(nextAnchor),
        userEvent: 'input.replace',
      })
      const after = scanEditorSearchMatches(view.state, activeSearch)
      if (after.nearestRange) {
        const { from, to } = after.nearestRange
        view.dispatch({
          selection: EditorSelection.single(from, to),
          effects: EditorView.scrollIntoView(EditorSelection.range(from, to), { y: 'center' }),
        })
      }
      emitMetrics(view)
      return true
    },
    replaceAll: () => {
      if (!activeSearch.open || !activeSearch.query) return false
      const changes = collectEditorReplaceAllChanges(view.state, activeSearch)
      if (changes.length === 0) return false
      view.dispatch({ changes, userEvent: 'input.replace.all' })
      emitMetrics(view)
      return true
    },
    closeSearch: (restoreFocus = false) => {
      activeSearch = { ...activeSearch, open: false }
      closeSearchPanel(view)
      opts.onSearchMetrics?.(EMPTY_EDITOR_SEARCH_METRICS)
      if (restoreFocus) view.focus()
    },
    getSelectedSingleLine: () => readSingleLineSelection(view),
    destroy: () => {
      if (activeKey) writeCachedState(activeKey, view.state, activeEpoch)
      view.destroy()
    },
  }
}
