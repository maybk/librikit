import type { DesktopWindowPort } from '@/api/ports'

const unsubscribe = () => {}

export const desktopWindowApi: DesktopWindowPort = {
  platform: 'web',
  subscribeReady: () => unsubscribe,
  isFocused: async () => typeof document === 'undefined' || document.hasFocus(),
  isMaximised: async () => false,
  isFullscreen: async () => typeof document !== 'undefined' && Boolean(document.fullscreenElement),
  subscribeFocused: (listener) => {
    if (typeof window === 'undefined') return unsubscribe
    const focused = () => listener(true)
    const blurred = () => listener(false)
    window.addEventListener('focus', focused)
    window.addEventListener('blur', blurred)
    return () => {
      window.removeEventListener('focus', focused)
      window.removeEventListener('blur', blurred)
    }
  },
  subscribeMaximised: () => unsubscribe,
  subscribeFullscreen: (listener) => {
    if (typeof document === 'undefined') return unsubscribe
    const changed = () => listener(Boolean(document.fullscreenElement))
    document.addEventListener('fullscreenchange', changed)
    return () => document.removeEventListener('fullscreenchange', changed)
  },
  minimise: async () => {},
  toggleMaximise: async () => {},
  close: async () => {},
}
