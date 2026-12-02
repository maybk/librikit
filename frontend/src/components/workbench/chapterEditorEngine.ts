import { defaultKeymap, history, historyKeymap } from '@codemirror/commands'
import {
  highlightSelectionMatches,
  openSearchPanel,
  search,
  searchKeymap,
} from '@codemirror/search'
import { EditorState, type Extension } from '@codemirror/state'
import { drawSelection, EditorView, keymap, placeholder } from '@codemirror/view'
import { registerChapterEditorCacheEvictor } from '@/stores/helpers/workbenchEditor'
import { t } from '@/lib/i18n'

const MAX_CACHED_CHAPTER_STATES = 8

interface CachedChapterState {
  state: EditorState
  doc: string
}

const chapterStateCache = new Map<string, CachedChapterState>()

export function clearChapterEditorCache(): void {
  chapterStateCache.clear()
}

export function clearChapterEditorCacheForBook(bookId: string): void {
  if (!bookId) return
  const needle = `:${bookId}:`
  for (const key of chapterStateCache.keys()) {
    if (key.includes(needle)) {
      chapterStateCache.delete(key)
    }
  }
}

registerChapterEditorCacheEvictor(clearChapterEditorCacheForBook)

function readCachedState(key: string, doc: string): EditorState | null {
  const hit = chapterStateCache.get(key)
  if (!hit || hit.doc !== doc) {
    if (hit) chapterStateCache.delete(key)
    return null
  }
  chapterStateCache.delete(key)
  chapterStateCache.set(key, hit)
  return hit.state
}

function writeCachedState(key: string, state: EditorState): void {
  chapterStateCache.delete(key)
  if (chapterStateCache.size >= MAX_CACHED_CHAPTER_STATES) {
    const oldest = chapterStateCache.keys().next().value
    if (oldest !== undefined) chapterStateCache.delete(oldest)
  }
  chapterStateCache.set(key, { state, doc: state.doc.toString() })
}

function buildSearchPhrases(): Record<string, string> {
  return {
    Find: t('workbench.editor.search.find'),
    Replace: t('workbench.editor.search.replacePlaceholder'),
    next: t('workbench.editor.search.next'),
    previous: t('workbench.editor.search.previous'),
    all: t('workbench.editor.search.all'),
    'match case': t('workbench.editor.search.matchCase'),
    regexp: t('workbench.editor.search.regexp'),
    'by word': t('workbench.editor.search.byWord'),
    replace: t('workbench.editor.search.replace'),
    'replace all': t('workbench.editor.search.replaceAll'),
    close: t('workbench.editor.search.close'),
    'current match': t('workbench.editor.search.currentMatch'),
    'on line': t('workbench.editor.search.onLine'),
    'replaced $ matches': t('workbench.editor.search.replacedMatches'),
    'replaced match on line $': t('workbench.editor.search.replacedMatchOnLine'),
    'Go to line': t('workbench.editor.search.goToLine'),
    go: t('workbench.editor.search.go'),
  }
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
  '.cm-panels': {
    backgroundColor: 'var(--surface-2)',
    color: 'var(--foreground)',
    fontFamily: 'var(--app-font-sans)',
    fontSize: '12px',
  },
  '.cm-panels.cm-panels-top': {
    borderBottom: '1px solid var(--border)',
  },
  '.cm-search': {
    display: 'flex',
    flexWrap: 'wrap',
    alignItems: 'center',
    gap: '6px',
    padding: '8px 12px',
  },
  '.cm-search input.cm-textfield': {
    height: '26px',
    padding: '0 8px',
    fontSize: '12px',
    color: 'var(--foreground)',
    backgroundColor: 'var(--background)',
    border: '1px solid var(--border)',
    borderRadius: 'var(--radius-sm)',
    outline: 'none',
  },
  '.cm-search input.cm-textfield:focus': {
    borderColor: 'var(--ring)',
  },
  '.cm-search button.cm-button': {
    height: '26px',
    padding: '0 8px',
    fontSize: '12px',
    color: 'var(--foreground)',
    backgroundImage: 'none',
    backgroundColor: 'var(--background)',
    border: '1px solid var(--border)',
    borderRadius: 'var(--radius-sm)',
    cursor: 'pointer',
  },
  '.cm-search button.cm-button:hover': {
    backgroundColor: 'var(--accent)',
  },
  '.cm-search label': {
    display: 'inline-flex',
    alignItems: 'center',
    gap: '4px',
    fontSize: '11px',
    color: 'var(--muted-foreground)',
    cursor: 'pointer',
  },
  '.cm-search button[name=close]': {
    position: 'static',
    marginLeft: 'auto',
    height: '24px',
    width: '24px',
    padding: '0',
    fontSize: '15px',
    lineHeight: '1',
    color: 'var(--muted-foreground)',
    backgroundColor: 'transparent',
    border: 'none',
    borderRadius: 'var(--radius-sm)',
    cursor: 'pointer',
  },
  '.cm-search button[name=close]:hover': {
    backgroundColor: 'var(--accent)',
    color: 'var(--foreground)',
  },
})

