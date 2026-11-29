import { computed, ref, type Ref } from 'vue'
import { workbenchApi } from '@/api/workbench'
import { readUserError } from '@/domain/error'
import { createDefaultRecipe } from '@/domain/workbench'
import type { PresetItem } from '@/types/preset'
import type { Recipe } from '@/types/recipe'
import type { Settings } from '@/types/settings'
import type {
  OutlineNode,
  OutputPreviewResult,
  PreviewViewMode,
  ReadWindowResult,
  SessionSnapshot,
} from '@/types/workbench'
import { deepClone } from '@/utils/clone'

const PREVIEW_WINDOW_LINES = 400
const PREVIEW_WINDOW_BYTES = 256 * 1024
const MAX_ACCUMULATED_LINES = 4000
const MAX_PREVIEW_CACHE_ENTRIES = 24
const OUTPUT_PREVIEW_BYTES = 128 * 1024

export interface OutputPreviewTarget {
  fileIndex: number
  isToc: boolean
}

export function buildRecipeFromPreset(settings: Settings, preset: PresetItem | undefined): Recipe {
  const base = createDefaultRecipe({
    defaultOutput: settings.defaultOutput,
    conflict: settings.conflict,
  })
  if (!preset || preset.kind !== 'recipe') return base
  return {
    version: 1,
    recognition: preset.recognition ? deepClone(preset.recognition) : base.recognition,
    clean: preset.clean ? deepClone(preset.clean) : base.clean,
    filter: preset.filter ? deepClone(preset.filter) : null,
    split: preset.split ? deepClone(preset.split) : base.split,
    output: preset.output
      ? {
          ...base.output,
          ...deepClone(preset.output),
          location: {
            ...base.output.location,
            ...preset.output.location,
          },
        }
      : base.output,
  }
}

