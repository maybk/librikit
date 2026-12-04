import type * as serviceModels from '@bindings/librikit/internal/service/models'
import type * as settingsModels from '@bindings/librikit/internal/settings/models'
import { ACCENT_META, THEME_MODE_META } from '@/constants/appearance'
import { LANGUAGE_OPTIONS, LOCALE_CODES } from '@/constants/language'
import { createDefaultSettings } from '@/domain/settings'
import type { CloseAction, ConflictPolicy, DefaultOutputMode, Settings } from '@/types/settings'
import type { SystemInfo } from '@/types/system'
import { normalizeReadingSettings } from '@/validate/storage'
import { responseValue } from './response'

const THEME_MODES = THEME_MODE_META.map((item) => item.id)
const ACCENTS = ACCENT_META.map((item) => item.id)
const CLOSE_ACTIONS: readonly CloseAction[] = ['tray', 'quit']
const OUTPUT_MODES: readonly DefaultOutputMode[] = ['beside', 'custom']
const CONFLICT_POLICIES: readonly ConflictPolicy[] = ['rename', 'overwrite']

export function normalizeSettings(
  raw: Partial<settingsModels.Settings> | null | undefined,
): Settings {
  const defaults = createDefaultSettings()
  if (!raw) return defaults
  const revision =
    typeof raw.revision === 'number' && Number.isFinite(raw.revision) && raw.revision >= 0
      ? raw.revision
      : undefined
  return {
    ...(revision !== undefined ? { revision } : {}),
    language: responseValue(LANGUAGE_OPTIONS, raw.language, defaults.language),
    closeAction: responseValue(CLOSE_ACTIONS, raw.closeAction, defaults.closeAction),
    defaultOutput: {
      mode: responseValue(OUTPUT_MODES, raw.defaultOutput?.mode, defaults.defaultOutput.mode),
      path: raw.defaultOutput?.path ?? defaults.defaultOutput.path,
    },
    conflict: responseValue(CONFLICT_POLICIES, raw.conflict, defaults.conflict),
    defaultRecipe: raw.defaultRecipe?.trim() || defaults.defaultRecipe,
    taskConcurrency:
      typeof raw.taskConcurrency === 'number' &&
      raw.taskConcurrency >= 1 &&
      raw.taskConcurrency <= 4
        ? raw.taskConcurrency
        : defaults.taskConcurrency,
    theme: responseValue(THEME_MODES, raw.theme, defaults.theme),
    accent: responseValue(ACCENTS, raw.accent, defaults.accent),
    reading: normalizeReadingSettings(raw.reading),
    autoCheckUpdate:
      typeof raw.autoCheckUpdate === 'boolean' ? raw.autoCheckUpdate : defaults.autoCheckUpdate,
    skippedUpdateVersion:
      typeof raw.skippedUpdateVersion === 'string'
        ? raw.skippedUpdateVersion.trim()
        : defaults.skippedUpdateVersion,
    debugLogging: typeof raw.debugLogging === 'boolean' ? raw.debugLogging : defaults.debugLogging,
  }
}

export function normalizeSystemInfo(raw: serviceModels.AppInfo): SystemInfo {
  const systemLocale = (LOCALE_CODES as readonly string[]).includes(raw.systemLocale)
    ? responseValue(LOCALE_CODES, raw.systemLocale)
    : undefined
  return {
    version: raw.version,
    os: raw.os,
    arch: raw.arch,
    dataDir: raw.dataDir,
    systemLocale,
    corruptSettingsBackup: raw.corruptSettingsBackup || undefined,
  }
}
