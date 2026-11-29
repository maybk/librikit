import { effectScope } from 'vue'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { useCopyFeedback } from '@/composables/useCopyFeedback'

describe('useCopyFeedback', () => {
  const originalClipboard = navigator.clipboard

  beforeEach(() => {
    vi.useFakeTimers()
  })

  afterEach(() => {
    vi.useRealTimers()
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: originalClipboard,
    })
  })

  it('copies text, exposes copiedKey, and resets after delay', async () => {
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: { writeText },
    })

    const scope = effectScope()
    const state = scope.run(() => useCopyFeedback(500))!
    try {
      const ok = await state.copy('127.0.0.1:8080', 'target')
      expect(ok).toBe(true)
      expect(writeText).toHaveBeenCalledWith('127.0.0.1:8080')
      expect(state.copiedKey.value).toBe('target')

      vi.advanceTimersByTime(500)
      expect(state.copiedKey.value).toBeNull()
    } finally {
      scope.stop()
    }
  })

  it('returns false on clipboard failure or after scope disposal', async () => {
    let resolveWrite!: () => void
    const writeText = vi
      .fn()
      .mockRejectedValueOnce(new Error('denied'))
      .mockImplementationOnce(
        () =>
          new Promise<void>((resolve) => {
            resolveWrite = resolve
          }),
      )
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: { writeText },
    })

    const scope = effectScope()
    const state = scope.run(() => useCopyFeedback(500))!
    expect(await state.copy('secret')).toBe(false)
    expect(state.copiedKey.value).toBeNull()

    const pending = state.copy('after-dispose', 'k')
    scope.stop()
    resolveWrite()
    expect(await pending).toBe(false)
    expect(state.copiedKey.value).toBeNull()
  })
})
