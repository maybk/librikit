import { DEFAULT_ACCENT, DEFAULT_THEME_MODE } from '@/constants/appearance'
import { DEFAULT_LANGUAGE } from '@/constants/language'
import {
  DEFAULT_READING_FONT,
  DEFAULT_READING_FONT_SIZE,
  DEFAULT_READING_LINE_HEIGHT,
  DEFAULT_READING_THEME,
  DEFAULT_READING_WIDTH,
} from '@/constants/reading'
import type { ReadingSettings, Settings } from '@/types/settings'

/** 内置默认处理配方 ID，与 Go `internal/settings.DefaultRecipeBuiltin` 保持一致。 */
export const DEFAULT_RECIPE_ID = 'builtin:default'

/** 前端初始阅读偏好投影，与 Go `internal/settings.DefaultReadingSettings()` 保持一致。 */
export function createDefaultReadingSettings(): ReadingSettings {
  return {
    theme: DEFAULT_READING_THEME,
    fontFamily: DEFAULT_READING_FONT,
    fontSize: DEFAULT_READING_FONT_SIZE,
    lineHeight: DEFAULT_READING_LINE_HEIGHT,
    contentWidth: DEFAULT_READING_WIDTH,
    firstLineIndent: false,
    focusOutlinePinned: false,
  }
}

/** 前端初始设置投影，与 Go `internal/settings.Default()` 保持一致。 */
export function createDefaultSettings(): Settings {
  return {
    language: DEFAULT_LANGUAGE,
    closeAction: 'tray',
    defaultOutput: {
      mode: 'beside',
      path: '',
    },
    conflict: 'rename',
    defaultRecipe: DEFAULT_RECIPE_ID,
    taskConcurrency: 2,
    theme: DEFAULT_THEME_MODE,
    accent: DEFAULT_ACCENT,
    reading: createDefaultReadingSettings(),
    autoCheckUpdate: true,
    skippedUpdateVersion: '',
    debugLogging: false,
  }
}
