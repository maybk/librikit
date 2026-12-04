import * as SettingsAPI from '@bindings/librikit/internal/api/settingsapi'
import type { Patch as NativePatch } from '@bindings/librikit/internal/settings/models'
import { Events } from '@wailsio/runtime'
import type { SettingsPort } from '@/api/ports'
import type { Settings, SettingsPatch } from '@/types/settings'
import { SETTINGS_CHANGED_EVENT } from './events'
import { normalizeSettings } from './mappers/systemMapper'

function toNativePatch(patch: SettingsPatch): NativePatch {
  return {
    language: patch.language ?? null,
    closeAction: patch.closeAction ?? null,
    defaultOutput: patch.defaultOutput
      ? {
          mode: patch.defaultOutput.mode,
          path: patch.defaultOutput.path,
        }
      : null,
    conflict: patch.conflict ?? null,
    defaultRecipe: patch.defaultRecipe ?? null,
    taskConcurrency: patch.taskConcurrency ?? null,
    theme: patch.theme ?? null,
    accent: patch.accent ?? null,
    reading: patch.reading
      ? {
          theme: patch.reading.theme ?? null,
          fontFamily: patch.reading.fontFamily ?? null,
          fontSize: patch.reading.fontSize ?? null,
          lineHeight: patch.reading.lineHeight ?? null,
          contentWidth: patch.reading.contentWidth ?? null,
          firstLineIndent: patch.reading.firstLineIndent ?? null,
          focusOutlinePinned: patch.reading.focusOutlinePinned ?? null,
        }
      : null,
    autoCheckUpdate: patch.autoCheckUpdate ?? null,
    skippedUpdateVersion: patch.skippedUpdateVersion ?? null,
    debugLogging: patch.debugLogging ?? null,
  }
}

export const settingsApi: SettingsPort = {
  async getSettings(): Promise<Settings> {
    return normalizeSettings(await SettingsAPI.Get())
  },

  async updateSettings(patch: SettingsPatch): Promise<Settings> {
    return normalizeSettings(await SettingsAPI.Update(toNativePatch(patch)))
  },

  subscribeSettingsChanged(listener: (next: Settings) => void): () => void {
    return Events.On(SETTINGS_CHANGED_EVENT, (ev) => {
      const data = ev?.data
      if (!data || typeof data !== 'object') return
      listener(normalizeSettings(data))
    })
  },
}
