import type { TaskPort } from '@/api/ports'
import { createDefaultRecipe } from '@/domain/workbench'
import type { BatchSubmitRequest, TaskProgressEvent, TaskRecord, TaskSummary } from '@/types/task'
import { deepClone } from '@/utils/clone'

let taskSeq = 1
let tasks: TaskRecord[] = []
const changedListeners = new Set<(summary: TaskSummary) => void>()
const progressListeners = new Set<(event: TaskProgressEvent) => void>()

export function toTaskSummary(record: TaskRecord | TaskSummary): TaskSummary {
  const files = 'files' in record ? record.files : undefined
  const recipe = 'recipe' in record ? record.recipe : undefined
  return {
    id: record.id,
    batchId: record.batchId,
    bookId: record.bookId,
    kind: record.kind,
    name: record.name,
    status: record.status,
    stage: record.stage,
    progress: record.progress,
    revision: record.revision,
    attempt: record.attempt,
    needsReview: record.needsReview,
    persistenceWarning: record.persistenceWarning,
    outputFormat: record.outputFormat || recipe?.output.format,
    splitMode: record.splitMode || recipe?.split.mode,
    outputDir: record.outputDir,
    fileCount: record.fileCount ?? files?.length ?? 0,
    totalSize: record.totalSize ?? 0,
    errorCode: record.errorCode,
    errorDetail: record.errorDetail,
    createdAt: record.createdAt,
    updatedAt: record.updatedAt,
    finishedAt: record.finishedAt,
  }
}

export function resetPreviewTasks(initial: TaskRecord[] = []) {
  taskSeq = initial.length + 1
  tasks = initial.map((item) => {
    const cloned = deepClone(item)
    cloned.outputFormat = cloned.outputFormat || cloned.recipe?.output.format
    cloned.splitMode = cloned.splitMode || cloned.recipe?.split.mode
    cloned.fileCount = cloned.fileCount ?? cloned.files?.length ?? 0
    return cloned
  })
}

export function emitPreviewTaskChanged(record: TaskSummary | TaskRecord) {
  const snapshot = toTaskSummary(record)
  for (const listener of changedListeners) listener(deepClone(snapshot))
}

export function emitPreviewTaskProgress(event: TaskProgressEvent) {
  for (const listener of progressListeners) listener({ ...event })
}

export function addPreviewTask(record: TaskRecord): TaskSummary {
  const copy = deepClone(record)
  copy.outputFormat = copy.outputFormat || copy.recipe?.output.format
  copy.splitMode = copy.splitMode || copy.recipe?.split.mode
  copy.fileCount = copy.fileCount ?? copy.files?.length ?? 0
  tasks = [copy, ...tasks]
  const summary = toTaskSummary(copy)
  emitPreviewTaskChanged(summary)
  return deepClone(summary)
}

export const taskApi: TaskPort = {
  async list(): Promise<TaskSummary[]> {
    return tasks.map((item) => deepClone(toTaskSummary(item)))
  },

  async get(id: string): Promise<TaskRecord> {
    const found = tasks.find((item) => item.id === id)
    if (!found) throw new Error(JSON.stringify({ code: 'not_found' }))
    return deepClone(found)
  },

  async submitBatch(req: BatchSubmitRequest): Promise<TaskSummary[]> {
    const batchId = `batch-${Date.now()}`
    const now = new Date().toISOString()
    const created: TaskRecord[] = req.paths.map((filePath) => {
      const id = `task-${taskSeq++}`
      const name = filePath.split(/[\\/]/).pop() || filePath
      const recipe = createDefaultRecipe()
      if (req.outputOverride) recipe.output.location = { ...req.outputOverride }
      if (req.conflictOverride) recipe.output.conflict = req.conflictOverride
      const files = [
        {
          path: `/Users/demo/Books/${name}`,
          fileName: name,
          size: 65536,
          segmentIndex: 1,
        },
      ]
      return {
        id,
        batchId,
        kind: 'batch',
        name,
        status: 'completed',
        stage: 'done',
        progress: 100,
        revision: 2,
        attempt: 1,
        outputFormat: recipe.output.format,
        splitMode: recipe.split.mode,
        sourcePath: filePath,
        recipe,
        outputDir: req.outputOverride?.path || '/Users/demo/Books',
        files,
        fileCount: files.length,
        totalSize: 65536,
        createdAt: now,
        updatedAt: now,
        finishedAt: now,
      }
    })
    tasks = [...created, ...tasks]
    const summaries = created.map((item) => toTaskSummary(item))
    for (const item of summaries) emitPreviewTaskChanged(item)
    return summaries.map((item) => deepClone(item))
  },

  async cancel(id: string): Promise<TaskSummary> {
    const found = tasks.find((item) => item.id === id)
    if (!found) throw new Error(JSON.stringify({ code: 'not_found' }))
    found.status = 'cancelled'
    found.revision += 1
    found.updatedAt = new Date().toISOString()
    found.finishedAt = found.updatedAt
    const summary = toTaskSummary(found)
    emitPreviewTaskChanged(summary)
    return deepClone(summary)
  },

  async retry(id: string): Promise<TaskSummary> {
    const found = tasks.find((item) => item.id === id)
    if (!found) throw new Error(JSON.stringify({ code: 'not_found' }))
    found.status = 'queued'
    found.stage = undefined
    found.attempt += 1
    found.revision += 1
    found.progress = 0
    found.needsReview = false
    found.files = []
    found.fileCount = 0
    found.totalSize = 0
    found.outputDir = undefined
    found.errorCode = undefined
    found.errorDetail = undefined
    found.finishedAt = undefined
    found.updatedAt = new Date().toISOString()
    const summary = toTaskSummary(found)
    emitPreviewTaskChanged(summary)
    return deepClone(summary)
  },

  async delete(id: string): Promise<void> {
    tasks = tasks.filter((item) => item.id !== id)
  },

  async clearFinished(): Promise<number> {
    const before = tasks.length
    tasks = tasks.filter((item) => item.status === 'queued' || item.status === 'running')
    return before - tasks.length
  },

  subscribeTaskChanged(listener: (summary: TaskSummary) => void): () => void {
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
