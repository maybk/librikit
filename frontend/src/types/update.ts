import type { UPDATE_PHASES, UPDATE_STAGES } from '@/constants/update'

export interface UpdateInfo {
  hasUpdate: boolean
  noPublishedRelease?: boolean
  currentVersion: string
  latestVersion: string
  releaseUrl: string
  assetName?: string
  assetUrl?: string
  assetSize?: number
  assetSha256?: string
  canSelfUpdate?: boolean
}

export type UpdatePhase = (typeof UPDATE_PHASES)[number]

export type UpdateStage = (typeof UPDATE_STAGES)[number]

export interface UpdateProgress {
  stage: UpdateStage
  downloadedBytes: number
  totalBytes: number
  percent: number
}

export interface UpdateState {
  revision: number
  phase: UpdatePhase
  info: UpdateInfo | null
  progress: UpdateProgress | null
  error: string
}
