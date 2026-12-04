import { nextTick, onScopeDispose, ref, watch, type Ref } from 'vue'
import { useEventListener, useResizeObserver } from '@vueuse/core'
import {
  estimateSourceLineHeight,
  type ReadingLayoutMetrics,
} from '@/components/workbench/lineGutter'
import { useMeasuredVirtualizer } from '@/composables/useMeasuredVirtualizer'

const AUTO_LOAD_BOTTOM_THRESHOLD_PX = 480
const AUTO_LOAD_REMAINING_LINES = 40

export interface SourceViewerVirtualOptions {
  scrollRef: Ref<HTMLElement | null>
  getChapterId: () => string
  getLines: () => readonly string[]
  getStartLine: () => number
  getTotalLines: () => number
  getMonoFont: () => boolean
  getGutterWidthClass: () => string
  getReadingMetrics: () => ReadingLayoutMetrics
  getTypographyKey: () => string
  getLoading: () => boolean
  getHighlightLine: () => number | null
  getHighlightSeq: () => number
  getRestoreLine: () => number | null
  getRestoreSeq: () => number
  canAutoLoad: () => boolean
  onContextInvalidate: () => void
  onLoadMore: () => void
  onVisibleLineChange?: (actualLine: number) => void
  onRestoreApplied?: () => void
}

/**
 * 统一编排正文虚拟列表测量、切章归零、高亮定位、静默续读恢复、
 * 排版与容器宽度变更（如钉住翼栏/缩放窗口）时的视口首行锚定、章节进度采样与自动续载。
 */
