import * as UpdateAPI from '@bindings/librikit/internal/api/updateapi'
import type * as updateModels from '@bindings/librikit/internal/update/models'
import { Events } from '@wailsio/runtime'
import type { UpdatePort } from '@/api/ports'
import type { UpdateInfo, UpdateState } from '@/types/update'
import { UPDATE_STATE_EVENT } from './events'
import { normalizeUpdateInfo, normalizeUpdateState } from './mappers/updateMapper'

export const updateApi: UpdatePort = {
  async getState(): Promise<UpdateState> {
    return normalizeUpdateState(await UpdateAPI.State())
  },

  async openWindow(): Promise<void> {
    await UpdateAPI.OpenWindow()
  },

  async check(): Promise<UpdateInfo> {
    return normalizeUpdateInfo(await UpdateAPI.Check())
  },

  async download(): Promise<void> {
    await UpdateAPI.Download()
  },

  async cancel(): Promise<boolean> {
    return Boolean(await UpdateAPI.Cancel())
  },

  async install(): Promise<void> {
    await UpdateAPI.Install()
  },

  async openRelease(tag: string): Promise<void> {
    await UpdateAPI.OpenRelease(tag)
  },

  subscribeState(listener: (state: UpdateState) => void): () => void {
    return Events.On(UPDATE_STATE_EVENT, (ev) => {
      const data = ev?.data as Partial<updateModels.State> | undefined
      if (!data || typeof data !== 'object') return
      listener(normalizeUpdateState(data))
    })
  },
}
