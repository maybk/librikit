import { describe, expect, it, vi } from 'vite-plus/test'
import { desktopWindowApi } from '@/api/preview/window'

describe('browser window adapter', () => {
  it('exposes browser state without a native bridge', async () => {
    expect(desktopWindowApi.platform).toBe('web')
    expect(await desktopWindowApi.isMaximised()).toBe(false)
    await expect(desktopWindowApi.close()).resolves.toBeUndefined()
  })

  it('releases browser focus listeners', () => {
    const listener = vi.fn()
    const off = desktopWindowApi.subscribeFocused(listener)
    window.dispatchEvent(new Event('focus'))
    window.dispatchEvent(new Event('blur'))
    expect(listener.mock.calls).toEqual([[true], [false]])
    off()
    window.dispatchEvent(new Event('focus'))
    expect(listener).toHaveBeenCalledTimes(2)
  })
})
