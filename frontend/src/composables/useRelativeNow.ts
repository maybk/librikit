import { getCurrentScope, onScopeDispose, readonly, ref } from 'vue'

export const RELATIVE_NOW_TICK_MS = 30_000

const nowMs = ref<number>(Date.now())
let activeSubscribers = 0
let timerId: ReturnType<typeof setInterval> | null = null
let visibilityBound = false

function isDocumentHidden(): boolean {
  return typeof document !== 'undefined' && document.visibilityState === 'hidden'
}

function stopTimer() {
  if (timerId !== null) {
    clearInterval(timerId)
    timerId = null
  }
}

function startTimer() {
  if (activeSubscribers <= 0 || isDocumentHidden()) return
  stopTimer()
  timerId = setInterval(() => {
    nowMs.value = Date.now()
  }, RELATIVE_NOW_TICK_MS)
}

function handleVisibilityChange() {
  if (isDocumentHidden()) {
    stopTimer()
  } else if (activeSubscribers > 0) {
    nowMs.value = Date.now()
    startTimer()
  }
}

function bindVisibility() {
  if (visibilityBound || typeof document === 'undefined') return
  document.addEventListener('visibilitychange', handleVisibilityChange)
  visibilityBound = true
}

function unbindVisibility() {
  if (!visibilityBound || typeof document === 'undefined') return
  document.removeEventListener('visibilitychange', handleVisibilityChange)
  visibilityBound = false
}

export function useRelativeNow() {
  if (activeSubscribers === 0) {
    nowMs.value = Date.now()
  }
  if (getCurrentScope()) {
    const isFirst = activeSubscribers === 0
    activeSubscribers += 1
    if (isFirst) {
      bindVisibility()
      startTimer()
    }
    onScopeDispose(() => {
      activeSubscribers = Math.max(0, activeSubscribers - 1)
      if (activeSubscribers === 0) {
        stopTimer()
        unbindVisibility()
      }
    })
  }
  return readonly(nowMs)
}
