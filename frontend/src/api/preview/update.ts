import type { UpdatePort } from '@/api/ports'
import { GITHUB_RELEASES_URL, isValidReleaseUrl } from '@/constants/releases'
import { createInitialUpdateState } from '@/domain/update'
import { t } from '@/lib/i18n'
import type { UpdateInfo, UpdateState } from '@/types/update'

const stateListeners = new Set<(state: UpdateState) => void>()

let previewUpdateState: UpdateState = createInitialUpdateState()

function emitState(next: UpdateState): void {
  previewUpdateState = structuredClone(next)
  for (const listener of stateListeners) {
    listener(structuredClone(previewUpdateState))
  }
}

export function setPreviewUpdateState(next: UpdateState): void {
  previewUpdateState = structuredClone(next)
}

export function emitPreviewUpdateState(next: UpdateState): void {
  emitState(next)
}

export function resetPreviewUpdateState(): void {
  previewUpdateState = createInitialUpdateState()
}

export const updateApi: UpdatePort = {
  async getState(): Promise<UpdateState> {
    return structuredClone(previewUpdateState)
  },

  async openWindow(): Promise<void> {},

  async check(): Promise<UpdateInfo> {
    const info: UpdateInfo = {
      hasUpdate: false,
      noPublishedRelease: false,
      currentVersion: '0.1.0',
      latestVersion: '0.1.0',
      releaseUrl: GITHUB_RELEASES_URL,
      canSelfUpdate: false,
    }
    emitState({
      revision: previewUpdateState.revision + 1,
      phase: 'upToDate',
      info,
      progress: null,
      error: '',
    })
    return info
  },

  async download(): Promise<void> {
    emitState({
      revision: previewUpdateState.revision + 1,
      phase: 'ready',
      info: previewUpdateState.info,
      progress: {
        stage: 'ready',
        downloadedBytes: 100,
        totalBytes: 100,
        percent: 100,
      },
      error: '',
    })
  },

  async cancel(): Promise<boolean> {
    return false
  },

  async install(): Promise<void> {
    emitState({
      revision: previewUpdateState.revision + 1,
      phase: 'installing',
      info: previewUpdateState.info,
      progress: {
        stage: 'restarting',
        downloadedBytes: 100,
        totalBytes: 100,
        percent: 100,
      },
      error: '',
    })
  },

  async openRelease(tag: string): Promise<void> {
    const trimmed = tag.trim()
    const targetUrl = trimmed ? `${GITHUB_RELEASES_URL}/tag/${trimmed}` : GITHUB_RELEASES_URL
    if (!isValidReleaseUrl(targetUrl)) {
      throw new Error(t('settings.about.invalidReleaseUrl'))
    }
    if (typeof window !== 'undefined') {
      window.open(targetUrl, '_blank', 'noopener,noreferrer')
    }
  },

  subscribeState(listener: (state: UpdateState) => void): () => void {
    stateListeners.add(listener)
    return () => {
      stateListeners.delete(listener)
    }
  },
}
