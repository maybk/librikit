import { computed, ref, watch } from 'vue'
import { useColorMode } from '@vueuse/core'
import { defineStore } from 'pinia'
import type { AppLanguage, ThemeAccent, ThemeMode } from '@/types/appearance'
import { APPEARANCE_STORAGE_KEY } from '@/constants/storage'
import { DEFAULT_APPEARANCE, parseCachedAppearance } from '@/validate/storage'
import { setAppLanguage } from '@/lib/i18n'

function readStoredAppearance() {
  try {
    return parseCachedAppearance(globalThis.localStorage?.getItem(APPEARANCE_STORAGE_KEY) ?? null)
  } catch {
    return { ...DEFAULT_APPEARANCE }
  }
}

export const useAppearanceStore = defineStore('appearance', () => {
  const initial = readStoredAppearance()
  const theme = ref<ThemeMode>(initial.mode)
  const accent = ref<ThemeAccent>(initial.accent)
  const language = ref<AppLanguage>(setAppLanguage(initial.language))
  const storedMode = computed({
    get: () => (theme.value === 'system' ? ('auto' as const) : theme.value),
    set: (mode: 'auto' | 'light' | 'dark') => {
      theme.value = mode === 'auto' ? 'system' : mode
    },
  })
  const colorMode = useColorMode({
    storageRef: storedMode,
    modes: { light: '', dark: 'dark' },
    onChanged(mode, apply) {
      apply(mode)
      if (typeof document !== 'undefined') document.documentElement.setAttribute('data-theme', mode)
    },
  })
  const resolvedTheme = colorMode.state

  watch(
    accent,
    (value, previous) => {
      if (typeof document === 'undefined') return
      const root = document.documentElement
      const animated = previous !== undefined && typeof requestAnimationFrame === 'function'
      if (animated) root.classList.add('accent-switching')
      root.setAttribute('data-accent', value)
      // 两帧后恢复过渡，确保新配色已完成一次绘制。
      if (animated)
        requestAnimationFrame(() =>
          requestAnimationFrame(() => root.classList.remove('accent-switching')),
        )
    },
    { immediate: true, flush: 'sync' },
  )

  const persistCache = () => {
    try {
      globalThis.localStorage?.setItem(
        APPEARANCE_STORAGE_KEY,
        JSON.stringify({
          mode: theme.value,
          accent: accent.value,
          language: language.value,
        }),
      )
    } catch {
      // 缓存不可用不影响当前界面，持久化仍由设置接口完成。
    }
  }

  const setAppearance = (mode: ThemeMode, value: ThemeAccent, nextLanguage?: AppLanguage) => {
    theme.value = mode
    accent.value = value
    if (nextLanguage !== undefined) language.value = setAppLanguage(nextLanguage)
    persistCache()
  }

  return { theme, accent, language, resolvedTheme, setAppearance }
})
