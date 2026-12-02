import { computed, onScopeDispose, ref, shallowRef, watch } from 'vue'
import { workbenchApi } from '@/api/workbench'
import { readUserError } from '@/domain/error'
import { compileSearchMatcher, findMatchesInChapter } from '@/domain/workbench'
import { errorMessage } from '@/presentation/error'
import type { ChapterPreviewFlow } from '@/stores/helpers/workbenchPreview'
import type { WorkbenchBookSearchFlow } from '@/stores/helpers/workbenchSearch'
import type { WorkbenchRuntimeState } from '@/stores/helpers/workbenchState'
import type { LocalChapterMatch, TextHighlightSpec } from '@/types/search'
import type { ChapterEntry } from '@/types/workbench'

const REMOTE_FIND_DEBOUNCE_MS = 180
const CHAPTER_MAX_MATCHES = 2000

/** 管理阅读/原文模式章内查找浮条（常规章零 IPC 前端实时匹配，超大截断章后端单章兜底）与正文统一高亮投影。 */
export function createWorkbenchChapterFindFlow(
  state: WorkbenchRuntimeState,
  preview: ChapterPreviewFlow,
  bookSearch: WorkbenchBookSearchFlow,
  getSelectedChapter: () => ChapterEntry | null,
) {
  const open = ref(false)
  const query = ref('')
  const matchCase = ref(false)
  const regex = ref(false)
  const focusSeq = ref(0)
  const currentIndex = ref(-1)
  const loading = ref(false)
  const remoteError = ref('')
  const remoteMatches = shallowRef<LocalChapterMatch[]>([])
  const remoteTruncated = ref(false)
  const highlightSource = ref<'book' | 'chapter'>('book')
  const autoFocusOnNextMatches = ref(false)

  let remoteSeq = 0
  let debounceTimer: ReturnType<typeof setTimeout> | null = null

  const clearTimer = () => {
    if (debounceTimer !== null) {
      clearTimeout(debounceTimer)
      debounceTimer = null
    }
  }

  onScopeDispose(clearTimer)

  const isCompleteInMemory = computed(() => {
    const ch = getSelectedChapter()
    if (!ch) return false
    return (
      preview.previewChapterId.value === ch.id &&
      !preview.previewTruncated.value &&
      !preview.previewHasPrev.value
    )
  })

  const localResult = computed(() => {
    if (!open.value || !query.value || !isCompleteInMemory.value) {
      return { matches: [] as LocalChapterMatch[], truncated: false, error: '' }
    }
    const ch = getSelectedChapter()
    if (!ch) return { matches: [] as LocalChapterMatch[], truncated: false, error: '' }
    const compiled = compileSearchMatcher(query.value, {
      matchCase: matchCase.value,
      regex: regex.value,
    })
    if (!compiled.ok) {
      return { matches: [] as LocalChapterMatch[], truncated: false, error: compiled.error }
    }
    const found = findMatchesInChapter(
      ch.title,
      ch.hasTitleLine,
      preview.previewLines.value,
      preview.previewStartLine.value,
      compiled.matcher,
      CHAPTER_MAX_MATCHES,
    )
    return { matches: found.matches, truncated: found.truncated, error: '' }
  })

  const executeRemoteFind = async (): Promise<void> => {
    const bookId = state.bookState.value?.book.id
    const ch = getSelectedChapter()
    const q = query.value
    if (!open.value || !bookId || !ch || !q || isCompleteInMemory.value) {
      remoteSeq += 1
      loading.value = false
      remoteError.value = ''
      remoteMatches.value = []
      remoteTruncated.value = false
      return
    }

    const reqId = ++remoteSeq
    loading.value = true
    remoteError.value = ''
    try {
      const res = await workbenchApi.searchBook(bookId, {
        query: q,
        matchCase: matchCase.value,
        regex: regex.value,
        chapterId: ch.id,
        maxMatches: CHAPTER_MAX_MATCHES,
      })
      if (reqId !== remoteSeq || !state.isCurrent(bookId)) return
      const hits: LocalChapterMatch[] = []
      for (const g of res.groups) {
        for (const m of g.matches) {
          hits.push({ line: m.line, matchCol: m.matchCol, inTitle: m.inTitle })
        }
      }
      remoteMatches.value = hits
      remoteTruncated.value = res.truncated
    } catch (err) {
      if (
        reqId !== remoteSeq ||
        !state.isCurrent(bookId) ||
        readUserError(err)?.code === 'canceled'
      ) {
        return
      }
      remoteError.value = errorMessage(err)
      remoteMatches.value = []
      remoteTruncated.value = false
    } finally {
      if (reqId === remoteSeq) loading.value = false
    }
  }

  const scheduleRemoteFind = (immediate = false) => {
    clearTimer()
    if (!open.value || !query.value || isCompleteInMemory.value || immediate) {
      void executeRemoteFind()
      return
    }
    debounceTimer = setTimeout(() => {
      debounceTimer = null
      void executeRemoteFind()
    }, REMOTE_FIND_DEBOUNCE_MS)
  }

  const matches = computed<readonly LocalChapterMatch[]>(() =>
    isCompleteInMemory.value ? localResult.value.matches : remoteMatches.value,
  )

  const truncated = computed(() =>
    isCompleteInMemory.value ? localResult.value.truncated : remoteTruncated.value,
  )

  const error = computed(() =>
    isCompleteInMemory.value ? localResult.value.error : remoteError.value,
  )

  const focusMatchAt = (index: number) => {
    const list = matches.value
    const ch = getSelectedChapter()
    if (!ch || list.length === 0) {
      currentIndex.value = -1
      return
    }
    const normalized = ((index % list.length) + list.length) % list.length
    currentIndex.value = normalized
    const target = list[normalized]!
    highlightSource.value = 'chapter'
    state.setHighlightLine(target.inTitle ? -1 : target.line)
    const loadLine = target.inTitle ? 0 : target.line
    if (
      preview.previewChapterId.value !== ch.id ||
      loadLine < preview.previewStartLine.value ||
      loadLine > preview.previewEndLine.value
    ) {
      void preview.loadChapterPreview(ch.id, { targetLine: loadLine })
    }
  }

  watch(
    () => state.selectedChapterId.value,
    (nextChId, prevChId) => {
      if (nextChId === prevChId) return
      // 切章时立刻清零旧章下标与远端快照，避免新章错显上一章计数或抢走阅读顶部位置。
      remoteSeq += 1
      currentIndex.value = -1
      autoFocusOnNextMatches.value = false
      remoteMatches.value = []
      remoteTruncated.value = false
      remoteError.value = ''
      loading.value = false
      if (open.value && query.value && !isCompleteInMemory.value) {
        scheduleRemoteFind(false)
      }
    },
  )

  watch([isCompleteInMemory, () => state.bookState.value?.book.revision], ([complete]) => {
    if (!open.value || !query.value) {
      currentIndex.value = -1
      scheduleRemoteFind(true)
      return
    }
    scheduleRemoteFind(complete)
  })

  watch(matches, (list) => {
    if (!open.value || list.length === 0) {
      currentIndex.value = -1
      autoFocusOnNextMatches.value = false
      return
    }
    if (highlightSource.value !== 'chapter') return
    if (autoFocusOnNextMatches.value) {
      autoFocusOnNextMatches.value = false
      focusMatchAt(0)
    } else if (currentIndex.value >= list.length) {
      currentIndex.value = -1
    }
  })

  watch(
    () => state.bookState.value?.book.id ?? '',
    (nextId, prevId) => {
      if (nextId !== prevId) resetAll()
    },
  )

  const openFind = (initialQuery?: string) => {
    open.value = true
    highlightSource.value = 'chapter'
    if (initialQuery !== undefined && initialQuery.trim() !== '') {
      query.value = initialQuery
      currentIndex.value = -1
      autoFocusOnNextMatches.value = true
      if (isCompleteInMemory.value) {
        if (matches.value.length > 0) {
          autoFocusOnNextMatches.value = false
          focusMatchAt(0)
        }
      } else {
        scheduleRemoteFind(true)
      }
    } else if (!isCompleteInMemory.value && query.value) {
      autoFocusOnNextMatches.value = currentIndex.value < 0
      scheduleRemoteFind(true)
    } else if (matches.value.length > 0 && currentIndex.value < 0) {
      focusMatchAt(0)
    }
    focusSeq.value += 1
  }

  const closeFind = () => {
    clearTimer()
    remoteSeq += 1
    open.value = false
    loading.value = false
    currentIndex.value = -1
    autoFocusOnNextMatches.value = false
    if (highlightSource.value === 'chapter') {
      state.setHighlightLine(null)
      if (bookSearch.leftTab.value === 'search' && bookSearch.query.value) {
        highlightSource.value = 'book'
      }
    }
  }

  const setQuery = (next: string) => {
    query.value = next
    currentIndex.value = -1
    highlightSource.value = 'chapter'
    if (!next) {
      autoFocusOnNextMatches.value = false
      state.setHighlightLine(null)
      scheduleRemoteFind(true)
      return
    }
    autoFocusOnNextMatches.value = true
    scheduleRemoteFind(false)
  }

  const setMatchCase = (next: boolean) => {
    matchCase.value = next
    currentIndex.value = -1
    highlightSource.value = 'chapter'
    autoFocusOnNextMatches.value = Boolean(query.value)
    scheduleRemoteFind(true)
  }

  const setRegex = (next: boolean) => {
    regex.value = next
    currentIndex.value = -1
    highlightSource.value = 'chapter'
    autoFocusOnNextMatches.value = Boolean(query.value)
    scheduleRemoteFind(true)
  }

  const step = (delta: 1 | -1) => {
    const list = matches.value
    if (list.length === 0) return
    const base = currentIndex.value < 0 ? (delta > 0 ? -1 : 0) : currentIndex.value
    focusMatchAt(base + delta)
  }

  const promoteToBookSearch = () => {
    const q = query.value
    const mc = matchCase.value
    const rx = regex.value
    closeFind()
    bookSearch.applyFromChapterFind(q, mc, rx)
  }

  const useBookHighlight = () => {
    highlightSource.value = 'book'
  }

  const resetAll = () => {
    clearTimer()
    remoteSeq += 1
    open.value = false
    query.value = ''
    matchCase.value = false
    regex.value = false
    currentIndex.value = -1
    loading.value = false
    remoteError.value = ''
    remoteMatches.value = []
    remoteTruncated.value = false
    highlightSource.value = 'book'
    autoFocusOnNextMatches.value = false
  }

  const activeTextHighlight = computed<TextHighlightSpec | null>(() => {
    if (open.value && query.value && !error.value && highlightSource.value === 'chapter') {
      const cur = currentIndex.value >= 0 ? matches.value[currentIndex.value] : null
      return {
        query: query.value,
        matchCase: matchCase.value,
        regex: regex.value,
        activeLine: cur ? (cur.inTitle ? -1 : cur.line) : null,
        activeMatchCol: cur ? cur.matchCol : null,
        activeInTitle: Boolean(cur?.inTitle),
      }
    }

    if (
      bookSearch.query.value &&
      !bookSearch.error.value &&
      (bookSearch.leftTab.value === 'search' ||
        bookSearch.activeMatch.value?.chapterId === state.selectedChapterId.value)
    ) {
      const sameChapter = bookSearch.activeMatch.value?.chapterId === state.selectedChapterId.value
      return {
        query: bookSearch.query.value,
        matchCase: bookSearch.matchCase.value,
        regex: bookSearch.regex.value,
        activeLine: sameChapter ? bookSearch.activeMatch.value!.line : null,
        activeMatchCol: sameChapter ? bookSearch.activeMatch.value!.matchCol : null,
        activeInTitle: sameChapter ? bookSearch.activeMatch.value!.inTitle : false,
      }
    }

    return null
  })

  return {
    open,
    query,
    matchCase,
    regex,
    focusSeq,
    currentIndex,
    matches,
    truncated,
    error,
    loading,
    activeTextHighlight,
    openFind,
    closeFind,
    setQuery,
    setMatchCase,
    setRegex,
    step,
    promoteToBookSearch,
    useBookHighlight,
    resetAll,
  }
}

export type WorkbenchChapterFindFlow = ReturnType<typeof createWorkbenchChapterFindFlow>
