import type { ACCENT_META, THEME_MODE_META } from '@/constants/appearance'
import type { LANGUAGE_OPTIONS, LOCALE_CODES } from '@/constants/language'
import type {
  READING_FONT_META,
  READING_LINE_HEIGHT_META,
  READING_THEME_META,
  READING_WIDTH_META,
} from '@/constants/reading'

export type ThemeMode = (typeof THEME_MODE_META)[number]['id']
export type ThemeAccent = (typeof ACCENT_META)[number]['id']
export type AppLanguage = (typeof LANGUAGE_OPTIONS)[number]
export type ResolvedLocale = (typeof LOCALE_CODES)[number]

export type ReadingThemeId = (typeof READING_THEME_META)[number]['id']
export type ReadingFontFamily = (typeof READING_FONT_META)[number]['id']
export type ReadingLineHeight = (typeof READING_LINE_HEIGHT_META)[number]['id']
export type ReadingContentWidth = (typeof READING_WIDTH_META)[number]['id']
