import { afterEach, describe, expect, it, vi } from 'vite-plus/test'
import { effectScope } from 'vue'
import { useRelativeNow } from '@/composables/useRelativeNow'

describe('shared relative clock', () => {
  afterEach(() => {
    vi.restoreAllMocks()
    vi.useRealTimers()
  })

  it('uses one timer and pauses while hidden, refreshing on return', () => {
    vi.useFakeTimers()
    vi.setSystemTime(new Date('2026-11-03T02:00:00Z'))
    const visibility = vi.spyOn(document, 'visibilityState', 'get').mockReturnValue('visible')
    const first = effectScope(),
      second = effectScope()
    try {
      const clock = first.run(useRelativeNow)!
      second.run(useRelativeNow)
      expect(vi.getTimerCount()).toBe(1)
      vi.advanceTimersByTime(30_000)
      expect(clock.value).toBe(Date.now())
      visibility.mockReturnValue('hidden')
      document.dispatchEvent(new Event('visibilitychange'))
      expect(vi.getTimerCount()).toBe(0)
      const before = clock.value
      vi.advanceTimersByTime(300_000)
      expect(clock.value).toBe(before)
      visibility.mockReturnValue('visible')
      document.dispatchEvent(new Event('visibilitychange'))
      expect(clock.value).toBe(Date.now())
      expect(vi.getTimerCount()).toBe(1)
      first.stop()
      expect(vi.getTimerCount()).toBe(1)
    } finally {
      first.stop()
      second.stop()
    }
    expect(vi.getTimerCount()).toBe(0)
  })
})
