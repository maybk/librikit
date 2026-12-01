import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { emitPreviewSettingsChanged, resetPreviewSettings } from '@/api/preview/settings'
import { settingsApi } from '@/api/settings'
import { createDefaultSettings } from '@/domain/settings'
import { useNoticeStore } from '@/stores/useNoticeStore'
import { useSettingsStore } from '@/stores/useSettingsStore'
import type { Settings } from '@/types/settings'

describe('settings save queue and cross-window revision guard', () => {
  beforeEach(async () => {
    vi.restoreAllMocks()
    resetPreviewSettings()
    useNoticeStore().dismiss()
    const settings = useSettingsStore()
    settings.resetSettingsState()
    await settings.loadSettings()
  })

  afterEach(() => {
    vi.restoreAllMocks()
    useNoticeStore().dismiss()
    useSettingsStore().resetSettingsState()
  })

  it('keeps a later queued change when an earlier save fails', async () => {
    const settings = useSettingsStore()
    await settings.saveSettings({ theme: 'light', accent: 'kit' })

    let rejectFirst!: (reason: Error) => void
    vi.spyOn(settingsApi, 'updateSettings').mockImplementationOnce(
      () =>
        new Promise((_, reject) => {
          rejectFirst = reject
        }),
    )

    const first = settings.saveSettings({ theme: 'dark' })
    const second = settings.saveSettings({ accent: 'ink' })
    expect(settings.settings.theme).toBe('dark')
    expect(settings.settings.accent).toBe('ink')
    expect(settings.isSaving).toBe(true)

    await vi.waitFor(() => expect(rejectFirst).toBeDefined())
    rejectFirst(new Error('first save failed'))

    expect(await first).toBe(false)
    expect(await second).toBe(true)
    expect(settings.settings.theme).toBe('light')
    expect(settings.settings.accent).toBe('ink')
    expect(settings.isSaving).toBe(false)
  })

  it('syncs cross-window settings:changed events by monotonic revision and keeps skippedUpdateVersion silent', async () => {
    const notice = useNoticeStore()
    const settings = useSettingsStore()
    settings.startWatching()

    try {
      const base = createDefaultSettings()
      emitPreviewSettingsChanged({
        ...base,
        revision: 10,
        theme: 'dark',
        accent: 'pine',
        skippedUpdateVersion: '0.2.0',
      })
      expect(settings.settings.theme).toBe('dark')
      expect(settings.settings.accent).toBe('pine')
      expect(settings.settings.skippedUpdateVersion).toBe('0.2.0')

      // Stale revision from out-of-order IPC event must be ignored
      emitPreviewSettingsChanged({
        ...base,
        revision: 9,
        theme: 'light',
        skippedUpdateVersion: '',
      })
      expect(settings.settings.theme).toBe('dark')
      expect(settings.settings.skippedUpdateVersion).toBe('0.2.0')

      // Persisting skippedUpdateVersion does not emit a toast
      notice.dismiss()
      await settings.saveSettings({ skippedUpdateVersion: '0.3.0' })
      expect(settings.settings.skippedUpdateVersion).toBe('0.3.0')
      expect(notice.notices).toHaveLength(0)

      // loadSettings hydrates newer snapshot and suppresses error toast when notify: false
      vi.spyOn(settingsApi, 'getSettings').mockResolvedValueOnce({
        ...base,
        revision: 20,
        accent: 'ink',
      })
      await settings.loadSettings({ notify: false })
      expect(settings.settings.accent).toBe('ink')

      vi.spyOn(settingsApi, 'getSettings').mockRejectedValueOnce(new Error('offline'))
      await settings.loadSettings({ notify: false })
      expect(notice.notices).toHaveLength(0)
    } finally {
      settings.stopWatching()
    }
  })

  it('ignores a stale saveSettings RPC snapshot when a newer cross-window settings:changed arrived first', async () => {
    const settings = useSettingsStore()
    settings.startWatching()

    try {
      const base = createDefaultSettings()
      let resolveSave!: (result: Settings) => void
      vi.spyOn(settingsApi, 'updateSettings').mockImplementationOnce(
        () =>
          new Promise((resolve) => {
            resolveSave = resolve
          }),
      )

      const saving = settings.saveSettings({ autoCheckUpdate: false })
      await vi.waitFor(() => expect(resolveSave).toBeDefined())

      // Newer cross-window event (revision 12) arrives before our revision 11 RPC resolves
      emitPreviewSettingsChanged({
        ...base,
        revision: 12,
        autoCheckUpdate: true,
        skippedUpdateVersion: '0.2.0',
      })

      resolveSave({
        ...base,
        revision: 11,
        autoCheckUpdate: false,
        skippedUpdateVersion: '',
      })

      expect(await saving).toBe(true)
      expect(settings.settings.skippedUpdateVersion).toBe('0.2.0')
      expect(settings.settings.autoCheckUpdate).toBe(true)
    } finally {
      settings.stopWatching()
    }
  })

  it('replaces repeated save errors in the settings:save slot and dismisses them once a subsequent save succeeds', async () => {
    const settings = useSettingsStore()
    const notice = useNoticeStore()
    notice.dismiss()

    vi.spyOn(settingsApi, 'updateSettings')
      .mockRejectedValueOnce(new Error('disk full 1'))
      .mockRejectedValueOnce(new Error('disk full 2'))

    expect(await settings.saveSettings({ theme: 'dark' })).toBe(false)
    expect(await settings.saveSettings({ accent: 'ink' })).toBe(false)
    const saveNotices = notice.notices.filter((n) => n.replaceKey === 'settings:save')
    expect(saveNotices).toHaveLength(1)
    expect(saveNotices[0]?.message).toContain('disk full 2')

    expect(await settings.saveSettings({ theme: 'light' })).toBe(true)
    expect(notice.notices.some((n) => n.replaceKey === 'settings:save')).toBe(false)
  })
})
