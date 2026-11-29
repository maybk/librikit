import type { TaskPort } from '@/api/ports'
import { createDefaultRecipe } from '@/domain/workbench'
import type { BatchSubmitRequest, TaskProgressEvent, TaskRecord } from '@/types/task'
import { deepClone } from '@/utils/clone'

let taskSeq = 1
let tasks: TaskRecord[] = []
const changedListeners = new Set<(record: TaskRecord) => void>()
const progressListeners = new Set<(event: TaskProgressEvent) => void>()

export function resetPreviewTasks(initial: TaskRecord[] = []) {
  taskSeq = initial.length + 1
  tasks = initial.map((item) => deepClone(item))
}

export function emitPreviewTaskChanged(record: TaskRecord) {
  const snapshot = deepClone(record)
  for (const listener of changedListeners) listener(snapshot)
}

export function emitPreviewTaskProgress(event: TaskProgressEvent) {
  for (const listener of progressListeners) listener({ ...event })
}

export function addPreviewTask(record: TaskRecord): TaskRecord {
  const copy = deepClone(record)
  tasks = [copy, ...tasks]
  emitPreviewTaskChanged(copy)
  return deepClone(copy)
}

export const taskApi: TaskPort = {
  async list(): Promise<TaskRecord[]> {
    return tasks.map((t) => deepClone(t))
  },

  async get(id: string): Promise<TaskRecord> {
    const found = tasks.find((t) => t.id === id)
    if (!found) throw new Error(JSON.stringify({ code: 'not_found' }))
    return deepClone(found)
  },

  async submitBatch(req: BatchSubmitRequest): Promise<TaskRecord[]> {
    const batchId = `batch-${Date.now()}`
    const now = new Date().toISOString()
    const created: TaskRecord[] = req.paths.map((filePath) => {
      const id = `task-${taskSeq++}`
      const name = filePath.split(/[\\/]/).pop() || filePath
      const recipe = createDefaultRecipe()
      if (req.outputOverride) recipe.output.location = { ...req.outputOverride }
      if (req.conflictOverride) recipe.output.conflict = req.conflictOverride
      const rec: TaskRecord = {
        id,
        batchId,
        kind: 'batch',
        name,
        status: 'completed',
        stage: 'done',
        progress: 100,
        revision: 2,
        attempt: 1,
        sourcePath: filePath,
        recipe,
        outputDir: req.outputOverride?.path || '/Users/demo/Books',
        files: [
          {
            path: `/Users/demo/Books/${name}`,
            fileName: name,
            size: 65536,
            segmentIndex: 1,
          },
        ],
        totalSize: 65536,
        createdAt: now,
        updatedAt: now,
        finishedAt: now,
      }
      return rec
    })
    tasks = [...created, ...tasks]
    for (const item of created) emitPreviewTaskChanged(item)
    return created.map((t) => deepClone(t))
  },

  async cancel(id: string): Promise<TaskRecord> {
    const found = tasks.find((t) => t.id === id)
    if (!found) throw new Error(JSON.stringify({ code: 'not_found' }))
    found.status = 'cancelled'
    found.revision += 1
    found.updatedAt = new Date().toISOString()
    found.finishedAt = found.updatedAt
    emitPreviewTaskChanged(found)
    return deepClone(found)
  },

  async retry(id: string): Promise<TaskRecord> {
    const found = tasks.find((t) => t.id === id)
    if (!found) throw new Error(JSON.stringify({ code: 'not_found' }))
    found.status = 'queued'
    found.attempt += 1
    found.revision += 1
    found.progress = 0
    found.errorCode = undefined
    found.errorDetail = undefined
    found.updatedAt = new Date().toISOString()
    emitPreviewTaskChanged(found)
    return deepClone(found)
  },

  async delete(id: string): Promise<void> {
    tasks = tasks.filter((t) => t.id !== id)
  },

  async clearFinished(): Promise<number> {
    const before = tasks.length
    tasks = tasks.filter((t) => t.status === 'queued' || t.status === 'running')
    return before - tasks.length
  },

  subscribeTaskChanged(listener: (record: TaskRecord) => void): () => void {
    changedListeners.add(listener)
    return () => {
      changedListeners.delete(listener)
    }
  },

  subscribeTaskProgress(listener: (event: TaskProgressEvent) => void): () => void {
    progressListeners.add(listener)
    return () => {
      progressListeners.delete(listener)
    }
  },
}
