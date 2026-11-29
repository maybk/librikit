import {
  computed,
  onBeforeUnmount,
  onMounted,
  ref,
  toValue,
  watch,
  type MaybeRefOrGetter,
  type Ref,
} from 'vue'
import { useDraggable } from 'vue-draggable-plus'

export interface UseSortableListOptions {
  enabled: MaybeRefOrGetter<boolean>
  handle?: string
  animation?: number
  onReorder: (oldIndex: number, newIndex: number) => void
}

function prefersReducedMotion(): boolean {
  return (
    typeof window !== 'undefined' &&
    typeof window.matchMedia === 'function' &&
    window.matchMedia('(prefers-reduced-motion: reduce)').matches
  )
}

/**
 * 零闪烁列表拖拽排序封装：
 * - 使用 forceFallback + fallbackOnBody，确保 macOS WKWebView / Windows WebView2 / Linux WebKitGTK 三端一致无原生拖影闪烁；
 * - DOM 顺序所有权始终归 Vue：落位时同步撤回 Sortable 的临时 DOM 移动，再立即触发同步乐观重排；
 * - 拖拽态挂 `data-sortable-dragging` 抑制误触发悬停，落位通过双帧 rAF 挂 `data-sortable-settling` 冻结过渡，确保完成一次无闪绘制。
 */
export function useSortableList(
  containerRef: Readonly<Ref<HTMLElement | null>>,
  options: UseSortableListOptions,
) {
  const isDragging = ref(false)
  const isSettling = ref(false)
  let settleFrameOuter = 0
  let settleFrameInner = 0

  const cancelSettleFrames = () => {
    if (settleFrameOuter) {
      cancelAnimationFrame(settleFrameOuter)
      settleFrameOuter = 0
    }
    if (settleFrameInner) {
      cancelAnimationFrame(settleFrameInner)
      settleFrameInner = 0
    }
  }

  const markSettling = () => {
    isSettling.value = true
    cancelSettleFrames()
    if (typeof requestAnimationFrame !== 'function') {
      isSettling.value = false
      return
    }
    settleFrameOuter = requestAnimationFrame(() => {
      settleFrameOuter = 0
      settleFrameInner = requestAnimationFrame(() => {
        settleFrameInner = 0
        isSettling.value = false
      })
    })
  }

  const sortable = useDraggable(containerRef, {
    animation: prefersReducedMotion() ? 0 : (options.animation ?? 150),
    disabled: !toValue(options.enabled),
    handle: options.handle ?? '[data-drag-handle]',
    forceFallback: true,
    fallbackOnBody: true,
    fallbackTolerance: 3,
    ghostClass: 'sortable-ghost-item',
    dragClass: 'sortable-drag-item',
    fallbackClass: 'sortable-drag-item',
    onStart() {
      cancelSettleFrames()
      isSettling.value = false
      isDragging.value = true
    },
    onEnd(evt) {
      isDragging.value = false
      markSettling()
      if (
        evt.from &&
        evt.item &&
        typeof evt.oldIndex === 'number' &&
        typeof evt.newIndex === 'number' &&
        evt.oldIndex !== evt.newIndex
      ) {
        const children = [...evt.from.children].filter((child) => child !== evt.item)
        evt.from.insertBefore(evt.item, children[evt.oldIndex] ?? null)
        if (toValue(options.enabled)) {
          options.onReorder(evt.oldIndex, evt.newIndex)
        }
      }
    },
  })

  onMounted(() => {
    sortable.option('disabled', !toValue(options.enabled))
  })

  watch(
    () => toValue(options.enabled),
    (enabled) => {
      sortable.option('disabled', !enabled)
    },
  )

  onBeforeUnmount(() => {
    cancelSettleFrames()
    isDragging.value = false
    isSettling.value = false
  })

  const containerAttrs = computed(() => ({
    'data-sortable-dragging': isDragging.value ? '' : undefined,
    'data-sortable-settling': isSettling.value ? '' : undefined,
  }))

  return {
    isDragging,
    isSettling,
    containerAttrs,
  }
}