export function createNodePreviewFlow(
  snapshot: Ref<SessionSnapshot | null>,
  onError: (err: unknown) => void,
) {
  const previewMode = ref<PreviewViewMode>('source')
  const diffMode = computed({
    get: () => previewMode.value === 'diff',
    set: (next: boolean) => {
      previewMode.value = next ? 'diff' : 'source'
    },
  })

  const previewNodeId = ref<string | null>(null)
  const previewLines = ref<string[]>([])
  const previewStartLine = ref(0)
  const previewEndLine = ref(-1)
  const previewTotalLines = ref(0)
  const previewHasPrev = ref(false)
  const previewTruncated = ref(false)
  const previewNextLine = ref(-1)
  const previewLoading = ref(false)
  const previewLoadingMore = ref(false)

  const activeOutputTarget = ref<OutputPreviewTarget | null>(null)
  const outputPreview = ref<OutputPreviewResult | null>(null)
  const outputPreviewLoading = ref(false)

  let previewSeq = 0
  let outputSeq = 0
  let pendingPreviewKey: string | null = null
  const windowCache = new Map<string, ReadWindowResult>()

  const buildWindowCacheKey = (
    snap: SessionSnapshot,
    node: OutlineNode,
    fromLine: number,
  ): string =>
    `${snap.id}:${snap.source.encoding.charset}:${node.id}:${node.range.startLine}:${node.range.endLine}:${fromLine}`

  const readCachedWindow = (key: string): ReadWindowResult | null => {
    const hit = windowCache.get(key)
    if (!hit) return null
    windowCache.delete(key)
    windowCache.set(key, hit)
    return hit
  }

  const writeCachedWindow = (key: string, value: ReadWindowResult) => {
    windowCache.delete(key)
    if (windowCache.size >= MAX_PREVIEW_CACHE_ENTRIES) {
      const oldestKey = windowCache.keys().next().value
      if (oldestKey !== undefined) windowCache.delete(oldestKey)
    }
    windowCache.set(key, value)
  }

  const splitWindowText = (text: string, startLine: number, endLine: number): string[] => {
    if (endLine < startLine) return []
    return text.split('\n')
  }

  const applyWindowResult = (nodeId: string, res: ReadWindowResult) => {
    previewNodeId.value = nodeId
    previewStartLine.value = res.startLine
    previewEndLine.value = res.endLine
    previewTotalLines.value = res.totalLines
    previewLines.value = splitWindowText(res.text, res.startLine, res.endLine)
    previewHasPrev.value = res.hasPrev
    previewTruncated.value = res.truncated
    previewNextLine.value = res.nextLine
  }

  const resetWindowState = () => {
    previewNodeId.value = null
    previewLines.value = []
    previewStartLine.value = 0
    previewEndLine.value = -1
    previewTotalLines.value = 0
    previewHasPrev.value = false
    previewTruncated.value = false
    previewNextLine.value = -1
  }

  const cancelInFlightPreview = () => {
    previewSeq += 1
    pendingPreviewKey = null
    previewLoading.value = false
    previewLoadingMore.value = false
  }

  const clearPreview = () => {
    previewSeq += 1
    outputSeq += 1
    pendingPreviewKey = null
    windowCache.clear()
    previewMode.value = 'source'
    resetWindowState()
    previewLoading.value = false
    previewLoadingMore.value = false
    activeOutputTarget.value = null
    outputPreview.value = null
    outputPreviewLoading.value = false
  }

  const loadNodePreview = async (
    nodeId: string,
    options: { targetLine?: number | null; force?: boolean } = {},
  ): Promise<void> => {
    const snap = snapshot.value
    if (!snap) return
    const node = snap.outline.nodes.find((n) => n.id === nodeId)
    if (!node) {
      cancelInFlightPreview()
      resetWindowState()
      return
    }

    const targetLine = options.targetLine ?? null
    const force = Boolean(options.force)
    const isAlreadyLoaded =
      !force && previewNodeId.value === nodeId && previewLines.value.length > 0
    if (isAlreadyLoaded) {
      const targetInCurrentWindow =
        targetLine !== null &&
        targetLine >= previewStartLine.value &&
        targetLine <= previewEndLine.value
      const alreadyAtChapterStart = targetLine === null && !previewHasPrev.value
      if (targetInCurrentWindow || alreadyAtChapterStart) {
        cancelInFlightPreview()
        return
      }
    }

    let fromLine = node.range.startLine
    if (
      targetLine !== null &&
      targetLine >= node.range.startLine &&
      targetLine <= node.range.endLine
    ) {
      fromLine = Math.max(node.range.startLine, targetLine - 60)
    }

    const cacheKey = buildWindowCacheKey(snap, node, fromLine)
    if (force) {
      windowCache.clear()
    } else {
      const cached = readCachedWindow(cacheKey)
      if (cached) {
        cancelInFlightPreview()
        applyWindowResult(nodeId, cached)
        return
      }
      if (previewLoading.value && pendingPreviewKey === cacheKey) {
        return
      }
    }

    const reqId = ++previewSeq
    pendingPreviewKey = cacheKey
    previewLoadingMore.value = false
    previewLoading.value = true
    try {
      const res = await workbenchApi.readWindow(
        snap.id,
        node.range,
        fromLine,
        PREVIEW_WINDOW_LINES,
        PREVIEW_WINDOW_BYTES,
      )
      if (reqId !== previewSeq || snapshot.value?.id !== snap.id) return
      writeCachedWindow(cacheKey, res)
      applyWindowResult(nodeId, res)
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
    const snap = snapshot.value
    const nodeId = previewNodeId.value
    if (!snap || !nodeId || !previewTruncated.value || previewNextLine.value < 0) return
    const node = snap.outline.nodes.find((n) => n.id === nodeId)
    if (!node) return

    const reqId = ++previewSeq
    pendingPreviewKey = null
    previewLoading.value = false
    previewLoadingMore.value = true
    try {
      const res = await workbenchApi.readWindow(
        snap.id,
        node.range,
        previewNextLine.value,
        PREVIEW_WINDOW_LINES,
        PREVIEW_WINDOW_BYTES,
      )
      if (reqId !== previewSeq || snapshot.value?.id !== snap.id) return
      const nextChunk = splitWindowText(res.text, res.startLine, res.endLine)
      if (
        res.startLine === previewEndLine.value + 1 &&
        previewLines.value.length + nextChunk.length <= MAX_ACCUMULATED_LINES
      ) {
        previewLines.value = [...previewLines.value, ...nextChunk]
        previewEndLine.value = res.endLine
      } else {
        previewStartLine.value = res.startLine
        previewEndLine.value = res.endLine
        previewLines.value = nextChunk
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
    const snap = snapshot.value
    const nodeId = previewNodeId.value
    if (!snap || !nodeId || !previewHasPrev.value) return
    const node = snap.outline.nodes.find((n) => n.id === nodeId)
    if (!node) return

    const prevFrom = Math.max(node.range.startLine, previewStartLine.value - PREVIEW_WINDOW_LINES)
    const count = Math.max(1, previewStartLine.value - prevFrom)
    const reqId = ++previewSeq
    pendingPreviewKey = null
    previewLoading.value = false
    previewLoadingMore.value = true
    try {
      const res = await workbenchApi.readWindow(
        snap.id,
        node.range,
        prevFrom,
        count,
        PREVIEW_WINDOW_BYTES,
      )
      if (reqId !== previewSeq || snapshot.value?.id !== snap.id) return
      const prevChunk = splitWindowText(res.text, res.startLine, res.endLine)
      if (
        res.endLine + 1 === previewStartLine.value &&
        prevChunk.length + previewLines.value.length <= MAX_ACCUMULATED_LINES
      ) {
        previewStartLine.value = res.startLine
        previewLines.value = [...prevChunk, ...previewLines.value]
      } else {
        previewStartLine.value = res.startLine
        previewEndLine.value = res.endLine
        previewLines.value = prevChunk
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
    snap: SessionSnapshot,
    requested?: OutputPreviewTarget | null,
  ): OutputPreviewTarget | null => {
    const files = snap.plan?.files ?? []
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
    const snap = snapshot.value
    if (!snap) return
    const target = resolveOutputTarget(snap, requested)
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
        snap.id,
        recipe,
        target.fileIndex,
        target.isToc,
        OUTPUT_PREVIEW_BYTES,
      )
      if (reqId !== outputSeq || snapshot.value?.id !== snap.id) return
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

  return {
    previewMode,
    diffMode,
    previewNodeId,
    previewLines,
    previewStartLine,
    previewEndLine,
    previewTotalLines,
    previewHasPrev,
    previewTruncated,
    previewNextLine,
    previewLoading,
    previewLoadingMore,
    activeOutputTarget,
    outputPreview,
    outputPreviewLoading,
    clearPreview,
    loadNodePreview,
    loadMorePreview,
    loadPrevPreview,
    loadOutputPreview,
  }
}
