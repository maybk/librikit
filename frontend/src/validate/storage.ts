import type {
  AppLanguage,
  ReadingContentWidth,
  ReadingFontFamily,
  ReadingLineHeight,
  ReadingThemeId,
  ThemeAccent,
  ThemeMode,
} from '@/types/appearance'
import type { ReadingSettings } from '@/types/settings'
import {
  ACCENT_META,
  DEFAULT_ACCENT,
  DEFAULT_THEME_MODE,
  THEME_MODE_META,
} from '@/constants/appearance'
import { DEFAULT_LANGUAGE, LANGUAGE_OPTIONS } from '@/constants/language'
import {
  DEFAULT_READING_FONT,
  DEFAULT_READING_FONT_SIZE,
  DEFAULT_READING_LINE_HEIGHT,
  DEFAULT_READING_THEME,
  DEFAULT_READING_WIDTH,
  MAX_READING_FONT_SIZE,
  MIN_READING_FONT_SIZE,
  READING_FONT_META,
  READING_LINE_HEIGHT_META,
  READING_THEME_META,
  READING_WIDTH_META,
} from '@/constants/reading'
import { createDefaultReadingSettings } from '@/domain/settings'

const VALID_THEME_MODES = new Set<string>(THEME_MODE_META.map((item) => item.id))
const VALID_ACCENTS = new Set<string>(ACCENT_META.map((item) => item.id))
const VALID_LANGUAGES = new Set<string>(LANGUAGE_OPTIONS)
const VALID_READING_THEMES = new Set<string>(READING_THEME_META.map((item) => item.id))
const VALID_READING_FONTS = new Set<string>(READING_FONT_META.map((item) => item.id))
const VALID_READING_LINES = new Set<string>(READING_LINE_HEIGHT_META.map((item) => item.id))
const VALID_READING_WIDTHS = new Set<string>(READING_WIDTH_META.map((item) => item.id))

export const DEFAULT_APPEARANCE = {
  mode: DEFAULT_THEME_MODE,
  accent: DEFAULT_ACCENT,
  language: DEFAULT_LANGUAGE,
} as const

export interface CachedAppearance {
  mode: ThemeMode
  accent: ThemeAccent
  language: AppLanguage
  reading?: ReadingSettings
}

export function normalizeReadingSettings(value: unknown): ReadingSettings {
  if (!value || typeof value !== 'object' || Array.isArray(value)) {
    return createDefaultReadingSettings()
  }
  const record = value as Record<string, unknown>
  const theme =
    typeof record.theme === 'string' && VALID_READING_THEMES.has(record.theme)
      ? (record.theme as ReadingThemeId)
      : DEFAULT_READING_THEME
  const fontFamily =
    typeof record.fontFamily === 'string' && VALID_READING_FONTS.has(record.fontFamily)
      ? (record.fontFamily as ReadingFontFamily)
      : DEFAULT_READING_FONT
  const rawSize = typeof record.fontSize === 'number' ? Math.round(record.fontSize) : NaN
  const fontSize =
    Number.isFinite(rawSize) && rawSize >= MIN_READING_FONT_SIZE && rawSize <= MAX_READING_FONT_SIZE
      ? rawSize
      : DEFAULT_READING_FONT_SIZE
  const lineHeight =
    typeof record.lineHeight === 'string' && VALID_READING_LINES.has(record.lineHeight)
      ? (record.lineHeight as ReadingLineHeight)
      : DEFAULT_READING_LINE_HEIGHT
  const contentWidth =
    typeof record.contentWidth === 'string' && VALID_READING_WIDTHS.has(record.contentWidth)
      ? (record.contentWidth as ReadingContentWidth)
      : DEFAULT_READING_WIDTH
  return {
    theme,
    fontFamily,
    fontSize,
    lineHeight,
    contentWidth,
    firstLineIndent: typeof record.firstLineIndent === 'boolean' ? record.firstLineIndent : false,
    focusOutlinePinned:
      typeof record.focusOutlinePinned === 'boolean' ? record.focusOutlinePinned : false,
  }
}

export function normalizeAppearance(value: unknown): CachedAppearance {
  if (!value || typeof value !== 'object' || Array.isArray(value)) {
    return { ...DEFAULT_APPEARANCE }
  }
  const record = value as Record<string, unknown>
  const mode =
    typeof record.mode === 'string' && VALID_THEME_MODES.has(record.mode)
      ? (record.mode as ThemeMode)
      : DEFAULT_THEME_MODE
  const accent =
    typeof record.accent === 'string' && VALID_ACCENTS.has(record.accent)
      ? (record.accent as ThemeAccent)
      : DEFAULT_ACCENT
  const language =
    typeof record.language === 'string' && VALID_LANGUAGES.has(record.language)
      ? (record.language as AppLanguage)
      : DEFAULT_LANGUAGE
  const base: CachedAppearance = { mode, accent, language }
  if (record.reading !== undefined) {
    base.reading = normalizeReadingSettings(record.reading)
  }
  return base
}

export function parseCachedAppearance(raw: string | null): CachedAppearance {
  try {
    return normalizeAppearance(raw ? JSON.parse(raw) : {})
  } catch {
    return { ...DEFAULT_APPEARANCE }
  }
}
