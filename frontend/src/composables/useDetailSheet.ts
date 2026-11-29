import { nextTick, onScopeDispose, ref, useId, watch } from 'vue'
import type { ComponentPublicInstance } from 'vue'
import { useEventListener } from '@vueuse/core'
import { hasOpenOverlay } from '@/utils/dom'

export function useDetailSheet(getId: () => string | undefined, onClose?: () => void) {
  const sheet = ref<HTMLElement>()
  const regionId = useId()
  let previousFocus: HTMLElement | null = null
  let disposed = false
  const restoreFocus = () => {
    if (
      previousFocus?.isConnected &&
      (sheet.value?.contains(document.activeElement) || document.activeElement === document.body)
    ) {
      previousFocus.focus({ preventScroll: true })
    }
    previousFocus = null
  }
  watch(
    getId,
    async (id) => {
      if (id) {
        previousFocus =
          document.activeElement instanceof HTMLElement ? document.activeElement : null
        await nextTick()
        if (!disposed && getId()) sheet.value?.focus({ preventScroll: true })
      } else restoreFocus()
    },
    { flush: 'pre' },
  )
  if (onClose) {
    useEventListener(
      typeof window === 'undefined' ? undefined : window,
      'keydown',
      (event: KeyboardEvent) => {
        if (
          !getId() ||
          event.defaultPrevented ||
          event.key !== 'Escape' ||
          event.metaKey ||
          event.ctrlKey ||
          event.altKey ||
          event.shiftKey ||
          (typeof document !== 'undefined' && hasOpenOverlay(document))
        ) {
          return
        }
        event.preventDefault()
        onClose()
      },
    )
  }
  onScopeDispose(() => {
    disposed = true
    restoreFocus()
  })
  const setSheet = (element: Element | ComponentPublicInstance | null) => {
    sheet.value = element instanceof HTMLElement ? element : undefined
  }
  return { setSheet, regionId }
}
