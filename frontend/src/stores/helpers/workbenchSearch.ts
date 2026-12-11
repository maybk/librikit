import { computed, onScopeDispose, ref, shallowRef, watch } from 'vue'
import { workbenchApi } from '@/api/workbench'
import { readUserError } from '@/domain/error'
import {
  buildSearchMatchKey,
  buildTextHighlightSpec,
  groupHighlightSpansByLine,
} from '@/domain/workbench'
import { errorMessage } from '@/presentation/error'
import {
  createBookReplaceActions,
  type BookReplaceCallbacks,
} from '@/stores/helpers/workbenchBookReplace'
import type { WorkbenchRuntimeState } from '@/stores/helpers/workbenchState'
import type {
  BookSearchMatch,
  BookSearchResult,
  BookSearchViewState,
  ChapterFindPromotePayload,
  HighlightSpan,
  TextHighlightSpec,
  WorkbenchLeftTab,
} from '@/types/search'

const SEARCH_DEBOUNCE_MS = 180

export interface WorkbenchBookSearchCallbacks extends BookReplaceCallbacks {
  jumpToChapterLine: (chapterId: string, line: number | null) => void
  onFocusHighlight?: () => void
}

export interface ActiveBookSearchMatch {
  chapterId: string
  line: number
  matchCol: number
  inTitle: boolean
}

