import { computed, onScopeDispose, ref, shallowRef, watch } from 'vue'
import { workbenchApi } from '@/api/workbench'
import { readUserError } from '@/domain/error'
import {
  buildTextHighlightSpec,
  createLiteralSearchMatcher,
  findLiteralMatchesInChapter,
  groupHighlightSpansByLine,
} from '@/domain/workbench'
import { errorMessage } from '@/presentation/error'
import type { ChapterPreviewFlow } from '@/stores/helpers/workbenchPreview'
import type { WorkbenchRuntimeState } from '@/stores/helpers/workbenchState'
import type { HighlightSpan, LocalChapterMatch, TextHighlightSpec } from '@/types/search'
import type { ChapterEntry } from '@/types/workbench'

const REMOTE_FIND_DEBOUNCE_MS = 180
const CHAPTER_MAX_MATCHES = 2000

export interface WorkbenchChapterFindCallbacks {
  getSelectedChapter: () => ChapterEntry | null
  isHighlightFocused: () => boolean
  onFocusHighlight: () => void
  onCloseHighlight: () => void
}

/** 管理阅读/原文模式章内查找浮条（常规章字面量零 IPC 匹配，正则与超长截断章统一走 Go RE2 后端）。 */
export function createWorkbenchChapterFindFlow(
  state: WorkbenchRuntimeState,
  preview: ChapterPreviewFlow,
  callbacks: WorkbenchChapterFindCallbacks,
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
    const ch = callbacks.getSelectedChapter()
    if (!ch) return false
    return (
      preview.previewChapterId.value === ch.id &&
      !preview.previewTruncated.value &&
      !preview.previewHasPrev.value
    )
  })

  // 常规完整章的字面量查找在内存瞬时完成；正则查找与超长截断章统一走 Go RE2 后端，保持引擎与错误提示一致。
  const useLocalMatch = computed(() => isCompleteInMemory.value && !regex.value)

  const localResult = computed(() => {
    if (!open.value || !query.value || !useLocalMatch.value) {
      return { matches: [] as LocalChapterMatch[], truncated: false }
    }
    const ch = callbacks.getSelectedChapter()
    if (!ch) return { matches: [] as LocalChapterMatch[], truncated: false }
    const matcher = createLiteralSearchMatcher(query.value, matchCase.value)
    return findLiteralMatchesInChapter(
      ch.title,
      ch.hasTitleLine,
      preview.previewLines.value,
      preview.previewStartLine.value,
      matcher,
      CHAPTER_MAX_MATCHES,
    )
  })

  const clearRemoteState = () => {
    remoteSeq += 1
    loading.value = false
    remoteError.value = ''
    remoteMatches.value = []
    remoteTruncated.value = false
  }

  const executeRemoteFind = async (): Promise<void> => {
    const bookId = state.bookState.value?.book.id
    const ch = callbacks.getSelectedChapter()
    const q = query.value
    if (!open.value || !bookId || !ch || !q || useLocalMatch.value) {
      clearRemoteState()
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
      remoteMatches.value = res.groups.flatMap((g) => g.matches)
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
      if (callbacks.isHighlightFocused()) state.setHighlightLine(null)
    } finally {
      if (reqId === remoteSeq) loading.value = false
    }
  }

  const scheduleRemoteFind = (immediate = false) => {
    clearTimer()
    if (!open.value || !query.value || useLocalMatch.value || immediate) {
      void executeRemoteFind()
      return
    }
    debounceTimer = setTimeout(() => {
      debounceTimer = null
      void executeRemoteFind()
    }, REMOTE_FIND_DEBOUNCE_MS)
  }

  const matches = computed<readonly LocalChapterMatch[]>(() =>
    useLocalMatch.value ? localResult.value.matches : remoteMatches.value,
  )

  const truncated = computed(() =>
    useLocalMatch.value ? localResult.value.truncated : remoteTruncated.value,
  )

  const error = computed(() => (useLocalMatch.value ? '' : remoteError.value))

  const remoteLineSpans = computed<ReadonlyMap<number, readonly HighlightSpan[]>>(() =>
    regex.value ? groupHighlightSpansByLine(remoteMatches.value) : new Map(),
  )

  const focusMatchAt = (index: number) => {
    const list = matches.value
    const ch = callbacks.getSelectedChapter()
    if (!ch || list.length === 0) {
      currentIndex.value = -1
      return
    }
    const normalized = ((index % list.length) + list.length) % list.length
    currentIndex.value = normalized
    const target = list[normalized]!
    callbacks.onFocusHighlight()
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
      clearRemoteState()
      currentIndex.value = -1
      autoFocusOnNextMatches.value = false
      if (open.value && query.value && !useLocalMatch.value) {
        scheduleRemoteFind(false)
      }
    },
  )

  watch(isCompleteInMemory, (complete) => {
    if (!open.value || regex.value || !query.value) return
    scheduleRemoteFind(complete)
  })

  watch(
    () => state.bookState.value?.book.revision,
    (nextRev, prevRev) => {
      if (nextRev === prevRev || !open.value || !query.value || useLocalMatch.value) return
      scheduleRemoteFind(false)
    },
  )

  watch(matches, (list) => {
    if (!open.value || list.length === 0) {
      currentIndex.value = -1
      autoFocusOnNextMatches.value = false
      return
    }
    if (!callbacks.isHighlightFocused()) return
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
    callbacks.onFocusHighlight()
    if (initialQuery !== undefined && initialQuery.trim() !== '') {
      query.value = initialQuery
      currentIndex.value = -1
      autoFocusOnNextMatches.value = true
      if (useLocalMatch.value) {
        if (matches.value.length > 0) {
          autoFocusOnNextMatches.value = false
          focusMatchAt(0)
        }
      } else {
        scheduleRemoteFind(true)
      }
    } else if (!useLocalMatch.value && query.value) {
      autoFocusOnNextMatches.value = currentIndex.value < 0
      scheduleRemoteFind(true)
    } else if (matches.value.length > 0 && currentIndex.value < 0) {
      focusMatchAt(0)
    }
    focusSeq.value += 1
  }

  const closeFind = () => {
    clearTimer()
    clearRemoteState()
    open.value = false
    currentIndex.value = -1
    autoFocusOnNextMatches.value = false
    callbacks.onCloseHighlight()
  }

  const setQuery = (next: string) => {
    query.value = next
    currentIndex.value = -1
    callbacks.onFocusHighlight()
    if (!next) {
      autoFocusOnNextMatches.value = false
      state.setHighlightLine(null)
      scheduleRemoteFind(true)
      return
    }
    autoFocusOnNextMatches.value = true
    scheduleRemoteFind(false)
  }

  const applyOptionChange = () => {
    currentIndex.value = -1
    callbacks.onFocusHighlight()
    autoFocusOnNextMatches.value = Boolean(query.value)
    scheduleRemoteFind(true)
  }

  const setMatchCase = (next: boolean) => {
    matchCase.value = next
    applyOptionChange()
  }

  const setRegex = (next: boolean) => {
    regex.value = next
    applyOptionChange()
  }

  const step = (delta: 1 | -1) => {
    const list = matches.value
    if (list.length === 0) return
    const base = currentIndex.value < 0 ? (delta > 0 ? -1 : 0) : currentIndex.value
    focusMatchAt(base + delta)
  }

  const resetAll = () => {
    clearTimer()
    clearRemoteState()
    open.value = false
    query.value = ''
    matchCase.value = false
    regex.value = false
    currentIndex.value = -1
    autoFocusOnNextMatches.value = false
  }

  const highlight = computed<TextHighlightSpec | null>(() => {
    if (!open.value || !query.value || error.value) return null
    const cur = currentIndex.value >= 0 ? matches.value[currentIndex.value] : null
    return buildTextHighlightSpec({
      regex: regex.value,
      query: query.value,
      matchCase: matchCase.value,
      lineSpans: remoteLineSpans.value,
      activeLine: cur ? (cur.inTitle ? -1 : cur.line) : null,
      activeMatchCol: cur ? cur.matchCol : null,
      activeInTitle: Boolean(cur?.inTitle),
    })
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
    highlight,
    openFind,
    closeFind,
    setQuery,
    setMatchCase,
    setRegex,
    step,
    resetAll,
  }
}

export type WorkbenchChapterFindFlow = ReturnType<typeof createWorkbenchChapterFindFlow>
