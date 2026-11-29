import type { UpdatePhase, UpdateState } from '@/types/update'

export function createInitialUpdateState(): UpdateState {
  return {
    revision: 0,
    phase: 'idle',
    info: null,
    progress: null,
    error: '',
  }
}

export function isLockedUpdatePhase(phase: UpdatePhase): boolean {
  return phase === 'downloading' || phase === 'verifying' || phase === 'installing'
}

export function isDownloadingUpdatePhase(phase: UpdatePhase): boolean {
  return phase === 'downloading' || phase === 'verifying'
}

export function isProgressUpdatePhase(phase: UpdatePhase): boolean {
  return (
    phase === 'downloading' || phase === 'verifying' || phase === 'ready' || phase === 'installing'
  )
}

export function normalizeUpdateVersion(raw: string | undefined | null): string {
  const trimmed = raw?.trim() ?? ''
  if (trimmed.length > 1 && (trimmed[0] === 'v' || trimmed[0] === 'V')) {
    return trimmed.slice(1)
  }
  return trimmed
}

export function isSkippedUpdateVersion(
  phase: UpdatePhase,
  latestVersion: string | undefined | null,
  skippedVersion: string | undefined | null,
): boolean {
  if (phase !== 'available') return false
  const latest = normalizeUpdateVersion(latestVersion)
  const skipped = normalizeUpdateVersion(skippedVersion)
  return Boolean(latest && skipped && latest.toLowerCase() === skipped.toLowerCase())
}
