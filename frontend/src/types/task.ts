import type { MergeInputFile, MergeOptions } from './merge'
import type { OutputLocation, Recipe } from './recipe'
import type { ConflictPolicy } from './settings'
import type { Dispositions, ManualSplit } from './workbench'

export type TaskKind = 'single' | 'merge' | 'batch'
export type TaskStatus = 'queued' | 'running' | 'completed' | 'failed' | 'cancelled'

export interface PublishedFile {
  path: string
  fileName: string
  size: number
  segmentIndex: number
}

export interface TaskRecord {
  id: string
  batchId?: string
  kind: TaskKind
  name: string
  status: TaskStatus
  stage?: string
  progress: number
  revision: number
  attempt: number
  needsReview?: boolean
  persistenceWarning?: boolean
  sourcePath?: string
  encoding?: string
  mergeInputs?: MergeInputFile[]
  mergeOpts?: MergeOptions
  recipe: Recipe
  edits?: Dispositions
  manualSplits?: ManualSplit[]
  outputDir?: string
  files?: PublishedFile[]
  totalSize?: number
  errorCode?: string
  errorDetail?: string
  createdAt: string
  updatedAt: string
  finishedAt?: string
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
