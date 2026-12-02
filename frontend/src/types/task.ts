import type { MergeInputFile, MergeOptions } from './merge'
import type { OutputLocation, Recipe } from './recipe'
import type { ConflictPolicy } from './settings'

export type TaskKind = 'single' | 'merge' | 'batch'
export type TaskStatus = 'queued' | 'running' | 'completed' | 'failed' | 'cancelled'

export interface PublishedFile {
  path: string
  fileName: string
  size: number
  segmentIndex: number
}

export interface TaskSummary {
  id: string
  batchId?: string
  bookId?: string
  kind: TaskKind
  name: string
  status: TaskStatus
  stage?: string
  progress: number
  revision: number
  attempt: number
  needsReview?: boolean
  persistenceWarning?: boolean
  outputFormat?: string
  splitMode?: string
  outputDir?: string
  fileCount?: number
  totalSize?: number
  errorCode?: string
  errorDetail?: string
  createdAt: string
  updatedAt: string
  finishedAt?: string
}

export interface TaskRecord extends TaskSummary {
  sourcePath?: string
  encoding?: string
  mergeInputs?: MergeInputFile[]
  mergeOpts?: MergeOptions
  recipe: Recipe
  files?: PublishedFile[]
}

export interface TaskProgressEvent {
  taskId: string
  attempt: number
  revision: number
  stage: string
  progress: number
}

export interface BatchSubmitRequest {
  paths: string[]
  recipeId: string
  outputOverride?: OutputLocation | null
  conflictOverride?: ConflictPolicy | ''
}
