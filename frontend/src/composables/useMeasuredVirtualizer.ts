import {
  computed,
  onScopeDispose,
  toValue,
  type ComponentPublicInstance,
  type MaybeRefOrGetter,
  type Ref,
} from 'vue'
import { useResizeObserver } from '@vueuse/core'
import { useVirtualizer, type Virtualizer } from '@tanstack/vue-virtual'

export interface UseMeasuredVirtualizerOptions {
  scrollRef: Ref<HTMLElement | null>
  count: MaybeRefOrGetter<number>
  estimateSize: (index: number) => number
  overscan?: number
  getItemKey?: (index: number) => string | number
  remeasureOnWidthChange?: boolean
}

/**
 * Wraps `@tanstack/vue-virtual` with dynamic DOM row height measurement so
 * wrapped or variable-height items never overlap across resizes or HiDPI scaling.
 */
export function useMeasuredVirtualizer(options: UseMeasuredVirtualizerOptions) {
  const defaultGetItemKey = (index: number) => index

  const virtualizer = useVirtualizer<HTMLElement, Element>(
    computed(() => ({
      count: toValue(options.count),
      getScrollElement: () => options.scrollRef.value,
      estimateSize: options.estimateSize,
      overscan: options.overscan ?? 10,
      getItemKey: options.getItemKey ?? defaultGetItemKey,
      measureElement: (
        element: Element,
        entry: ResizeObserverEntry | undefined,
        instance: Virtualizer<HTMLElement, Element>,
      ) => {
        const boxSize = entry?.borderBoxSize?.[0]?.blockSize
        if (boxSize && boxSize > 0) {
          return Math.ceil(boxSize)
        }
        const index = instance.indexFromElement(element)
        if (!entry) {
          const cached = instance.itemSizeCache.get(instance.options.getItemKey(index))
          if (cached !== undefined) return cached
        }
        const height = element.getBoundingClientRect().height
        return height > 0 ? Math.ceil(height) : instance.options.estimateSize(index)
      },
    })),
  )

  const mountedElements = new Set<HTMLElement>()

  const pruneDisconnected = () => {
    for (const el of mountedElements) {
      if (!el.isConnected) mountedElements.delete(el)
    }
  }

  const measureRow = (el: Element | ComponentPublicInstance | null) => {
    if (el instanceof HTMLElement) {
      mountedElements.add(el)
      virtualizer.value.measureElement(el)
    } else if (el === null) {
      pruneDisconnected()
      virtualizer.value.measureElement(null)
    }
  }

  const remeasure = () => {
    pruneDisconnected()
    virtualizer.value.measure()
    for (const el of mountedElements) {
      virtualizer.value.measureElement(el)
    }
  }

  if (options.remeasureOnWidthChange ?? true) {
    let lastScrollWidth = 0
    useResizeObserver(options.scrollRef, (entries) => {
      const width = Math.round(entries[0]?.contentRect.width ?? 0)
      if (width <= 0) return
      if (lastScrollWidth > 0 && width !== lastScrollWidth) {
        remeasure()
      }
      lastScrollWidth = width
    })
  }

  onScopeDispose(() => {
    mountedElements.clear()
  })

  return { virtualizer, measureRow, remeasure }
}
