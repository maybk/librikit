import { computed, ref } from 'vue'
import { createI18n } from 'vue-i18n'
import type { AppLanguage, ResolvedLocale } from '@/types/appearance'
import { APPEARANCE_STORAGE_KEY } from '@/constants/storage'
import { LOCALE_MESSAGES, type MessageSchema } from '@/locales'
import { DEFAULT_LANGUAGE, FALLBACK_LOCALE, LOCALE_CODES } from '@/constants/language'
import { resolveLocale } from '@/utils/locale'
import { normalizeAppearance, parseCachedAppearance } from '@/validate/storage'

function normalizeAppLanguage(value: unknown): AppLanguage {
  return normalizeAppearance({ language: value }).language
}

function detectSystemLocale(): ResolvedLocale {
  if (typeof navigator === 'undefined') return FALLBACK_LOCALE
  const preferences = navigator.languages?.length ? navigator.languages : [navigator.language]
  return resolveLocale(preferences, LOCALE_CODES, FALLBACK_LOCALE)
}

function readCachedLanguage(): AppLanguage {
  if (typeof window === 'undefined') return DEFAULT_LANGUAGE
  try {
    return parseCachedAppearance(window.localStorage.getItem(APPEARANCE_STORAGE_KEY)).language
  } catch {
    return DEFAULT_LANGUAGE
  }
}

const appLanguage = ref<AppLanguage>(readCachedLanguage())
let backendSystemLocale: ResolvedLocale | undefined
const systemLocale = ref<ResolvedLocale>(detectSystemLocale())

function currentSystemLocale(): ResolvedLocale {
  return backendSystemLocale ?? detectSystemLocale()
}

export const resolvedLocale = computed<ResolvedLocale>(() => {
  if (appLanguage.value !== 'system') {
    return appLanguage.value
  }
  return systemLocale.value
})

export const i18n = createI18n<[MessageSchema], ResolvedLocale, false>({
  legacy: false,
  globalInjection: true,
  locale: resolvedLocale.value,
  fallbackLocale: FALLBACK_LOCALE,
  messages: LOCALE_MESSAGES,
})

function syncDocumentAndI18nLocale(locale: ResolvedLocale) {
  i18n.global.locale.value = locale
  if (typeof document !== 'undefined') {
    document.documentElement.lang = locale
  }
}

syncDocumentAndI18nLocale(resolvedLocale.value)

if (typeof window !== 'undefined' && typeof window.addEventListener === 'function') {
  const handleLanguageChange = () => {
    systemLocale.value = currentSystemLocale()
    syncDocumentAndI18nLocale(resolvedLocale.value)
  }
  window.addEventListener('languagechange', handleLanguageChange)
  import.meta.hot?.dispose(() => {
    window.removeEventListener('languagechange', handleLanguageChange)
  })
}

export function setSystemLocale(locale: unknown): ResolvedLocale {
  if (typeof locale === 'string' && (LOCALE_CODES as readonly string[]).includes(locale)) {
    backendSystemLocale = locale as ResolvedLocale
  } else {
    backendSystemLocale = undefined
  }
  systemLocale.value = currentSystemLocale()
  syncDocumentAndI18nLocale(resolvedLocale.value)
  return systemLocale.value
}

export function setAppLanguage(lang: unknown): AppLanguage {
  const normalized = normalizeAppLanguage(lang)
  appLanguage.value = normalized
  systemLocale.value = currentSystemLocale()
  syncDocumentAndI18nLocale(resolvedLocale.value)
  return normalized
}

export const t = i18n.global.t.bind(i18n.global)
