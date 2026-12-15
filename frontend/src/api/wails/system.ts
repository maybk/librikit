import * as SystemAPI from '@bindings/librikit/internal/api/systemapi'
import { Clipboard, Events } from '@wailsio/runtime'
import type { SystemPort } from '@/api/ports'
import type { DroppedFilesEvent, SystemInfo } from '@/types/system'
import { APP_NAVIGATE_EVENT, WINDOW_FILES_DROPPED_EVENT } from './events'
import { normalizeSystemInfo } from './mappers/systemMapper'

export const systemApi: SystemPort = {
  async getSystemInfo(): Promise<SystemInfo> {
    return normalizeSystemInfo(await SystemAPI.GetAppInfo())
  },

  async pickFiles(): Promise<string[]> {
    const result = await SystemAPI.PickFiles()
    return Array.isArray(result) ? result : []
  },

  async pickDirectory(): Promise<string> {
    return (await SystemAPI.PickDirectory()) || ''
  },

  async revealPath(path: string): Promise<void> {
    await SystemAPI.Reveal(path)
  },

  async openPath(path: string): Promise<void> {
    await SystemAPI.OpenPath(path)
  },

  async openLogsDir(): Promise<void> {
    await SystemAPI.OpenLogsDir()
  },

  async openDataDir(): Promise<void> {
    await SystemAPI.OpenDataDir()
  },

  subscribeNavigateEvents(listener: (view: string) => void): () => void {
    return Events.On(APP_NAVIGATE_EVENT, (ev) => {
      const raw = typeof ev?.data === 'string' ? ev.data.replace(/^\//, '') : ''
      if (raw) {
        listener(raw)
      }
    })
  },

  subscribeDroppedFiles(listener: (event: DroppedFilesEvent) => void): () => void {
    return Events.On(WINDOW_FILES_DROPPED_EVENT, (ev) => {
      const data = ev?.data
      if (!data || typeof data !== 'object') return
      const target = typeof data.target === 'string' ? data.target : ''
      const paths = Array.isArray(data.paths)
        ? data.paths.filter((item: unknown): item is string => typeof item === 'string')
        : []
      if (paths.length > 0) {
        listener({ target, paths })
      }
    })
  },

  async openRepository(): Promise<void> {
    await SystemAPI.OpenRepository()
  },

  async readClipboardText(): Promise<string> {
    const text = await Clipboard.Text()
    return typeof text === 'string' ? text : ''
  },

  async writeClipboardText(text: string): Promise<void> {
    await Clipboard.SetText(text)
  },
}
