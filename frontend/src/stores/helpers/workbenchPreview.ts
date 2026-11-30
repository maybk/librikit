import { ref } from 'vue'
import { workbenchApi } from '@/api/workbench'
import { readUserError } from '@/domain/error'
import type { WorkbenchRuntimeState } from '@/stores/helpers/workbenchState'
import type { Recipe } from '@/types/recipe'
import type {
  ChapterEntry,
  ChapterWindow,
  OutputPreviewResult,
  PreviewViewMode,
} from '@/types/workbench'
import { validateRecipeDraft } from '@/validate/recipe'

const PREVIEW_WINDOW_LINES = 400
const PREVIEW_WINDOW_BYTES = 256 * 1024
const MAX_ACCUMULATED_LINES = 4000
const MAX_PREVIEW_CACHE_ENTRIES = 24
const OUTPUT_PREVIEW_BYTES = 128 * 1024

export interface OutputPreviewTarget {
  fileIndex: number
  isToc: boolean
}

export function createChapterPreviewFlow(
  state: WorkbenchRuntimeState,
  onError: (err: unknown) => void,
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

  const activeOutputTarget = ref<OutputPreviewTarget | null>(null)
  const outputPreview = ref<OutputPreviewResult | null>(null)
  const outputPreviewLoading = ref(false)

  let previewSeq = 0
  let outputSeq = 0
  let planSeq = 0
  let cleanSeq = 0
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
    outputSeq += 1
    planSeq += 1
    cleanSeq += 1
    pendingPreviewKey = null
    windowCache.clear()
    previewMode.value = 'source'
    resetWindow()
    previewLoading.value = false
    previewLoadingMore.value = false
    activeOutputTarget.value = null
    outputPreview.value = null
    outputPreviewLoading.value = false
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

    const targetLine = options.targetLine ?? null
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

  const resolveOutputTarget = (
    requested?: OutputPreviewTarget | null,
  ): OutputPreviewTarget | null => {
    const files = state.plan.value?.files ?? []
    if (files.length === 0) return null
    const candidate = requested ?? activeOutputTarget.value
    if (candidate) {
      const match = files.find(
        (f) => Boolean(f.isToc) === candidate.isToc && f.index === candidate.fileIndex,
      )
      if (match) return { fileIndex: match.index, isToc: Boolean(match.isToc) }
    }
    const first = files[0]!
    return { fileIndex: first.index, isToc: Boolean(first.isToc) }
  }

  const loadOutputPreview = async (
    recipe: Recipe,
    requested?: OutputPreviewTarget | null,
  ): Promise<void> => {
    const current = state.bookState.value
    if (!current) return
    const target = resolveOutputTarget(requested)
    if (!target) {
      outputSeq += 1
      outputPreviewLoading.value = false
      activeOutputTarget.value = null
      outputPreview.value = null
      return
    }
    activeOutputTarget.value = target
    const reqId = ++outputSeq
    outputPreviewLoading.value = true
    try {
      const res = await workbenchApi.previewOutput(
        current.book.id,
        recipe,
        target.fileIndex,
        target.isToc,
        OUTPUT_PREVIEW_BYTES,
      )
      if (reqId !== outputSeq || !state.isCurrent(current.book.id)) return
      outputPreview.value = res
    } catch (err) {
      if (reqId === outputSeq && readUserError(err)?.code !== 'canceled') {
        outputPreview.value = null
        onError(err)
      }
    } finally {
      if (reqId === outputSeq) outputPreviewLoading.value = false
    }
  }

  const recomputePlan = async (): Promise<void> => {
    const bookId = state.bookState.value?.book.id
    if (!bookId || validateRecipeDraft(state.recipe.value)) return
    const req = ++planSeq
    try {
      const res = await workbenchApi.previewPlan(bookId, state.recipe.value)
      if (req !== planSeq || !state.isCurrent(bookId)) return
      state.plan.value = res.plan
      state.planError.value = res.planError || null
      if (previewMode.value === 'output') {
        void loadOutputPreview(state.recipe.value)
      }
    } catch (err) {
      if (req === planSeq && state.isCurrent(bookId) && readUserError(err)?.code !== 'canceled') {
        onError(err)
      }
    }
  }

  const previewClean = async (): Promise<void> => {
    const bookId = state.bookState.value?.book.id
    if (!bookId) return
    const req = ++cleanSeq
    try {
      const report = await workbenchApi.previewClean(bookId, state.recipe.value.clean)
      if (req !== cleanSeq || !state.isCurrent(bookId)) return
      state.cleanReport.value = report
    } catch (err) {
      if (req === cleanSeq && state.isCurrent(bookId) && readUserError(err)?.code !== 'canceled') {
        onError(err)
      }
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
    activeOutputTarget,
    outputPreview,
    outputPreviewLoading,
    invalidateCache,
    clearPreview,
    loadChapterPreview,
    loadMorePreview,
    loadPrevPreview,
    loadOutputPreview,
    recomputePlan,
    previewClean,
  }
}

export type ChapterPreviewFlow = ReturnType<typeof createChapterPreviewFlow>
