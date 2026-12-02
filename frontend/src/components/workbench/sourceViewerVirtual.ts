import { watch, type Ref } from 'vue'
import { useEventListener } from '@vueuse/core'
import { estimateSourceLineHeight } from '@/components/workbench/lineGutter'
import { useMeasuredVirtualizer } from '@/composables/useMeasuredVirtualizer'

const AUTO_LOAD_BOTTOM_THRESHOLD_PX = 480
const AUTO_LOAD_REMAINING_LINES = 40

export interface SourceViewerVirtualOptions {
  scrollRef: Ref<HTMLElement | null>
  getChapterId: () => string
  getLines: () => readonly string[]
  getStartLine: () => number
  getMonoFont: () => boolean
  getGutterWidthClass: () => string
  getLoading: () => boolean
  getHighlightLine: () => number | null
  getHighlightSeq: () => number
  canAutoLoad: () => boolean
  onContextInvalidate: () => void
  onLoadMore: () => void
}

/**
 * 统一编排正文虚拟列表测量、切章归零、高亮行/标题滚动定位与超大单章滚底自动续载。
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
      }),
    overscan: 20,
  })

  const getLastVisibleIndex = () => {
    const items = virtualizer.value.getVirtualItems()
    return items.length > 0 ? items[items.length - 1]!.index : -1
  }

  const maybeAutoLoadMore = () => {
    if (!options.canAutoLoad()) return
    const el = options.scrollRef.value
    if (!el) return

    const linesLen = options.getLines().length
    const lastIdx = getLastVisibleIndex()
    // 顶部未滚动时绝不靠剩余行数误触发（避免少行大字节首窗瀑布式偷跑续载）；
    // 仅在滚近底部像素阈值（含首屏未填满）或滚动后接近末尾行时自动续载。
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

  useEventListener(options.scrollRef, 'scroll', maybeAutoLoadMore, { passive: true })

  watch(
    () => [options.canAutoLoad(), getLastVisibleIndex(), options.getLines().length] as const,
    ([can]) => {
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
      if (options.getHighlightLine() === null) {
        if (options.scrollRef.value) options.scrollRef.value.scrollTop = 0
        virtualizer.value.scrollToOffset(0)
      }
    },
  )

  watch(
    () => [options.getLines(), options.getMonoFont(), options.getGutterWidthClass()] as const,
    ([nextLines, nextMono, nextGutter], [prevLines, prevMono, prevGutter]) => {
      if (
        nextMono !== prevMono ||
        nextGutter !== prevGutter ||
        (prevLines &&
          nextLines !== prevLines &&
          (nextLines.length < prevLines.length || nextLines[0] !== prevLines[0]))
      ) {
        remeasure()
      }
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
      if (line < 0) {
        options.scrollRef.value.scrollTop = 0
        virtualizer.value.scrollToOffset(0)
        return
      }
      const relIdx = line - startLine
      if (relIdx >= 0 && relIdx < linesLen) {
        virtualizer.value.scrollToIndex(relIdx, { align: 'center' })
      }
    },
    { flush: 'post' },
  )

  return { virtualizer, measureRow }
}
