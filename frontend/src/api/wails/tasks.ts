import * as TaskAPI from '@bindings/librikit/internal/api/taskapi'
import { Events } from '@wailsio/runtime'
import type { TaskPort } from '@/api/ports'
import type { BatchSubmitRequest, TaskProgressEvent, TaskRecord } from '@/types/task'
import { TASK_CHANGED_EVENT, TASK_PROGRESS_EVENT } from './events'
import { normalizeTaskProgress, normalizeTaskRecord } from './mappers/taskPresetMapper'

export const taskApi: TaskPort = {
  async list(): Promise<TaskRecord[]> {
    const records = await TaskAPI.List()
    return Array.isArray(records) ? records.map(normalizeTaskRecord) : []
  },

  async get(id: string): Promise<TaskRecord> {
    return normalizeTaskRecord(await TaskAPI.Get(id))
  },

  async submitBatch(req: BatchSubmitRequest): Promise<TaskRecord[]> {
    const records = await TaskAPI.SubmitBatch({
      paths: [...req.paths],
      recipeId: req.recipeId,
      outputOverride: req.outputOverride ? { ...req.outputOverride } : null,
      conflictOverride: req.conflictOverride || undefined,
    })
    return Array.isArray(records) ? records.map(normalizeTaskRecord) : []
  },

  async cancel(id: string): Promise<TaskRecord> {
    return normalizeTaskRecord(await TaskAPI.Cancel(id))
  },

  async retry(id: string): Promise<TaskRecord> {
    return normalizeTaskRecord(await TaskAPI.Retry(id))
  },

  async delete(id: string): Promise<void> {
    await TaskAPI.Delete(id)
  },

  async clearFinished(): Promise<number> {
    return Number(await TaskAPI.ClearFinished()) || 0
  },

  subscribeTaskChanged(listener: (record: TaskRecord) => void): () => void {
    return Events.On(TASK_CHANGED_EVENT, (ev) => {
      const data = ev?.data
      if (!data || typeof data !== 'object') return
      listener(normalizeTaskRecord(data))
    })
  },

  subscribeTaskProgress(listener: (event: TaskProgressEvent) => void): () => void {
    return Events.On(TASK_PROGRESS_EVENT, (ev) => {
      const data = ev?.data
      if (!data || typeof data !== 'object') return
      listener(normalizeTaskProgress(data))
    })
  },
}