/** 管理工作台左侧栏模式切换（目录 / 全书搜索）、按需流式全书搜索与全书/单章/单条替换状态。 */
export function createWorkbenchBookSearchFlow(
  state: WorkbenchRuntimeState,
  callbacks: WorkbenchBookSearchCallbacks,
) {
  const leftTab = ref<WorkbenchLeftTab>('outline')
  const query = ref('')
  const matchCase = ref(false)
  const regex = ref(false)
  const loading = ref(false)
  const error = ref('')
  const result = shallowRef<BookSearchResult | null>(null)
  const activeMatch = ref<ActiveBookSearchMatch | null>(null)
  const collapsedChapterIds = shallowRef<ReadonlySet<string>>(new Set())
  const focusSeq = ref(0)
  const replaceOpen = ref(false)
  const replaceText = ref('')
  const replacing = ref(false)
  const replaceFocusSeq = ref(0)

  let searchSeq = 0
  let debounceTimer: ReturnType<typeof setTimeout> | null = null

  const clearTimer = () => {
    if (debounceTimer !== null) {
      clearTimeout(debounceTimer)
      debounceTimer = null
    }
  }

  onScopeDispose(clearTimer)

  const activeMatchKey = computed<string | null>(() => {
    const cur = activeMatch.value
    return cur ? buildSearchMatchKey(cur.chapterId, cur.line, cur.matchCol) : null
  })

  const executeSearch = async (): Promise<void> => {
    const bookId = state.bookState.value?.book.id
    const q = query.value
    if (!bookId || !q) {
      searchSeq += 1
      loading.value = false
      error.value = ''
      result.value = null
      if (activeMatch.value) {
        activeMatch.value = null
        state.setHighlightLine(null)
      }
      return
    }

    const reqId = ++searchSeq
    loading.value = true
    error.value = ''
    try {
      const res = await workbenchApi.searchBook(bookId, {
        query: q,
        matchCase: matchCase.value,
        regex: regex.value,
      })
      if (reqId !== searchSeq || !state.isCurrent(bookId)) return
      result.value = res
      if (collapsedChapterIds.value.size > 0) {
        const validIds = new Set(res.groups.map((g) => g.chapterId))
        const pruned = new Set<string>()
        for (const id of collapsedChapterIds.value) {
          if (validIds.has(id)) pruned.add(id)
        }
        collapsedChapterIds.value = pruned
      }
      if (activeMatch.value) {
        const key = buildSearchMatchKey(
          activeMatch.value.chapterId,
          activeMatch.value.line,
          activeMatch.value.matchCol,
        )
        const exists = res.groups.some((g) =>
          g.matches.some((m) => buildSearchMatchKey(m.chapterId, m.line, m.matchCol) === key),
        )
        if (!exists) activeMatch.value = null
      }
    } catch (err) {
      if (
        reqId !== searchSeq ||
        !state.isCurrent(bookId) ||
        readUserError(err)?.code === 'canceled'
      ) {
        return
      }
      error.value = errorMessage(err)
      result.value = null
      activeMatch.value = null
    } finally {
      if (reqId === searchSeq) loading.value = false
    }
  }

  const scheduleSearch = (immediate = false) => {
    clearTimer()
    if (!query.value || immediate) {
      void executeSearch()
      return
    }
    debounceTimer = setTimeout(() => {
      debounceTimer = null
      void executeSearch()
    }, SEARCH_DEBOUNCE_MS)
  }

  const setLeftTab = (tab: WorkbenchLeftTab) => {
    leftTab.value = tab
    if (tab === 'search') {
      callbacks.onFocusHighlight?.()
      focusSeq.value += 1
    }
  }

  const openBookSearch = (initialQuery?: string) => {
    leftTab.value = 'search'
    callbacks.onFocusHighlight?.()
    if (initialQuery !== undefined && initialQuery.trim() !== '') {
      query.value = initialQuery
      scheduleSearch(true)
    }
    focusSeq.value += 1
  }

  const openBookReplace = (initialQuery?: string) => {
    leftTab.value = 'search'
    replaceOpen.value = true
    callbacks.onFocusHighlight?.()
    if (initialQuery !== undefined && initialQuery.trim() !== '') {
      query.value = initialQuery
      scheduleSearch(true)
    }
    if (query.value) replaceFocusSeq.value += 1
    else focusSeq.value += 1
  }

  const applyFromChapterFind = (
    nextQuery: string | ChapterFindPromotePayload,
    nextMatchCase = false,
    nextRegex = false,
  ) => {
    if (typeof nextQuery === 'object') {
      matchCase.value = nextQuery.matchCase
      regex.value = nextQuery.regex
      query.value = nextQuery.query
      if (nextQuery.replaceText !== undefined) replaceText.value = nextQuery.replaceText
      if (nextQuery.replaceOpen) replaceOpen.value = true
    } else {
      matchCase.value = nextMatchCase
      regex.value = nextRegex
      query.value = nextQuery
    }
    leftTab.value = 'search'
    callbacks.onFocusHighlight?.()
    if (replaceOpen.value && query.value) replaceFocusSeq.value += 1
    else focusSeq.value += 1
    scheduleSearch(true)
  }

  const setQuery = (next: string) => {
    query.value = next
    callbacks.onFocusHighlight?.()
    scheduleSearch(false)
  }

  const setMatchCase = (next: boolean) => {
    matchCase.value = next
    callbacks.onFocusHighlight?.()
    scheduleSearch(true)
  }

  const setRegex = (next: boolean) => {
    regex.value = next
    callbacks.onFocusHighlight?.()
    scheduleSearch(true)
  }

  const setReplaceOpen = (open: boolean) => {
    replaceOpen.value = open
    if (open && query.value) replaceFocusSeq.value += 1
  }

  const setReplaceText = (next: string) => {
    replaceText.value = next
  }

  const { replaceAllInBook, replaceInChapter, replaceSingleMatch } = createBookReplaceActions(
    state,
    {
      query,
      replaceText,
      matchCase,
      regex,
      replacing,
      getBookRevision: () => result.value?.bookRevision,
      refreshSearch: executeSearch,
      callbacks,
    },
  )

  const clearSearch = () => {
    clearTimer()
    searchSeq += 1
    query.value = ''
    loading.value = false
    error.value = ''
    result.value = null
    if (activeMatch.value) {
      activeMatch.value = null
      state.setHighlightLine(null)
    }
    collapsedChapterIds.value = new Set()
  }

  const resetAll = () => {
    clearSearch()
    leftTab.value = 'outline'
    matchCase.value = false
    regex.value = false
    replaceOpen.value = false
    replaceText.value = ''
    replacing.value = false
  }

  const toggleGroupCollapsed = (chapterId: string) => {
    const next = new Set(collapsedChapterIds.value)
    if (next.has(chapterId)) next.delete(chapterId)
    else next.add(chapterId)
    collapsedChapterIds.value = next
  }

  const toggleAllGroups = () => {
    const groups = result.value?.groups ?? []
    if (groups.length === 0) return
    const allCollapsed = groups.every((g) => collapsedChapterIds.value.has(g.chapterId))
    collapsedChapterIds.value = allCollapsed ? new Set() : new Set(groups.map((g) => g.chapterId))
  }

  const jumpToMatch = (match: BookSearchMatch) => {
    callbacks.onFocusHighlight?.()
    activeMatch.value = {
      chapterId: match.chapterId,
      line: match.line,
      matchCol: match.matchCol,
      inTitle: match.inTitle,
    }
    callbacks.jumpToChapterLine(match.chapterId, match.inTitle ? -1 : match.line)
  }

  watch(
    () =>
      [state.bookState.value?.book.id ?? '', state.bookState.value?.book.revision ?? 0] as const,
    ([nextBookId, nextRev], [prevBookId, prevRev]) => {
      if (nextBookId !== prevBookId) {
        resetAll()
        return
      }
      if (nextBookId && nextRev !== prevRev && query.value && !replacing.value) {
        if (result.value?.bookRevision === nextRev) return
        scheduleSearch(false)
      }
    },
  )

  const currentChapterSpans = computed<ReadonlyMap<number, readonly HighlightSpan[]>>(() => {
    if (!regex.value || !result.value || !state.selectedChapterId.value) return new Map()
    const group = result.value.groups.find((g) => g.chapterId === state.selectedChapterId.value)
    return group ? groupHighlightSpansByLine(group.matches) : new Map()
  })

  const highlight = computed<TextHighlightSpec | null>(() => {
    const hit = activeMatch.value
    const sameChapter = hit?.chapterId === state.selectedChapterId.value
    if (!query.value || error.value || (leftTab.value !== 'search' && !sameChapter)) {
      return null
    }
    return buildTextHighlightSpec({
      regex: regex.value,
      query: query.value,
      matchCase: matchCase.value,
      lineSpans: currentChapterSpans.value,
      activeLine: sameChapter ? hit.line : null,
      activeMatchCol: sameChapter ? hit.matchCol : null,
      activeInTitle: sameChapter ? hit.inTitle : false,
    })
  })

  const viewState = computed<BookSearchViewState>(() => ({
    query: query.value,
    matchCase: matchCase.value,
    regex: regex.value,
    loading: loading.value,
    error: error.value,
    result: result.value,
    activeMatchKey: activeMatchKey.value,
    collapsedChapterIds: collapsedChapterIds.value,
    focusSeq: focusSeq.value,
    replaceOpen: replaceOpen.value,
    replaceText: replaceText.value,
    replacing: replacing.value,
    replaceFocusSeq: replaceFocusSeq.value,
  }))

  return {
    leftTab,
    query,
    matchCase,
    regex,
    loading,
    error,
    result,
    activeMatch,
    activeMatchKey,
    collapsedChapterIds,
    focusSeq,
    replaceOpen,
    replaceText,
    replacing,
    replaceFocusSeq,
    highlight,
    viewState,
    setLeftTab,
    openBookSearch,
    openBookReplace,
    applyFromChapterFind,
    setQuery,
    setMatchCase,
    setRegex,
    setReplaceOpen,
    setReplaceText,
    replaceAllInBook,
    replaceInChapter,
    replaceSingleMatch,
    clearSearch,
    resetAll,
    toggleGroupCollapsed,
    toggleAllGroups,
    jumpToMatch,
  }
}

export type WorkbenchBookSearchFlow = ReturnType<typeof createWorkbenchBookSearchFlow>
