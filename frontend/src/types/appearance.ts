import type { ACCENT_META, THEME_MODE_META } from '@/constants/appearance'
import type { LANGUAGE_OPTIONS, LOCALE_CODES } from '@/constants/language'

export type ThemeMode = (typeof THEME_MODE_META)[number]['id']
export type ThemeAccent = (typeof ACCENT_META)[number]['id']
export type AppLanguage = (typeof LANGUAGE_OPTIONS)[number]
export type ResolvedLocale = (typeof LOCALE_CODES)[number]
