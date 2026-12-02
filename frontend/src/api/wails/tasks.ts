import * as TaskAPI from '@bindings/librikit/internal/api/taskapi'
import { Events } from '@wailsio/runtime'
import type { TaskPort } from '@/api/ports'
import type { BatchSubmitRequest, TaskProgressEvent, TaskRecord, TaskSummary } from '@/types/task'
import { TASK_CHANGED_EVENT, TASK_PROGRESS_EVENT } from './events'
import {
  normalizeTaskProgress,
  normalizeTaskRecord,
  normalizeTaskSummary,
} from './mappers/taskPresetMapper'

export const taskApi: TaskPort = {
  async list(): Promise<TaskSummary[]> {
    const items = await TaskAPI.List()
    return Array.isArray(items) ? items.map(normalizeTaskSummary) : []
  },

  async get(id: string): Promise<TaskRecord> {
    return normalizeTaskRecord(await TaskAPI.Get(id))
  },

  async submitBatch(req: BatchSubmitRequest): Promise<TaskSummary[]> {
    const items = await TaskAPI.SubmitBatch({
      paths: [...req.paths],
      recipeId: req.recipeId,
      outputOverride: req.outputOverride ? { ...req.outputOverride } : null,
      conflictOverride: req.conflictOverride || undefined,
    })
    return Array.isArray(items) ? items.map(normalizeTaskSummary) : []
  },

  async cancel(id: string): Promise<TaskSummary> {
    return normalizeTaskSummary(await TaskAPI.Cancel(id))
  },

  async retry(id: string): Promise<TaskSummary> {
    return normalizeTaskSummary(await TaskAPI.Retry(id))
  },

  async delete(id: string): Promise<void> {
    await TaskAPI.Delete(id)
  },

  async clearFinished(): Promise<number> {
    return Number(await TaskAPI.ClearFinished()) || 0
  },

  subscribeTaskChanged(listener: (summary: TaskSummary) => void): () => void {
    return Events.On(TASK_CHANGED_EVENT, (ev) => {
      const data = ev?.data
      if (!data || typeof data !== 'object') return
      listener(normalizeTaskSummary(data))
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
