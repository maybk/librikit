import { afterEach, describe, expect, it } from 'vite-plus/test'
import {
  createInitialUpdateState,
  isDownloadingUpdatePhase,
  isLockedUpdatePhase,
  isProgressUpdatePhase,
  isSkippedUpdateVersion,
  normalizeUpdateVersion,
} from '@/domain/update'
import { setAppLanguage } from '@/lib/i18n'
import { buildUpdateActionViewModel, buildUpdateViewModel } from '@/presentation/update'
import type { UpdateInfo } from '@/types/update'

const sampleRelease: UpdateInfo = {
  hasUpdate: true,
  currentVersion: '0.1.0',
  latestVersion: '0.2.0',
  releaseUrl: 'https://github.com/maybk/librikit/releases/tag/v0.2.0',
  assetSize: 20 * 1024 * 1024,
  canSelfUpdate: true,
}

afterEach(() => {
  setAppLanguage('zh-CN')
})

describe('update domain and presentation view models', () => {
  it('classifies update phases and skipped versions deterministically', () => {
    expect(createInitialUpdateState()).toEqual({
      revision: 0,
      phase: 'idle',
      info: null,
      progress: null,
      error: '',
    })

    expect(isLockedUpdatePhase('downloading')).toBe(true)
    expect(isLockedUpdatePhase('verifying')).toBe(true)
    expect(isLockedUpdatePhase('installing')).toBe(true)
    expect(isLockedUpdatePhase('available')).toBe(false)
    expect(isLockedUpdatePhase('ready')).toBe(false)
    expect(isLockedUpdatePhase('noRelease')).toBe(false)

    expect(isDownloadingUpdatePhase('downloading')).toBe(true)
    expect(isDownloadingUpdatePhase('verifying')).toBe(true)
    expect(isDownloadingUpdatePhase('ready')).toBe(false)

    expect(isProgressUpdatePhase('downloading')).toBe(true)
    expect(isProgressUpdatePhase('verifying')).toBe(true)
    expect(isProgressUpdatePhase('ready')).toBe(true)
    expect(isProgressUpdatePhase('installing')).toBe(true)
    expect(isProgressUpdatePhase('available')).toBe(false)

    expect(normalizeUpdateVersion(' v0.2.0 ')).toBe('0.2.0')
    expect(normalizeUpdateVersion('V1.0.0')).toBe('1.0.0')
    expect(normalizeUpdateVersion('')).toBe('')

    expect(isSkippedUpdateVersion('available', 'v0.2.0', '0.2.0')).toBe(true)
    expect(isSkippedUpdateVersion('available', '0.2.0-RC.1', 'v0.2.0-rc.1')).toBe(true)
    expect(isSkippedUpdateVersion('available', '0.3.0', '0.2.0')).toBe(false)
    // 跳过版本仅作用于 available 阶段，不影响已下载就绪或下载中
    expect(isSkippedUpdateVersion('ready', '0.2.0', '0.2.0')).toBe(false)
    expect(isSkippedUpdateVersion('downloading', '0.2.0', '0.2.0')).toBe(false)
  })

  it('builds UpdateActionViewModel across all 10 update phases in zh-CN and en-US', () => {
    setAppLanguage('zh-CN')
    const base = {
      phase: 'idle' as const,
      updateInfo: null,
      isChecking: false,
      upToDateFeedback: false,
    }

    expect(buildUpdateActionViewModel(base)).toEqual({
      state: 'idle',
      label: '检查更新',
      disabled: false,
      busy: false,
      opensUpdater: false,
    })
    expect(buildUpdateActionViewModel({ ...base, phase: 'checking' })).toEqual({
      state: 'checking',
      label: '正在检查…',
      disabled: true,
      busy: true,
      opensUpdater: false,
    })
    expect(
      buildUpdateActionViewModel({ ...base, phase: 'upToDate', upToDateFeedback: true }),
    ).toEqual({
      state: 'up-to-date',
      label: '已是最新版本',
      disabled: true,
      busy: false,
      opensUpdater: false,
    })
    expect(buildUpdateActionViewModel({ ...base, phase: 'noRelease' })).toEqual({
      state: 'idle',
      label: '检查更新',
      disabled: false,
      busy: false,
      opensUpdater: false,
    })
    expect(
      buildUpdateActionViewModel({ ...base, phase: 'available', updateInfo: sampleRelease }),
    ).toEqual({
      state: 'available',
      label: '新版本 v0.2.0',
      disabled: false,
      busy: false,
      opensUpdater: true,
    })
    expect(
      buildUpdateActionViewModel({ ...base, phase: 'downloading', updateInfo: sampleRelease }),
    ).toEqual({
      state: 'downloading',
      label: '正在下载…',
      disabled: false,
      busy: true,
      opensUpdater: true,
    })
    expect(
      buildUpdateActionViewModel({ ...base, phase: 'verifying', updateInfo: sampleRelease }),
    ).toEqual({
      state: 'downloading',
      label: '正在下载…',
      disabled: false,
      busy: true,
      opensUpdater: true,
    })
    expect(
      buildUpdateActionViewModel({ ...base, phase: 'ready', updateInfo: sampleRelease }),
    ).toEqual({
      state: 'ready',
      label: '安装 v0.2.0',
      disabled: false,
      busy: false,
      opensUpdater: true,
    })
    expect(
      buildUpdateActionViewModel({ ...base, phase: 'installing', updateInfo: sampleRelease }),
    ).toEqual({
      state: 'installing',
      label: '正在安装…',
      disabled: false,
      busy: true,
      opensUpdater: true,
    })

    setAppLanguage('en-US')
    expect(
      buildUpdateActionViewModel({ ...base, phase: 'upToDate', upToDateFeedback: true }).label,
    ).toBe('Up to date')
    expect(
      buildUpdateActionViewModel({ ...base, phase: 'available', updateInfo: sampleRelease }).label,
    ).toBe('New v0.2.0')
    expect(
      buildUpdateActionViewModel({ ...base, phase: 'downloading', updateInfo: sampleRelease })
        .label,
    ).toBe('Downloading…')
    expect(
      buildUpdateActionViewModel({ ...base, phase: 'ready', updateInfo: sampleRelease }).label,
    ).toBe('Install v0.2.0')
    expect(
      buildUpdateActionViewModel({ ...base, phase: 'installing', updateInfo: sampleRelease }).label,
    ).toBe('Installing…')
  })

  it('builds UpdateViewModel across available, downloading, verifying, ready, and restarting stages', () => {
    setAppLanguage('zh-CN')
    const dl = buildUpdateViewModel({
      phase: 'downloading',
      updateInfo: sampleRelease,
      progress: {
        stage: 'downloading',
        downloadedBytes: 10 * 1024 * 1024,
        totalBytes: 20 * 1024 * 1024,
        percent: 50,
      },
      hasRunningTasks: false,
    })
    expect(dl).toMatchObject({
      title: '正在下载更新…',
      metaText: '10.0 MB / 20.0 MB',
      progressPercent: 50,
      isIndeterminate: false,
      isLocked: true,
    })

    const readyActive = buildUpdateViewModel({
      phase: 'ready',
      updateInfo: sampleRelease,
      progress: {
        stage: 'ready',
        downloadedBytes: 20 * 1024 * 1024,
        totalBytes: 20 * 1024 * 1024,
        percent: 100,
      },
      hasRunningTasks: true,
    })
    expect(readyActive).toMatchObject({
      title: '可以开始安装了',
      metaText: '将自动暂停当前任务',
      progressPercent: 100,
      isIndeterminate: false,
      isLocked: false,
    })

    const readyIdle = buildUpdateViewModel({
      phase: 'ready',
      updateInfo: sampleRelease,
      progress: {
        stage: 'ready',
        downloadedBytes: 20 * 1024 * 1024,
        totalBytes: 20 * 1024 * 1024,
        percent: 100,
      },
      hasRunningTasks: false,
    })
    expect(readyIdle).toMatchObject({
      title: '可以开始安装了',
      metaText: '',
      progressPercent: 100,
      isIndeterminate: false,
      isLocked: false,
    })

    setAppLanguage('en-US')
    const readyActiveEn = buildUpdateViewModel({
      phase: 'ready',
      updateInfo: sampleRelease,
      progress: {
        stage: 'ready',
        downloadedBytes: 20 * 1024 * 1024,
        totalBytes: 20 * 1024 * 1024,
        percent: 100,
      },
      hasRunningTasks: true,
    })
    expect(readyActiveEn).toMatchObject({
      title: 'Ready to Install',
      metaText: 'Active tasks will pause',
      isLocked: false,
    })

    const restarting = buildUpdateViewModel({
      phase: 'installing',
      updateInfo: sampleRelease,
      progress: {
        stage: 'restarting',
        downloadedBytes: 20 * 1024 * 1024,
        totalBytes: 20 * 1024 * 1024,
        percent: 100,
      },
      hasRunningTasks: false,
    })
    expect(restarting).toMatchObject({
      title: 'Restarting App…',
      metaText: 'Please wait',
      isIndeterminate: true,
      isLocked: true,
    })
  })
})
