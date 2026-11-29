import { onScopeDispose } from 'vue'

export function useDebouncedRecompute(fn: () => void | Promise<void>, delayMs = 300) {
  let timer: ReturnType<typeof setTimeout> | null = null

  const cancel = () => {
    if (timer !== null) {
      clearTimeout(timer)
      timer = null
    }
  }

  const trigger = () => {
    cancel()
    timer = setTimeout(() => {
      timer = null
      void fn()
    }, delayMs)
  }

  const flush = () => {
    cancel()
    void fn()
  }

  onScopeDispose(cancel)

  return { trigger, cancel, flush }
}
