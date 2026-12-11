import { reactive, ref } from 'vue'
import { t } from '@/lib/i18n'
import type {
  ChapterFindPromotePayload,
  ChapterFindViewState,
  EditorSearchController,
  EditorSearchMetrics,
} from '@/types/search'

export interface UseEditorFindBarOptions {
  getEngine: () => EditorSearchController | null
  getSeedQuery?: () => string
  onPromoteBookSearch: (payload: ChapterFindPromotePayload) => void
}

/**
 * 桥接编辑态 CodeMirror Headless 搜索内核与统一 `ChapterFindBar.vue`，
 * 保持阅读/文本/编辑三态查找条视觉一致，并支持编辑态折叠替换与升级全书搜索替换。
 */
export function useEditorFindBar(options: UseEditorFindBarOptions) {
  const find = reactive<ChapterFindViewState>({
    open: false,
    query: '',
    matchCase: false,
    regex: false,
    loading: false,
    error: '',
    currentIndex: -1,
    totalCount: 0,
    truncated: false,
    focusSeq: 0,
  })

  const replaceOpen = ref(false)
  const replaceText = ref('')
  const replaceFocusSeq = ref(0)

  const applyMetrics = (metrics: EditorSearchMetrics) => {
    find.currentIndex = metrics.currentIndex
    find.totalCount = metrics.totalCount
    find.truncated = metrics.truncated
    find.error = metrics.invalidRegex ? t('workbench.search.invalidRegex') : ''
  }

  const syncToEngine = (snapToMatch: boolean) => {
    const engine = options.getEngine()
    if (!engine) return
    engine.setSearchState(
      {
        open: find.open,
        query: find.query,
        replace: replaceText.value,
        matchCase: find.matchCase,
        regex: find.regex,
      },
      snapToMatch,
    )
  }

  const openFind = (replaceMode = false, initialQuery?: string) => {
    find.open = true
    const seeded =
      initialQuery?.trim() ||
      (!find.query
        ? (options.getEngine()?.getSelectedSingleLine() ?? options.getSeedQuery?.()?.trim() ?? '')
        : '')
    if (seeded) {
      find.query = seeded
    }
    if (replaceMode) {
      replaceOpen.value = true
      if (find.query) {
        replaceFocusSeq.value += 1
      } else {
        find.focusSeq += 1
      }
    } else {
      find.focusSeq += 1
    }
    syncToEngine(true)
  }

  const setQuery = (value: string) => {
    find.query = value
    syncToEngine(true)
  }

  const setMatchCase = (value: boolean) => {
    if (find.matchCase === value) return
    find.matchCase = value
    syncToEngine(true)
  }

  const setRegex = (value: boolean) => {
    if (find.regex === value) return
    find.regex = value
    syncToEngine(true)
  }

  const setReplaceOpen = (open: boolean) => {
    replaceOpen.value = open
    if (open && find.query) {
      replaceFocusSeq.value += 1
    }
  }

  const setReplaceText = (value: string) => {
    replaceText.value = value
    syncToEngine(false)
  }

  const findNext = () => {
    options.getEngine()?.findNext()
  }

  const findPrev = () => {
    options.getEngine()?.findPrev()
  }

  const replaceOne = () => {
    options.getEngine()?.replaceCurrent()
  }

  const replaceAll = () => {
    options.getEngine()?.replaceAll()
  }

  const close = (restoreFocus = true) => {
    if (!find.open) return
    find.open = false
    find.error = ''
    find.currentIndex = -1
    find.totalCount = 0
    find.truncated = false
    options.getEngine()?.closeSearch(restoreFocus)
  }

  const reset = () => {
    close(false)
    find.query = ''
    find.matchCase = false
    find.regex = false
    replaceOpen.value = false
    replaceText.value = ''
  }

  const syncEngineOnReady = () => {
    if (!find.open) return
    syncToEngine(false)
  }

  const promoteToBookSearch = () => {
    options.onPromoteBookSearch({
      query: find.query,
      matchCase: find.matchCase,
      regex: find.regex,
      replaceText: replaceText.value,
      replaceOpen: replaceOpen.value,
    })
  }

  return {
    find,
    replaceOpen,
    replaceText,
    replaceFocusSeq,
    applyMetrics,
    openFind,
    setQuery,
    setMatchCase,
    setRegex,
    setReplaceOpen,
    setReplaceText,
    findNext,
    findPrev,
    replaceOne,
    replaceAll,
    close,
    reset,
    syncEngineOnReady,
    promoteToBookSearch,
  }
}