export function useSourceViewerVirtual(options: SourceViewerVirtualOptions) {
  const { virtualizer, measureRow, remeasure } = useMeasuredVirtualizer({
    scrollRef: options.scrollRef,
    count: () => options.getLines().length,
    getItemKey: (index) => `${options.getChapterId()}:${options.getStartLine() + index}`,
    estimateSize: (index) =>
      estimateSourceLineHeight(options.getLines()[index] ?? '', {
        monoFont: options.getMonoFont(),
        isTitle: false,
        containerWidth: options.scrollRef.value?.clientWidth,
        reading: options.getReadingMetrics(),
      }),
    overscan: 20,
    // 宽度变化交由下方带首行锚定的 ResizeObserver 接管，避免钉住左右翼或拖窗口时正文跳飞。
    remeasureOnWidthChange: false,
  })

  const scrollProgress = ref(0)
  let pendingSampleRaf = 0
  let suppressSampleUntil = 0
  let lastConsumedRestoreSeq = 0
  let lastObservedWidth = 0

  const cancelPendingSample = () => {
    if (pendingSampleRaf && typeof cancelAnimationFrame === 'function') {
      cancelAnimationFrame(pendingSampleRaf)
    }
    pendingSampleRaf = 0
  }

  onScopeDispose(cancelPendingSample)

  const getLastVisibleIndex = () => {
    const items = virtualizer.value.getVirtualItems()
    return items.length > 0 ? items[items.length - 1]!.index : -1
  }

  const readTopVisibleAnchor = (): { index: number; offsetRatio: number } | null => {
    const el = options.scrollRef.value
    if (!el) return null
    const items = virtualizer.value.getVirtualItems()
    if (items.length === 0) return null
    const scrollTop = el.scrollTop
    const first = items.find((item) => item.end > scrollTop + 2) ?? items[0]!
    const ratio =
      first.size > 0 ? Math.max(0, Math.min(0.95, (scrollTop - first.start) / first.size)) : 0
    return { index: first.index, offsetRatio: ratio }
  }

  const updateScrollProgress = () => {
    const el = options.scrollRef.value
    if (!el || options.getLines().length === 0) {
      scrollProgress.value = 0
      return
    }
    const totalLines = options.getTotalLines()
    const windowLines = options.getLines().length
    // 窗口覆盖整章时按像素滚动比精确计算；超长章分段窗口按行号比例估算。
    if (options.getStartLine() === 0 && windowLines >= totalLines) {
      const scrollable = el.scrollHeight - el.clientHeight
      scrollProgress.value =
        scrollable <= 4 ? 1 : Math.max(0, Math.min(1, el.scrollTop / scrollable))
      return
    }
    const lastIdx = getLastVisibleIndex()
    if (lastIdx < 0 || totalLines <= 0) {
      scrollProgress.value = 0
      return
    }
    const reachedLine = options.getStartLine() + lastIdx + 1
    scrollProgress.value = Math.max(0, Math.min(1, reachedLine / totalLines))
  }

  const remeasurePreservingAnchor = (preserveAnchor: boolean) => {
    const el = options.scrollRef.value
    const anchor = preserveAnchor && el && el.scrollTop > 8 ? readTopVisibleAnchor() : null
    remeasure()
    if (anchor && el && anchor.index < options.getLines().length) {
      suppressSampleUntil = Date.now() + 220
      void nextTick(() => {
        virtualizer.value.scrollToIndex(anchor.index, { align: 'start' })
        if (anchor.offsetRatio > 0.02 && options.scrollRef.value) {
          const item = virtualizer.value
            .getVirtualItems()
            .find((entry) => entry.index === anchor.index)
          if (item && item.size > 0) {
            options.scrollRef.value.scrollTop = Math.max(
              0,
              item.start + Math.round(item.size * anchor.offsetRatio),
            )
          }
        }
        updateScrollProgress()
      })
    } else {
      void nextTick(updateScrollProgress)
    }
  }

  useResizeObserver(options.scrollRef, (entries) => {
    const width = Math.round(entries[0]?.contentRect.width ?? 0)
    if (width <= 0) return
    if (lastObservedWidth > 0 && width !== lastObservedWidth) {
      remeasurePreservingAnchor(true)
    }
    lastObservedWidth = width
  })

  const reportCurrentTopLine = () => {
    updateScrollProgress()
    if (!options.onVisibleLineChange || options.getLoading()) return
    if (Date.now() < suppressSampleUntil) return
    if (options.getRestoreLine() !== null && options.getRestoreSeq() !== lastConsumedRestoreSeq) {
      return
    }
    const el = options.scrollRef.value
    if (!el || options.getLines().length === 0) return
    if (options.getStartLine() === 0 && el.scrollTop <= 8) {
      options.onVisibleLineChange(0)
      return
    }
    const anchor = readTopVisibleAnchor()
    if (!anchor) return
    options.onVisibleLineChange(options.getStartLine() + anchor.index)
  }

  const scheduleVisibleLineSample = () => {
    if (pendingSampleRaf) return
    if (typeof requestAnimationFrame !== 'function') {
      reportCurrentTopLine()
      return
    }
    pendingSampleRaf = requestAnimationFrame(() => {
      pendingSampleRaf = 0
      reportCurrentTopLine()
    })
  }

  const maybeAutoLoadMore = () => {
    if (!options.canAutoLoad()) return
    const el = options.scrollRef.value
    if (!el) return

    const linesLen = options.getLines().length
    const lastIdx = getLastVisibleIndex()
    const nearByIndex =
      el.scrollTop > 0 &&
      lastIdx >= 0 &&
      linesLen > 0 &&
      lastIdx >= linesLen - AUTO_LOAD_REMAINING_LINES
    const distToBottom = el.scrollHeight - el.scrollTop - el.clientHeight
    const nearByScroll =
      el.clientHeight > 0 && el.scrollHeight > 0 && distToBottom <= AUTO_LOAD_BOTTOM_THRESHOLD_PX
    if (nearByIndex || nearByScroll) {
      options.onLoadMore()
    }
  }

  const handleScroll = () => {
    maybeAutoLoadMore()
    scheduleVisibleLineSample()
  }

  useEventListener(options.scrollRef, 'scroll', handleScroll, { passive: true })

  watch(
    () => [options.canAutoLoad(), getLastVisibleIndex(), options.getLines().length] as const,
    ([can]) => {
      updateScrollProgress()
      if (can) maybeAutoLoadMore()
    },
    { flush: 'post' },
  )

  watch(
    () => [options.getChapterId(), options.getStartLine(), options.getLoading()] as const,
    ([nextId, nextStart, nextLoading], [prevId, prevStart]) => {
      if (nextLoading || nextId !== prevId || nextStart !== prevStart) {
        options.onContextInvalidate()
      }
      if (nextId === prevId && nextStart === prevStart) return
      const hasPendingRestore =
        options.getRestoreLine() !== null && options.getRestoreSeq() !== lastConsumedRestoreSeq
      if (options.getHighlightLine() === null && !hasPendingRestore) {
        suppressSampleUntil = Date.now() + 120
        if (options.scrollRef.value) options.scrollRef.value.scrollTop = 0
        virtualizer.value.scrollToOffset(0)
        void nextTick(updateScrollProgress)
      }
    },
  )

  watch(
    () =>
      [
        options.getLines(),
        options.getMonoFont(),
        options.getGutterWidthClass(),
        options.getTypographyKey(),
      ] as const,
    ([nextLines, nextMono, nextGutter, nextTypo], [prevLines, prevMono, prevGutter, prevTypo]) => {
      const typographyChanged = prevTypo !== undefined && nextTypo !== prevTypo
      const modeChanged = prevMono !== undefined && nextMono !== prevMono
      const gutterChanged = prevGutter !== undefined && nextGutter !== prevGutter
      const contentShrankOrShifted = Boolean(
        prevLines &&
        nextLines !== prevLines &&
        (nextLines.length < prevLines.length || nextLines[0] !== prevLines[0]),
      )

      if (!typographyChanged && !modeChanged && !gutterChanged && !contentShrankOrShifted) return
      remeasurePreservingAnchor(typographyChanged || modeChanged)
    },
    { flush: 'post' },
  )

  watch(
    () =>
      [
        options.getHighlightLine(),
        options.getHighlightSeq(),
        options.getLoading(),
        options.getStartLine(),
        options.getLines().length,
      ] as const,
    ([line, , loading, startLine, linesLen]) => {
      if (line === null || loading || !options.scrollRef.value) return
      suppressSampleUntil = Date.now() + 180
      if (line < 0) {
        options.scrollRef.value.scrollTop = 0
        virtualizer.value.scrollToOffset(0)
        void nextTick(updateScrollProgress)
        return
      }
      const relIdx = line - startLine
      if (relIdx >= 0 && relIdx < linesLen) {
        virtualizer.value.scrollToIndex(relIdx, { align: 'center' })
        void nextTick(updateScrollProgress)
      }
    },
    { flush: 'post' },
  )

  watch(
    () =>
      [
        options.getRestoreLine(),
        options.getRestoreSeq(),
        options.getLoading(),
        options.getStartLine(),
        options.getLines().length,
      ] as const,
    ([line, seq, loading, startLine, linesLen]) => {
      if (line === null || seq === 0 || seq === lastConsumedRestoreSeq) return
      if (loading || !options.scrollRef.value) return
      if (line <= 0 && startLine === 0) {
        lastConsumedRestoreSeq = seq
        suppressSampleUntil = Date.now() + 180
        options.scrollRef.value.scrollTop = 0
        virtualizer.value.scrollToOffset(0)
        void nextTick(updateScrollProgress)
        options.onRestoreApplied?.()
        return
      }
      const relIdx = line - startLine
      if (relIdx >= 0 && relIdx < linesLen) {
        lastConsumedRestoreSeq = seq
        suppressSampleUntil = Date.now() + 240
        virtualizer.value.scrollToIndex(relIdx, { align: 'start' })
        void nextTick(updateScrollProgress)
        options.onRestoreApplied?.()
      }
    },
    { flush: 'post' },
  )

  return { virtualizer, measureRow, scrollProgress }
}
