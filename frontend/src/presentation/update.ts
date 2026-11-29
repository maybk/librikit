import { isLockedUpdatePhase, normalizeUpdateVersion } from '@/domain/update'
import { t } from '@/lib/i18n'
import type { UpdateInfo, UpdatePhase, UpdateProgress } from '@/types/update'
import { formatBytes } from '@/utils/format'

export type UpdateActionState =
  | 'idle'
  | 'checking'
  | 'up-to-date'
  | 'available'
  | 'downloading'
  | 'ready'
  | 'installing'

export interface UpdateActionViewModel {
  state: UpdateActionState
  label: string
  disabled: boolean
  busy: boolean
  opensUpdater: boolean
}

export function buildUpdateActionViewModel(input: {
  phase: UpdatePhase
  updateInfo: UpdateInfo | null
  isChecking: boolean
  upToDateFeedback: boolean
}): UpdateActionViewModel {
  const latestVersion = normalizeUpdateVersion(input.updateInfo?.latestVersion)

  switch (input.phase) {
    case 'installing':
      return {
        state: 'installing',
        label: t('settings.about.installingBtn'),
        disabled: false,
        busy: true,
        opensUpdater: true,
      }
    case 'downloading':
    case 'verifying':
      return {
        state: 'downloading',
        label: t('settings.about.downloadingBtn'),
        disabled: false,
        busy: true,
        opensUpdater: true,
      }
    case 'ready':
      return {
        state: 'ready',
        label: latestVersion
          ? t('settings.about.installVersionBtn', { version: latestVersion })
          : t('settings.about.installUpdateBtn'),
        disabled: false,
        busy: false,
        opensUpdater: true,
      }
    case 'available':
      return {
        state: 'available',
        label: latestVersion
          ? t('settings.about.newVersionBtn', { version: latestVersion })
          : t('settings.about.viewUpdateBtn'),
        disabled: false,
        busy: false,
        opensUpdater: true,
      }
  }

  if (input.isChecking || input.phase === 'checking') {
    return {
      state: 'checking',
      label: t('settings.about.checkingBtn'),
      disabled: true,
      busy: true,
      opensUpdater: false,
    }
  }
  if (input.upToDateFeedback) {
    return {
      state: 'up-to-date',
      label: t('settings.about.upToDate'),
      disabled: true,
      busy: false,
      opensUpdater: false,
    }
  }
  return {
    state: 'idle',
    label: t('settings.about.checkUpdates'),
    disabled: false,
    busy: false,
    opensUpdater: false,
  }
}

export interface UpdateViewModel {
  title: string
  description: string
  metaText: string
  progressPercent: number
  isIndeterminate: boolean
  isLocked: boolean
}

export function buildUpdateViewModel(input: {
  phase: UpdatePhase
  updateInfo: UpdateInfo | null
  progress: UpdateProgress | null
  hasRunningTasks: boolean
}): UpdateViewModel {
  const { phase, updateInfo, progress, hasRunningTasks } = input
  const canSelfUpdate = Boolean(updateInfo?.canSelfUpdate)
  const isLocked = isLockedUpdatePhase(phase)

  const rawTotal = progress?.totalBytes || updateInfo?.assetSize || 0
  const totalBytes = Number.isFinite(rawTotal) && rawTotal > 0 ? rawTotal : 0
  const rawDownloaded = progress?.downloadedBytes ?? 0
  const downloadedBytes = Number.isFinite(rawDownloaded) && rawDownloaded > 0 ? rawDownloaded : 0

  const rawPct = progress?.percent ?? 0
  const progressPercent =
    phase === 'verifying' || phase === 'ready' || phase === 'installing'
      ? 100
      : Number.isFinite(rawPct)
        ? Math.max(0, Math.min(100, Math.round(rawPct)))
        : 0

  const isIndeterminate =
    phase === 'verifying' || phase === 'installing' || (phase === 'downloading' && totalBytes <= 0)

  const title = (() => {
    switch (phase) {
      case 'downloading':
        return t('settings.updater.downloadingTitle')
      case 'verifying':
        return t('settings.updater.verifyingTitle')
      case 'ready':
        return t('settings.updater.readyTitle')
      case 'installing':
        return progress?.stage === 'restarting'
          ? t('settings.updater.restartingTitle')
          : t('settings.updater.installingTitle')
      default:
        return t('settings.updater.title')
    }
  })()

  const description = (() => {
    switch (phase) {
      case 'downloading':
        return t('settings.updater.downloadingDesc')
      case 'verifying':
        return t('settings.updater.verifyingDesc')
      case 'ready':
        return hasRunningTasks
          ? t('settings.updater.readyTasksActiveDesc')
          : t('settings.updater.readyDesc')
      case 'installing':
        return t('settings.updater.installingDesc')
      default:
        return canSelfUpdate
          ? t('settings.updater.selfUpdateDesc')
          : t('settings.updater.manualUpdateDesc')
    }
  })()

  const metaText = (() => {
    switch (phase) {
      case 'downloading':
        if (totalBytes > 0) {
          return `${formatBytes(downloadedBytes)} / ${formatBytes(totalBytes)}`
        }
        if (downloadedBytes > 0) {
          return t('settings.updater.downloadedMeta', { size: formatBytes(downloadedBytes) })
        }
        return t('settings.updater.connectingMeta')
      case 'verifying':
        return t('settings.updater.pleaseWaitMeta')
      case 'ready':
        return hasRunningTasks ? t('settings.updater.readyTasksActiveMeta') : ''
      case 'installing':
        return progress?.stage === 'restarting'
          ? t('settings.updater.pleaseWaitMeta')
          : t('settings.updater.restartWhenDoneMeta')
      default:
        return ''
    }
  })()

  return {
    title,
    description,
    metaText,
    progressPercent,
    isIndeterminate,
    isLocked,
  }
}
