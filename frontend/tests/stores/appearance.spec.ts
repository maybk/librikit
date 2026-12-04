import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { nextTick } from 'vue'
import { settingsApi } from '@/api/settings'
import { APPEARANCE_STORAGE_KEY } from '@/constants/storage'
import { useAppearanceStore } from '@/stores/useAppearanceStore'
import { useSettingsStore } from '@/stores/useSettingsStore'

let dark = false
const listeners = new Set<(event: MediaQueryListEvent) => void>()

beforeEach(() => {
  localStorage.clear()
  dark = false
  listeners.clear()
  vi.spyOn(window, 'matchMedia').mockImplementation((query) => ({
    get matches() {
      return dark
    },
    media: query,
    onchange: null,
    addListener: vi.fn(),
    removeListener: vi.fn(),
    dispatchEvent: () => true,
    addEventListener: (_type: string, listener: EventListenerOrEventListenerObject | null) => {
      if (typeof listener === 'function') listeners.add(listener)
    },
    removeEventListener: (_type: string, listener: EventListenerOrEventListenerObject | null) => {
      if (typeof listener === 'function') listeners.delete(listener)
    },
  }))
})

afterEach(() => {
  localStorage.clear()
  vi.restoreAllMocks()
})

async function changeSystemAppearance(value: boolean) {
  dark = value
  for (const listener of listeners) listener({ matches: value } as MediaQueryListEvent)
  await nextTick()
}

describe('appearance ownership and runtime', () => {
  it('restores cached appearance and follows the system only in system mode', async () => {
    localStorage.setItem(
      APPEARANCE_STORAGE_KEY,
      JSON.stringify({ mode: 'system', accent: 'pine', language: 'en-US' }),
    )
    const appearance = useAppearanceStore()
    await changeSystemAppearance(true)
    expect(appearance.resolvedTheme).toBe('dark')
    expect(document.documentElement.classList.contains('dark')).toBe(true)
    expect(document.documentElement.dataset.accent).toBe('pine')
    expect(document.documentElement.lang).toBe('en-US')
    appearance.setAppearance('light', appearance.accent)
    await changeSystemAppearance(false)
    await changeSystemAppearance(true)
    expect(appearance.resolvedTheme).toBe('light')
    expect(document.documentElement.classList.contains('dark')).toBe(false)
    expect(localStorage.getItem('vueuse-color-scheme')).toBeNull()
    expect(JSON.parse(localStorage.getItem(APPEARANCE_STORAGE_KEY)!)).toMatchObject({
      mode: 'light',
      accent: 'pine',
      language: 'en-US',
      reading: {
        theme: 'system',
        fontFamily: 'sans',
        fontSize: 16,
        lineHeight: 'standard',
        contentWidth: 'standard',
        firstLineIndent: false,
        focusOutlinePinned: false,
      },
    })
    expect(document.documentElement.style.getPropertyValue('--reading-body-size')).toBe('16px')
    expect(document.documentElement.style.getPropertyValue('--reading-measure')).toBe('760px')
  })

  it('rolls DOM, state and cache back when saving appearance fails', async () => {
    const settingsStore = useSettingsStore()
    await settingsStore.loadSettings()
    const initial = { ...settingsStore.settings, theme: 'light' as const, accent: 'kit' as const }
    settingsStore.applySettings(initial)
    await nextTick()
    vi.spyOn(settingsApi, 'updateSettings').mockRejectedValue(new Error('disk unavailable'))
    const saved = await settingsStore.saveSettings({ theme: 'dark', accent: 'ink' })
    await nextTick()
    expect(saved).toBe(false)
    expect(settingsStore.settings.theme).toBe('light')
    expect(document.documentElement.classList.contains('dark')).toBe(false)
    expect(document.documentElement.dataset.accent).toBe('kit')
    expect(JSON.parse(localStorage.getItem(APPEARANCE_STORAGE_KEY)!)).toMatchObject({
      mode: 'light',
      accent: 'kit',
    })
    expect(localStorage.getItem('vueuse-color-scheme')).toBeNull()
  })
})
