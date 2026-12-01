import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { resetPreviewSettings } from '@/api/preview/settings'
import { emitPreviewUpdateState, resetPreviewUpdateState } from '@/api/preview/update'
import { updateApi } from '@/api/update'
import { useNoticeStore } from '@/stores/useNoticeStore'
import { useSettingsStore } from '@/stores/useSettingsStore'
import { useUpdateStore } from '@/stores/useUpdateStore'
import type { UpdateInfo } from '@/types/update'

const releaseInfo: UpdateInfo = {
  hasUpdate: true,
  currentVersion: '0.1.0',
  latestVersion: '0.2.0',
  releaseUrl: 'https://github.com/maybk/librikit/releases/tag/v0.2.0',
  assetName: 'librikit-0.2.0-macos-arm64.dmg',
  assetSize: 20 * 1024 * 1024,
  canSelfUpdate: true,
}

describe('useUpdateStore', () => {
  beforeEach(async () => {
    vi.restoreAllMocks()
    resetPreviewSettings()
    resetPreviewUpdateState()
    useNoticeStore().dismiss()
    const settingsStore = useSettingsStore()
    settingsStore.resetSettingsState()
    await settingsStore.loadSettings()
    useUpdateStore().reset()
  })

  afterEach(() => {
    vi.useRealTimers()
    useUpdateStore().reset()
  })

  it('deduplicates concurrent checks, opens updater on update, shows info toast on noRelease, and triggers 2.5s feedback on upToDate', async () => {
    const store = useUpdateStore()
    const noticeStore = useNoticeStore()
    const openSpy = vi.spyOn(updateApi, 'openWindow').mockResolvedValue(undefined)

    let resolveCheck!: (info: UpdateInfo) => void
    const checkSpy = vi.spyOn(updateApi, 'check').mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          resolveCheck = resolve
        }),
    )
    vi.spyOn(updateApi, 'getState').mockResolvedValueOnce({
      revision: 2,
      phase: 'available',
      info: releaseInfo,
      progress: null,
      error: '',
    })

    const p1 = store.check({ inline: true })
    const p2 = store.check({ inline: true })
    expect(store.isChecking).toBe(true)
    resolveCheck(releaseInfo)
    await Promise.all([p1, p2])

    expect(checkSpy).toHaveBeenCalledTimes(1)
    expect(openSpy).toHaveBeenCalledOnce()
    expect(store.phase).toBe('available')
    expect(store.hasUpdateBadge).toBe(true)

    // No published release uses unified info toast instead of button up-to-date confirmation
    const noReleaseInfo: UpdateInfo = {
      hasUpdate: false,
      noPublishedRelease: true,
      currentVersion: '0.1.0',
      latestVersion: '',
      releaseUrl: '',
      canSelfUpdate: false,
    }
    vi.spyOn(updateApi, 'check').mockResolvedValueOnce(noReleaseInfo)
    vi.spyOn(updateApi, 'getState').mockResolvedValueOnce({
      revision: 3,
      phase: 'noRelease',
      info: noReleaseInfo,
      progress: null,
      error: '',
    })
    await store.check({ inline: true })
    expect(store.upToDateFeedback).toBe(false)
    expect(noticeStore.notices[0]).toMatchObject({
      tone: 'info',
      message: '当前暂无已发布版本',
      replaceKey: 'update:check',
    })

    // Up to date sets temporary 2.5s feedback and automatically dismisses stale update:check notice
    vi.useFakeTimers()
    const upToDateInfo: UpdateInfo = {
      hasUpdate: false,
      currentVersion: '0.1.0',
      latestVersion: '0.1.0',
      releaseUrl: '',
      canSelfUpdate: false,
    }
    vi.spyOn(updateApi, 'check').mockResolvedValueOnce(upToDateInfo)
    vi.spyOn(updateApi, 'getState').mockResolvedValueOnce({
      revision: 4,
      phase: 'upToDate',
      info: upToDateInfo,
      progress: null,
      error: '',
    })
    await store.check({ inline: true })
    expect(store.upToDateFeedback).toBe(true)
    expect(noticeStore.notices).toHaveLength(0)

    vi.advanceTimersByTime(2500)
    expect(store.upToDateFeedback).toBe(false)

    // Check failure surfaces unified error toast
    vi.spyOn(updateApi, 'check').mockRejectedValueOnce(new Error('network down'))
    await store.check({ inline: true })
    expect(noticeStore.notices[0]?.tone).toBe('error')
  })

  it('guards out-of-order state revisions and handles skip, download, cancel, install, and release links', async () => {
    const store = useUpdateStore()
    const settingsStore = useSettingsStore()
    const noticeStore = useNoticeStore()
    store.startWatching()

    emitPreviewUpdateState({
      revision: 5,
      phase: 'available',
      info: releaseInfo,
      progress: null,
      error: '',
    })
    emitPreviewUpdateState({
      revision: 4,
      phase: 'idle',
      info: null,
      progress: null,
      error: '',
    })
    expect(store.phase).toBe('available')
    expect(store.state.revision).toBe(5)

    // Skip hides badge silently (no toast) while keeping hasUpdate = true
    expect(await store.skip()).toBe(true)
    expect(settingsStore.settings.skippedUpdateVersion).toBe('0.2.0')
    expect(store.isSkipped).toBe(true)
    expect(store.hasUpdate).toBe(true)
    expect(store.hasUpdateBadge).toBe(false)
    expect(noticeStore.notices).toHaveLength(0)

    // Starting download on a skipped version clears skippedUpdateVersion automatically
    const dlSpy = vi.spyOn(updateApi, 'download').mockImplementationOnce(async () => {
      emitPreviewUpdateState({
        revision: 6,
        phase: 'downloading',
        info: releaseInfo,
        progress: {
          stage: 'downloading',
          downloadedBytes: 512,
          totalBytes: 1024,
          percent: 50,
        },
        error: '',
      })
    })
    await store.download()
    expect(dlSpy).toHaveBeenCalledOnce()
    expect(settingsStore.settings.skippedUpdateVersion).toBe('')
    expect(store.isLocked).toBe(true)

    // Cancel resets isCanceling if backend reports false
    vi.spyOn(updateApi, 'cancel').mockResolvedValueOnce(false)
    await store.cancel()
    expect(store.isCanceling).toBe(false)

    // Elevation cancel during install surfaces warning toast
    emitPreviewUpdateState({
      revision: 7,
      phase: 'ready',
      info: releaseInfo,
      progress: {
        stage: 'ready',
        downloadedBytes: 1024,
        totalBytes: 1024,
        percent: 100,
      },
      error: '',
    })
    vi.spyOn(updateApi, 'install').mockRejectedValueOnce({
      code: 'elevation_cancelled',
      message: '已取消系统授权',
    })
    await store.install()
    expect(noticeStore.notices[0]).toMatchObject({
      tone: 'warn',
      message: '已取消系统授权',
    })

    // Whitelisted release tag opening
    const openReleaseSpy = vi.spyOn(updateApi, 'openRelease').mockResolvedValue(undefined)
    expect(await store.openRelease()).toBe(true)
    expect(openReleaseSpy).toHaveBeenCalledWith('v0.2.0')

    noticeStore.dismiss()
    expect(await store.openRelease('https://evil.example/v0.2.0')).toBe(false)
    expect(noticeStore.notices[0]?.tone).toBe('error')
  })
})
