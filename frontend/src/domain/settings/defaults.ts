import { DEFAULT_ACCENT, DEFAULT_THEME_MODE } from '@/constants/appearance'
import { DEFAULT_LANGUAGE } from '@/constants/language'
import type { Settings } from '@/types/settings'

/** 内置默认处理配方 ID，与 Go `internal/settings.DefaultRecipeBuiltin` 保持一致。 */
export const DEFAULT_RECIPE_ID = 'builtin:default'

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
    autoCheckUpdate: true,
    skippedUpdateVersion: '',
    debugLogging: false,
  }
}
