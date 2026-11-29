import { beforeEach, describe, expect, it, vi } from 'vite-plus/test'

const native = vi.hoisted(() => ({
  platform: '',
  close: vi.fn(async () => {}),
  off: vi.fn(),
  on: vi.fn(),
}))
vi.mock('@wailsio/runtime', () => ({
  System: {
    IsWindows: () => native.platform === 'windows',
    IsMac: () => native.platform === 'macos',
    IsLinux: () => native.platform === 'linux',
  },
  Window: { Close: native.close },
  Events: {
    On: native.on,
    Types: { Common: { WindowFocus: 'focus', WindowLostFocus: 'blur' } },
  },
}))

import { desktopWindowApi, detectDesktopPlatform } from '@/api/wails/window'

describe('Wails window adapter', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    native.platform = ''
    native.on.mockReturnValue(native.off)
  })

  it.each(['macos', 'windows', 'linux'])('detects the native %s platform', (platform) => {
    native.platform = platform
    expect(detectDesktopPlatform()).toBe(platform)
  })

  it('distinguishes WebKitGTK from WKWebView before native configuration is ready', () => {
    const previous = Object.getOwnPropertyDescriptor(window, 'webkit')
    const userAgent = Object.getOwnPropertyDescriptor(window.navigator, 'userAgent')
    try {
      Object.defineProperty(window, 'webkit', {
        value: { messageHandlers: { external: { postMessage: () => {} } } },
        configurable: true,
      })
      Object.defineProperty(window.navigator, 'userAgent', {
        value: 'X11; Linux x86_64',
        configurable: true,
      })
      expect(detectDesktopPlatform()).toBe('linux')
      Object.defineProperty(window.navigator, 'userAgent', {
        value: 'Macintosh; Intel Mac OS X',
        configurable: true,
      })
      expect(detectDesktopPlatform()).toBe('macos')
    } finally {
      if (previous) Object.defineProperty(window, 'webkit', previous)
      else Reflect.deleteProperty(window, 'webkit')
      if (userAgent) Object.defineProperty(window.navigator, 'userAgent', userAgent)
      else Reflect.deleteProperty(window.navigator, 'userAgent')
    }
  })

  it('forwards native actions and releases both focus event listeners', async () => {
    await desktopWindowApi.close()
    expect(native.close).toHaveBeenCalledOnce()
    const listener = vi.fn()
    const off = desktopWindowApi.subscribeFocused(listener)
    native.on.mock.calls[0]![1]()
    expect(listener).toHaveBeenLastCalledWith(true)
    native.on.mock.calls[1]![1]()
    expect(listener).toHaveBeenLastCalledWith(false)
    off()
    expect(native.off).toHaveBeenCalledTimes(2)
  })
})
