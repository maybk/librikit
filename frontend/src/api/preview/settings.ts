import type { SettingsPort } from '@/api/ports'
import { createDefaultSettings } from '@/domain/settings'
import { normalizeUpdateVersion } from '@/domain/update'
import type { Settings, SettingsPatch } from '@/types/settings'

const listeners = new Set<(next: Settings) => void>()
let settingsRevision = 0
let currentSettings: Settings = createDefaultSettings()

function cloneSettings(input: Settings): Settings {
  return {
    ...input,
    defaultOutput: { ...input.defaultOutput },
    reading: { ...input.reading },
  }
}

export function emitPreviewSettingsChanged(next: Settings): void {
  const snapshot = cloneSettings(next)
  currentSettings = snapshot
  if (typeof snapshot.revision === 'number' && snapshot.revision > settingsRevision) {
    settingsRevision = snapshot.revision
  }
  for (const listener of listeners) {
    listener(cloneSettings(snapshot))
  }
}

export function resetPreviewSettings(): void {
  settingsRevision = 0
  currentSettings = createDefaultSettings()
}

export const settingsApi: SettingsPort = {
  async getSettings(): Promise<Settings> {
    return cloneSettings(currentSettings)
  },

  async updateSettings(patch: SettingsPatch): Promise<Settings> {
    if (patch.defaultRecipe !== undefined && !patch.defaultRecipe.trim()) {
      throw new Error(
        JSON.stringify({
          code: 'invalid_config',
          message: 'default recipe id must not be empty',
        }),
      )
    }
    settingsRevision += 1
    currentSettings = {
      ...currentSettings,
      ...patch,
      defaultRecipe:
        patch.defaultRecipe !== undefined
          ? patch.defaultRecipe.trim()
          : currentSettings.defaultRecipe,
      revision: settingsRevision,
      skippedUpdateVersion:
        patch.skippedUpdateVersion !== undefined
          ? normalizeUpdateVersion(patch.skippedUpdateVersion)
          : currentSettings.skippedUpdateVersion,
      defaultOutput: patch.defaultOutput
        ? { ...patch.defaultOutput }
        : { ...currentSettings.defaultOutput },
      reading: patch.reading
        ? { ...currentSettings.reading, ...patch.reading }
        : { ...currentSettings.reading },
    }
    const snapshot = cloneSettings(currentSettings)
    for (const listener of listeners) {
      listener(cloneSettings(snapshot))
    }
    return snapshot
  },

  subscribeSettingsChanged(listener: (next: Settings) => void): () => void {
    listeners.add(listener)
    return () => {
      listeners.delete(listener)
    }
  },
}
