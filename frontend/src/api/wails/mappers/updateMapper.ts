import type * as updateModels from '@bindings/librikit/internal/update/models'
import { GITHUB_RELEASES_URL } from '@/constants/releases'
import { UPDATE_PHASES, UPDATE_STAGES } from '@/constants/update'
import type { UpdateInfo, UpdateProgress, UpdateState } from '@/types/update'
import { responseValue } from './response'

export function normalizeUpdateInfo(raw: updateModels.ReleaseInfo): UpdateInfo {
  const noPublishedRelease = Boolean(raw.noPublishedRelease)
  return {
    hasUpdate: Boolean(raw.hasUpdate),
    noPublishedRelease,
    currentVersion: raw.currentVersion,
    latestVersion: noPublishedRelease ? '' : raw.latestVersion || raw.currentVersion,
    releaseUrl: raw.releaseUrl || GITHUB_RELEASES_URL,
    assetName: raw.assetName,
    assetUrl: raw.assetUrl,
    assetSize: raw.assetSize,
    assetSha256: raw.assetSha256,
    canSelfUpdate: Boolean(raw.canSelfUpdate),
  }
}

export function normalizeUpdateProgress(raw: Partial<updateModels.Progress>): UpdateProgress {
  return {
    stage: responseValue(UPDATE_STAGES, raw.stage, 'preparing'),
    downloadedBytes: raw.downloadedBytes ?? 0,
    totalBytes: raw.totalBytes ?? 0,
    percent: raw.percent ?? 0,
  }
}

export function normalizeUpdateState(raw: Partial<updateModels.State>): UpdateState {
  const phase = responseValue(UPDATE_PHASES, raw.phase, 'idle')
  return {
    revision: typeof raw.revision === 'number' && Number.isFinite(raw.revision) ? raw.revision : 0,
    phase,
    info: raw.info ? normalizeUpdateInfo(raw.info) : null,
    progress: raw.progress ? normalizeUpdateProgress(raw.progress) : null,
    error: typeof raw.error === 'string' ? raw.error : '',
  }
}
