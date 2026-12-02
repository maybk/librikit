import { ref } from 'vue'
import { workbenchApi } from '@/api/workbench'
import { createWorkbenchPlanFlow } from '@/stores/helpers/workbenchPlan'
import type { WorkbenchRuntimeState } from '@/stores/helpers/workbenchState'
import type { ChapterEntry, ChapterWindow, PreviewViewMode } from '@/types/workbench'

const PREVIEW_WINDOW_LINES = 400
const PREVIEW_WINDOW_BYTES = 256 * 1024
const MAX_ACCUMULATED_LINES = 4000
const MAX_PREVIEW_CACHE_ENTRIES = 24

export function createChapterPreviewFlow(
  state: WorkbenchRuntimeState,
  onError: (err: unknown) => void,
  isCleanStepActive: () => boolean = () => false,
) {
  const previewMode = ref<PreviewViewMode>('source')

  const previewChapterId = ref<string | null>(null)
  const previewLines = ref<string[]>([])
  const previewStartLine = ref(0)
  const previewEndLine = ref(-1)
  const previewTotalLines = ref(0)
  const previewHasPrev = ref(false)
  const previewTruncated = ref(false)
  const previewNextLine = ref(0)
  const previewLoading = ref(false)
  const previewLoadingMore = ref(false)

  const planFlow = createWorkbenchPlanFlow(state, previewMode, onError, isCleanStepActive)

  let previewSeq = 0
  let pendingPreviewKey: string | null = null
  const windowCache = new Map<string, ChapterWindow>()

  const buildCacheKey = (bookId: string, ch: ChapterEntry, fromLine: number): string =>
    `${bookId}:${ch.id}:${ch.contentSha256}:${fromLine}`

  const readCache = (key: string): ChapterWindow | null => {
    const hit = windowCache.get(key)
    if (!hit) return null
    windowCache.delete(key)
    windowCache.set(key, hit)
    return hit
  }

  const writeCache = (key: string, value: ChapterWindow) => {
    windowCache.delete(key)
    if (windowCache.size >= MAX_PREVIEW_CACHE_ENTRIES) {
      const oldest = windowCache.keys().next().value
      if (oldest !== undefined) windowCache.delete(oldest)
    }
    windowCache.set(key, value)
  }

  const applyWindow = (chapterId: string, res: ChapterWindow) => {
    previewChapterId.value = chapterId
    previewStartLine.value = res.startLine
    previewEndLine.value = res.endLine
    previewTotalLines.value = res.totalLines
    previewLines.value = [...res.lines]
    previewHasPrev.value = res.hasPrev
    previewTruncated.value = res.truncated
    previewNextLine.value = res.nextLine
  }

  const resetWindow = () => {
    previewChapterId.value = null
    previewLines.value = []
    previewStartLine.value = 0
    previewEndLine.value = -1
    previewTotalLines.value = 0
    previewHasPrev.value = false
    previewTruncated.value = false
    previewNextLine.value = 0
  }

  const cancelInFlight = () => {
    previewSeq += 1
    pendingPreviewKey = null
    previewLoading.value = false
    previewLoadingMore.value = false
  }

  const invalidateCache = () => {
    windowCache.clear()
  }

  const clearPreview = () => {
    previewSeq += 1
    pendingPreviewKey = null
    windowCache.clear()
    previewMode.value = 'source'
    resetWindow()
    previewLoading.value = false
    previewLoadingMore.value = false
    planFlow.clearPlanState()
  }

  const loadChapterPreview = async (
    chapterId: string,
    options: { targetLine?: number | null; force?: boolean } = {},
  ): Promise<void> => {
    const current = state.bookState.value
    if (!current) return
    const ch = current.outline.chapters.find((c) => c.id === chapterId)
    if (!ch) {
      cancelInFlight()
      resetWindow()
      return
    }

    const rawTargetLine = options.targetLine ?? null
    const targetLine =
      rawTargetLine !== null
        ? Math.max(0, Math.min(rawTargetLine, Math.max(0, ch.lines - 1)))
        : null
    const force = Boolean(options.force)
    const alreadyLoaded =
      !force && previewChapterId.value === chapterId && previewTotalLines.value === ch.lines
    if (alreadyLoaded) {
      const inWindow =
        targetLine !== null &&
        targetLine >= previewStartLine.value &&
        targetLine <= previewEndLine.value
      const atStart = targetLine === null && !previewHasPrev.value
      if (inWindow || atStart) {
        cancelInFlight()
        return
      }
    }

    const fromLine = targetLine !== null && targetLine > 0 ? Math.max(0, targetLine - 60) : 0
    const cacheKey = buildCacheKey(current.book.id, ch, fromLine)
    if (force) {
      windowCache.delete(cacheKey)
    } else {
      const hit = readCache(cacheKey)
      if (hit) {
        cancelInFlight()
        applyWindow(chapterId, hit)
        return
      }
      if (previewLoading.value && pendingPreviewKey === cacheKey) return
    }

    const reqId = ++previewSeq
    pendingPreviewKey = cacheKey
    previewLoadingMore.value = false
    previewLoading.value = true
    try {
      const res = await workbenchApi.readChapterWindow(
        current.book.id,
        chapterId,
        fromLine,
        PREVIEW_WINDOW_LINES,
        PREVIEW_WINDOW_BYTES,
      )
      if (reqId !== previewSeq || !state.isCurrent(current.book.id)) return
      writeCache(cacheKey, res)
      applyWindow(chapterId, res)
    } catch (err) {
      if (reqId === previewSeq) onError(err)
    } finally {
      if (reqId === previewSeq) {
        pendingPreviewKey = null
        previewLoading.value = false
      }
    }
  }

  const loadMorePreview = async (): Promise<void> => {
    const current = state.bookState.value
    const chapterId = previewChapterId.value
    if (!current || !chapterId || !previewTruncated.value || previewNextLine.value <= 0) return

    const reqId = ++previewSeq
    pendingPreviewKey = null
    previewLoading.value = false
    previewLoadingMore.value = true
    try {
      const res = await workbenchApi.readChapterWindow(
        current.book.id,
        chapterId,
        previewNextLine.value,
        PREVIEW_WINDOW_LINES,
        PREVIEW_WINDOW_BYTES,
      )
      if (reqId !== previewSeq || !state.isCurrent(current.book.id)) return
      if (
        res.startLine === previewEndLine.value + 1 &&
        previewLines.value.length + res.lines.length <= MAX_ACCUMULATED_LINES
      ) {
        previewLines.value = [...previewLines.value, ...res.lines]
        previewEndLine.value = res.endLine
      } else {
        previewStartLine.value = res.startLine
        previewEndLine.value = res.endLine
        previewLines.value = [...res.lines]
        previewHasPrev.value = res.hasPrev
      }
      previewTotalLines.value = res.totalLines
      previewTruncated.value = res.truncated
      previewNextLine.value = res.nextLine
    } catch (err) {
      if (reqId === previewSeq) onError(err)
    } finally {
      if (reqId === previewSeq) previewLoadingMore.value = false
    }
  }

  const loadPrevPreview = async (): Promise<void> => {
    const current = state.bookState.value
    const chapterId = previewChapterId.value
    if (!current || !chapterId || !previewHasPrev.value) return

    const prevFrom = Math.max(0, previewStartLine.value - PREVIEW_WINDOW_LINES)
    const count = Math.max(1, previewStartLine.value - prevFrom)
    const reqId = ++previewSeq
    pendingPreviewKey = null
    previewLoading.value = false
    previewLoadingMore.value = true
    try {
      const res = await workbenchApi.readChapterWindow(
        current.book.id,
        chapterId,
        prevFrom,
        count,
        PREVIEW_WINDOW_BYTES,
      )
      if (reqId !== previewSeq || !state.isCurrent(current.book.id)) return
      if (
        res.endLine + 1 === previewStartLine.value &&
        res.lines.length + previewLines.value.length <= MAX_ACCUMULATED_LINES
      ) {
        previewStartLine.value = res.startLine
        previewLines.value = [...res.lines, ...previewLines.value]
      } else {
        previewStartLine.value = res.startLine
        previewEndLine.value = res.endLine
        previewLines.value = [...res.lines]
        previewTruncated.value = res.truncated
        previewNextLine.value = res.nextLine
      }
      previewTotalLines.value = res.totalLines
      previewHasPrev.value = res.hasPrev
    } catch (err) {
      if (reqId === previewSeq) onError(err)
    } finally {
      if (reqId === previewSeq) previewLoadingMore.value = false
    }
  }

  return {
    previewMode,
    previewChapterId,
    previewLines,
    previewStartLine,
    previewEndLine,
    previewTotalLines,
    previewHasPrev,
    previewTruncated,
    previewLoading,
    previewLoadingMore,
    activeOutputTarget: planFlow.activeOutputTarget,
    outputPreview: planFlow.outputPreview,
    outputPreviewLoading: planFlow.outputPreviewLoading,
    invalidateCache,
    clearPreview,
    loadChapterPreview,
    loadMorePreview,
    loadPrevPreview,
    loadOutputPreview: planFlow.loadOutputPreview,
    recomputePlan: planFlow.recomputePlan,
    previewClean: planFlow.previewClean,
    acceptCleanReport: planFlow.acceptCleanReport,
    markCleanStale: planFlow.markCleanStale,
    ensureCleanPreview: planFlow.ensureCleanPreview,
  }
}

export type ChapterPreviewFlow = ReturnType<typeof createChapterPreviewFlow>
