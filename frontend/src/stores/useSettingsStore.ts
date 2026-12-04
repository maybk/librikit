import { computed, onScopeDispose, ref } from 'vue'
import { defineStore } from 'pinia'
import { settingsApi } from '@/api/settings'
import { createDefaultSettings } from '@/domain/settings'
import { t } from '@/lib/i18n'
import { useAppearanceStore } from '@/stores/useAppearanceStore'
import { useNoticeStore } from '@/stores/useNoticeStore'
import type { Settings, SettingsPatch } from '@/types/settings'

function cloneSettings(input: Settings): Settings {
  return {
    ...input,
    defaultOutput: { ...input.defaultOutput },
    reading: { ...input.reading },
  }
}

function mergeSettingsPatch(base: Settings, patch: SettingsPatch): Settings {
  return {
    ...base,
    ...patch,
    defaultOutput: patch.defaultOutput ? { ...patch.defaultOutput } : { ...base.defaultOutput },
    reading: patch.reading ? { ...base.reading, ...patch.reading } : { ...base.reading },
  }
}

const SETTINGS_SAVE_NOTICE_KEY = 'settings:save'

export const useSettingsStore = defineStore('settings', () => {
  const appearanceStore = useAppearanceStore()
  const noticeStore = useNoticeStore()

  const settings = ref<Settings>(createDefaultSettings())
  const loaded = ref(false)
  const pendingCount = ref(0)
  const isSaving = computed(() => pendingCount.value > 0)

  let settingsQueue: Promise<boolean> = Promise.resolve(true)
  let confirmedBaseline: Settings | undefined
  const pendingChanges: SettingsPatch[] = []
  let lastSettingsRevision = 0
  let unsubscribeChanged: (() => void) | null = null

  const applyProjected = (next: Settings) => {
    const cloned = cloneSettings(next)
    settings.value = cloned
    appearanceStore.setAppearance(cloned.theme, cloned.accent, cloned.language, cloned.reading)
  }

  const projectPendingChanges = () => {
    if (!confirmedBaseline) return
    const projected = pendingChanges.reduce<Settings>(mergeSettingsPatch, confirmedBaseline)
    applyProjected(projected)
  }

  const commitSettings = (next: Settings) => {
    if (pendingChanges.length > 0 && confirmedBaseline) {
      confirmedBaseline = cloneSettings(next)
      projectPendingChanges()
      return
    }
    applyProjected(next)
  }

  const applySettings = (next: Settings) => {
    const nextRev = next.revision ?? 0
    if (nextRev > lastSettingsRevision) {
      lastSettingsRevision = nextRev
    }
    commitSettings(next)
  }

  const applyIncomingSettings = (next: Settings, allowSameRevision = false) => {
    const nextRev = next.revision ?? 0
    if (nextRev > 0) {
      if (allowSameRevision ? nextRev < lastSettingsRevision : nextRev <= lastSettingsRevision) {
        return
      }
      lastSettingsRevision = nextRev
    }
    commitSettings(next)
  }

  const loadSettings = async (options?: { notify?: boolean }) => {
    try {
      const next = await settingsApi.getSettings()
      applyIncomingSettings(next, true)
      loaded.value = true
    } catch (err) {
      if (options?.notify !== false) {
        noticeStore.showError(err, t('notices.loadSettingsFailed'))
      }
    }
  }

  const startWatching = () => {
    unsubscribeChanged ??= settingsApi.subscribeSettingsChanged((next) => {
      applyIncomingSettings(next)
      loaded.value = true
    })
  }

  const stopWatching = () => {
    unsubscribeChanged?.()
    unsubscribeChanged = null
  }

  onScopeDispose(stopWatching)

  const saveSettings = (patch: SettingsPatch): Promise<boolean> => {
    if (pendingChanges.length === 0) {
      confirmedBaseline = cloneSettings(settings.value)
    }
    pendingChanges.push(patch)
    pendingCount.value += 1
    projectPendingChanges()

    const task = async (): Promise<boolean> => {
      try {
        const saved = await settingsApi.updateSettings(patch)
        const nextRev = saved.revision ?? 0
        const isStaleSnapshot = nextRev > 0 && nextRev < lastSettingsRevision
        if (nextRev > lastSettingsRevision) {
          lastSettingsRevision = nextRev
        }
        if (!isStaleSnapshot) {
          confirmedBaseline = cloneSettings(saved)
        }
        noticeStore.dismissByKey(SETTINGS_SAVE_NOTICE_KEY)
        return true
      } catch (err) {
        noticeStore.showError(err, {
          title: t('notices.saveSettingsFailed'),
          replaceKey: SETTINGS_SAVE_NOTICE_KEY,
        })
        return false
      } finally {
        const index = pendingChanges.indexOf(patch)
        if (index >= 0) pendingChanges.splice(index, 1)
        pendingCount.value = Math.max(0, pendingCount.value - 1)
        projectPendingChanges()
        if (pendingChanges.length === 0) confirmedBaseline = undefined
      }
    }

    settingsQueue = settingsQueue.then(task, task)
    return settingsQueue
  }

  const resetSettingsState = () => {
    stopWatching()
    settings.value = createDefaultSettings()
    loaded.value = false
    pendingCount.value = 0
    pendingChanges.length = 0
    confirmedBaseline = undefined
    lastSettingsRevision = 0
    settingsQueue = Promise.resolve(true)
  }

  return {
    settings,
    loaded,
    isSaving,
    applySettings,
    loadSettings,
    saveSettings,
    startWatching,
    stopWatching,
    resetSettingsState,
  }
})
