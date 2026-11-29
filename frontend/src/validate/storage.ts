import type { AppLanguage, ThemeAccent, ThemeMode } from '@/types/appearance'
import {
  ACCENT_META,
  DEFAULT_ACCENT,
  DEFAULT_THEME_MODE,
  THEME_MODE_META,
} from '@/constants/appearance'
import { DEFAULT_LANGUAGE, LANGUAGE_OPTIONS } from '@/constants/language'

const VALID_THEME_MODES = new Set<string>(THEME_MODE_META.map((item) => item.id))
const VALID_ACCENTS = new Set<string>(ACCENT_META.map((item) => item.id))
const VALID_LANGUAGES = new Set<string>(LANGUAGE_OPTIONS)

export const DEFAULT_APPEARANCE = {
  mode: DEFAULT_THEME_MODE,
  accent: DEFAULT_ACCENT,
  language: DEFAULT_LANGUAGE,
} as const

export interface CachedAppearance {
  mode: ThemeMode
  accent: ThemeAccent
  language: AppLanguage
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
  return { mode, accent, language }
}

export function parseCachedAppearance(raw: string | null): CachedAppearance {
  try {
    return normalizeAppearance(raw ? JSON.parse(raw) : {})
  } catch {
    return { ...DEFAULT_APPEARANCE }
  }
}
