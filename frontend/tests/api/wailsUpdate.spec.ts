import { beforeEach, describe, expect, it, vi } from 'vite-plus/test'

const native = vi.hoisted(() => ({
  state: vi.fn(),
  openWindow: vi.fn(),
  check: vi.fn(),
  download: vi.fn(),
  cancel: vi.fn(),
  install: vi.fn(),
  openRelease: vi.fn(),
  getSettings: vi.fn(),
  updateSettings: vi.fn(),
  on: vi.fn(),
  off: vi.fn(),
}))

vi.mock('@wailsio/runtime', () => ({
  Dialogs: {},
  Events: { On: native.on },
}))
vi.mock('@bindings/librikit/internal/api/updateapi', () => ({
  State: native.state,
  OpenWindow: native.openWindow,
  Check: native.check,
  Download: native.download,
  Cancel: native.cancel,
  Install: native.install,
  OpenRelease: native.openRelease,
}))
vi.mock('@bindings/librikit/internal/api/settingsapi', () => ({
  Get: native.getSettings,
  Update: native.updateSettings,
}))

import { settingsApi } from '@/api/wails/settings'
import { updateApi } from '@/api/wails/update'

describe('wails update and settings sync native adapters', () => {
  beforeEach(() => vi.resetAllMocks())

  it('forwards UpdateAPI RPCs and normalizes release info, noRelease, and state snapshots', async () => {
    native.state.mockResolvedValue({
      revision: 3,
      phase: 'ready',
      info: {
        hasUpdate: true,
        currentVersion: '0.1.0',
        latestVersion: '0.2.0',
        releaseUrl: '',
        canSelfUpdate: true,
      },
      progress: {
        stage: 'ready',
        downloadedBytes: 1024,
        totalBytes: 1024,
        percent: 100,
      },
    })
    const snapshot = await updateApi.getState()
    expect(snapshot).toMatchObject({
      revision: 3,
      phase: 'ready',
      info: {
        hasUpdate: true,
        latestVersion: '0.2.0',
        releaseUrl: 'https://github.com/maybk/librikit/releases',
        canSelfUpdate: true,
      },
      progress: { stage: 'ready', percent: 100 },
    })

    native.check.mockResolvedValueOnce({
      hasUpdate: false,
      noPublishedRelease: true,
      currentVersion: '0.2.0',
      latestVersion: '',
      canSelfUpdate: false,
    })
    const noRelease = await updateApi.check()
    expect(noRelease.noPublishedRelease).toBe(true)
    expect(noRelease.latestVersion).toBe('')

    await updateApi.openWindow()
    await updateApi.download()
    native.cancel.mockResolvedValueOnce(true)
    expect(await updateApi.cancel()).toBe(true)
    await updateApi.install()
    await updateApi.openRelease('v0.2.0')

    expect(native.openWindow).toHaveBeenCalledOnce()
    expect(native.download).toHaveBeenCalledOnce()
    expect(native.install).toHaveBeenCalledOnce()
    expect(native.openRelease).toHaveBeenCalledWith('v0.2.0')
  })

  it('subscribes to update:state and settings:changed with safe fallback normalization', async () => {
    native.on.mockReturnValue(native.off)
    const updateListener = vi.fn()
    const offUpdate = updateApi.subscribeState(updateListener)
    expect(native.on).toHaveBeenCalledWith('update:state', expect.any(Function))
    native.on.mock.calls[0]![1]({
      data: {
        revision: 7,
        phase: 'unknown-phase',
        progress: { stage: 'unknown-stage', downloadedBytes: 10, totalBytes: 100, percent: 10 },
      },
    })
    expect(updateListener).toHaveBeenCalledWith({
      revision: 7,
      phase: 'idle',
      info: null,
      progress: { stage: 'preparing', downloadedBytes: 10, totalBytes: 100, percent: 10 },
      error: '',
    })
    offUpdate()
    expect(native.off).toHaveBeenCalledOnce()

    native.getSettings.mockResolvedValue({
      revision: 5,
      theme: 'dark',
      accent: 'ink',
      language: 'en-US',
      closeAction: 'tray',
      defaultOutput: { mode: 'beside', path: '' },
      conflict: 'rename',
      defaultRecipe: 'builtin:default',
      taskConcurrency: 2,
      autoCheckUpdate: true,
      skippedUpdateVersion: '0.2.0',
      debugLogging: false,
    })
    expect(await settingsApi.getSettings()).toMatchObject({
      revision: 5,
      theme: 'dark',
      accent: 'ink',
      language: 'en-US',
      skippedUpdateVersion: '0.2.0',
    })

    native.updateSettings.mockResolvedValueOnce({
      revision: 6,
      theme: 'dark',
      accent: 'ink',
      language: 'en-US',
      closeAction: 'tray',
      defaultOutput: { mode: 'beside', path: '' },
      conflict: 'rename',
      defaultRecipe: 'builtin:default',
      taskConcurrency: 2,
      autoCheckUpdate: true,
      skippedUpdateVersion: '0.3.0',
      debugLogging: false,
    })
    await settingsApi.updateSettings({ skippedUpdateVersion: '0.3.0' })
    expect(native.updateSettings).toHaveBeenCalledWith(
      expect.objectContaining({ skippedUpdateVersion: '0.3.0' }),
    )

    const settingsListener = vi.fn()
    const offSettings = settingsApi.subscribeSettingsChanged(settingsListener)
    expect(native.on).toHaveBeenLastCalledWith('settings:changed', expect.any(Function))
    native.on.mock.calls[1]![1]({
      data: {
        revision: 7,
        theme: 'light',
        accent: 'pine',
        language: 'zh-CN',
        closeAction: 'tray',
        defaultOutput: { mode: 'beside', path: '' },
        conflict: 'rename',
        defaultRecipe: 'builtin:default',
        taskConcurrency: 2,
        autoCheckUpdate: true,
        skippedUpdateVersion: '0.4.0',
        debugLogging: false,
      },
    })
    expect(settingsListener).toHaveBeenCalledWith(
      expect.objectContaining({ revision: 7, accent: 'pine', skippedUpdateVersion: '0.4.0' }),
    )
    offSettings()
    expect(native.off).toHaveBeenCalledTimes(2)
  })
})
