import { ref } from 'vue'
import { workbenchApi } from '@/api/workbench'
import type { WorkbenchRuntimeState } from '@/stores/helpers/workbenchState'
import type { ReadingPosition } from '@/types/workbench'

const SAVE_DEBOUNCE_MS = 800

/**
 * 管理单本受管书籍的续读位置恢复与防抖落盘：
 * - 打开书籍时提供不带高亮底色的静默定位通道（restoreLine / restoreSeq）；
 * - 滚动采样经 800ms 防抖静默写盘，在切书、关书、离开路由或窗口隐藏时立即 flush；
 * - 加载或恢复定位期间屏蔽采样上报，避免瞬态第 0 行覆盖既有续读锚点。
 */
export function createWorkbenchReadingFlow(state: WorkbenchRuntimeState) {
  const restoreLine = ref<number | null>(null)
  const restoreSeq = ref(0)
  const pendingRestoreChapterId = ref<string | null>(null)

  let pendingSave: { bookId: string; chapterId: string; line: number } | null = null
  let lastSavedKey = ''
  let debounceTimer: ReturnType<typeof setTimeout> | null = null
  const sessionLines = new Map<string, number>()

  const clearTimer = () => {
    if (debounceTimer) {
      clearTimeout(debounceTimer)
      debounceTimer = null
    }
  }

  const buildSaveKey = (bookId: string, chapterId: string, line: number) =>
    `${bookId}:${chapterId}:${line}`

  const commitPending = async (): Promise<void> => {
    clearTimer()
    const payload = pendingSave
    if (!payload) return
    pendingSave = null
    const key = buildSaveKey(payload.bookId, payload.chapterId, payload.line)
    if (key === lastSavedKey) return
    lastSavedKey = key
    try {
      await workbenchApi.saveReadingPosition(payload.bookId, payload.chapterId, payload.line)
    } catch {
      // 续读位置属非关键断点，并发删书或瞬态 I/O 失败时静默降级，不打断用户心流。
      if (lastSavedKey === key) lastSavedKey = ''
    }
  }

  const scheduleSave = (bookId: string, chapterId: string, line: number) => {
    const safeLine = Math.max(0, Math.trunc(line))
    const key = buildSaveKey(bookId, chapterId, safeLine)
    if (key === lastSavedKey) {
      pendingSave = null
      clearTimer()
      return
    }
    pendingSave = { bookId, chapterId, line: safeLine }
    clearTimer()
    debounceTimer = setTimeout(() => {
      debounceTimer = null
      void commitPending()
    }, SAVE_DEBOUNCE_MS)
  }

  const prepareRestore = (bookId: string, pos: ReadingPosition) => {
    clearTimer()
    pendingSave = null
    const safeLine = Math.max(0, Math.trunc(pos.line))
    sessionLines.set(pos.chapterId, safeLine)
    lastSavedKey = buildSaveKey(bookId, pos.chapterId, safeLine)
    pendingRestoreChapterId.value = pos.chapterId
    restoreLine.value = safeLine
    restoreSeq.value += 1
  }

  const markRestoreApplied = () => {
    pendingRestoreChapterId.value = null
    restoreLine.value = null
  }

  const getSessionLine = (chapterId: string): number => sessionLines.get(chapterId) ?? 0

  const requestLocalRestore = (chapterId: string, line: number) => {
    const safeLine = Math.max(0, Math.trunc(line))
    if (safeLine <= 0) return
    pendingRestoreChapterId.value = chapterId
    restoreLine.value = safeLine
    restoreSeq.value += 1
  }

  const onChapterChanged = (chapterId: string, initialLine = 0) => {
    pendingRestoreChapterId.value = null
    restoreLine.value = null
    const safeLine = Math.max(0, Math.trunc(initialLine))
    sessionLines.set(chapterId, safeLine)
    const bookId = state.bookState.value?.book.id
    if (!bookId || !chapterId) return
    scheduleSave(bookId, chapterId, safeLine)
  }

  const reportVisibleLine = (line: number) => {
    const bookId = state.bookState.value?.book.id
    const chapterId = state.selectedChapterId.value
    if (!bookId || !chapterId || state.isOpening.value) return
    if (pendingRestoreChapterId.value !== null) return
    const safeLine = Math.max(0, Math.trunc(line))
    sessionLines.set(chapterId, safeLine)
    scheduleSave(bookId, chapterId, safeLine)
  }

  const flush = async (): Promise<void> => {
    await commitPending()
  }

  const clear = () => {
    clearTimer()
    pendingSave = null
    lastSavedKey = ''
    sessionLines.clear()
    pendingRestoreChapterId.value = null
    restoreLine.value = null
  }

  return {
    restoreLine,
    restoreSeq,
    prepareRestore,
    markRestoreApplied,
    getSessionLine,
    requestLocalRestore,
    onChapterChanged,
    reportVisibleLine,
    flush,
    clear,
  }
}

export type WorkbenchReadingFlow = ReturnType<typeof createWorkbenchReadingFlow>