export interface ChapterEditorEngineOptions {
  parent: HTMLElement
  chapterKey: string
  initialDoc: string
  onDocChange: (nextDoc: string) => void
  onSave: () => void
  onBlur: () => void
}

export interface ChapterEditorEngine {
  switchChapter: (chapterKey: string, doc: string) => void
  syncExternalDoc: (doc: string) => void
  openSearch: () => void
  destroy: () => void
}

export function createChapterEditorEngine(opts: ChapterEditorEngineOptions): ChapterEditorEngine {
  let activeKey = opts.chapterKey
  let isSyncing = false

  const buildExtensions = (): Extension[] => [
    drawSelection({ cursorBlinkRate: 1100 }),
    EditorView.lineWrapping,
    history(),
    search({ top: true }),
    highlightSelectionMatches(),
    EditorState.phrases.of(buildSearchPhrases()),
    placeholder(t('workbench.editor.bodyPlaceholder')),
    chapterEditorTheme,
    EditorView.contentAttributes.of({
      'aria-label': t('workbench.editor.bodyAria'),
      'data-testid': 'chapter-editor-body',
    }),
    keymap.of([
      {
        key: 'Mod-s',
        preventDefault: true,
        run: () => {
          opts.onSave()
          return true
        },
      },
      ...searchKeymap,
      ...historyKeymap,
      ...defaultKeymap,
    ]),
    EditorView.updateListener.of((update) => {
      if (!update.docChanged || isSyncing) return
      opts.onDocChange(update.state.doc.toString())
    }),
    EditorView.domEventHandlers({
      blur: () => {
        opts.onBlur()
      },
    }),
  ]

  const makeState = (doc: string): EditorState =>
    EditorState.create({
      doc,
      extensions: buildExtensions(),
    })

  const resolveState = (key: string, doc: string): EditorState =>
    readCachedState(key, doc) ?? makeState(doc)

  const view = new EditorView({
    state: resolveState(activeKey, opts.initialDoc),
    parent: opts.parent,
  })

  const switchChapter = (chapterKey: string, doc: string) => {
    if (chapterKey === activeKey) {
      syncExternalDoc(doc)
      return
    }
    if (activeKey) writeCachedState(activeKey, view.state)
    activeKey = chapterKey
    isSyncing = true
    try {
      view.setState(resolveState(chapterKey, doc))
    } finally {
      isSyncing = false
    }
  }

  const syncExternalDoc = (doc: string) => {
    if (view.composing) return
    if (view.state.doc.toString() === doc) return
    if (activeKey) chapterStateCache.delete(activeKey)
    isSyncing = true
    try {
      view.setState(makeState(doc))
    } finally {
      isSyncing = false
    }
  }

  return {
    switchChapter,
    syncExternalDoc,
    openSearch: () => {
      openSearchPanel(view)
    },
    destroy: () => {
      if (activeKey) writeCachedState(activeKey, view.state)
      view.destroy()
    },
  }
}
