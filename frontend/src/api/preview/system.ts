import type { SystemPort } from '@/api/ports'
import { GITHUB_REPO_URL } from '@/constants/releases'
import { DEFAULT_DATA_DIR_PATH } from '@/constants/system'
import type { DroppedFilesEvent, SystemInfo } from '@/types/system'

export const systemApi: SystemPort = {
  async getSystemInfo(): Promise<SystemInfo> {
    return {
      version: '0.1.0',
      os: 'macOS',
      arch: 'arm64',
      dataDir: DEFAULT_DATA_DIR_PATH,
    }
  },

  async pickFiles(): Promise<string[]> {
    return []
  },

  async pickDirectory(): Promise<string> {
    return ''
  },

  async revealPath(): Promise<void> {},

  async openPath(): Promise<void> {},

  subscribeNavigateEvents(_listener: (view: string) => void): () => void {
    return () => {}
  },

  subscribeDroppedFiles(_listener: (event: DroppedFilesEvent) => void): () => void {
    return () => {}
  },

  async openLogsDir(): Promise<void> {},

  async openDataDir(): Promise<void> {},

  async openRepository(): Promise<void> {
    if (typeof window !== 'undefined') {
      window.open(GITHUB_REPO_URL, '_blank', 'noopener,noreferrer')
    }
  },

  async readClipboardText(): Promise<string> {
    if (typeof navigator === 'undefined' || !navigator.clipboard?.readText) {
      throw new Error('Clipboard read unavailable')
    }
    return await navigator.clipboard.readText()
  },

  async writeClipboardText(text: string): Promise<void> {
    if (typeof navigator === 'undefined' || !navigator.clipboard?.writeText) {
      throw new Error('Clipboard write unavailable')
    }
    await navigator.clipboard.writeText(text)
  },
}
