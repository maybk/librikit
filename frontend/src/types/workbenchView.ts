import type { ChapterDiff, ChapterEntry, OutputPreviewResult, PlannedFile } from './workbench'

export type WorkbenchStepKey = 'recognition' | 'clean' | 'filter' | 'split' | 'output'
export type ContentViewMode = 'reading' | 'raw' | 'edit'
export type PreviewViewMode = 'source' | 'diff' | 'output'
export type ChapterEditorStatus = 'idle' | 'dirty' | 'saving' | 'saved' | 'error'
export type AttachDirection = 'previous' | 'next'

export interface OutputPreviewTarget {
  fileIndex: number
  isToc: boolean
}

export interface SourceWindowViewState {
  chapter?: ChapterEntry | null
  lines: readonly string[]
  startLine: number
  totalLines?: number
  hasPrev?: boolean
  truncated: boolean
  loading: boolean
  loadingMore?: boolean
  loadMoreError?: boolean
  autoLoadCapped?: boolean
  highlightLine: number | null
  highlightSeq?: number
  restoreLine?: number | null
  restoreSeq?: number
}

export interface OutputPreviewViewState {
  files: readonly PlannedFile[]
  activeTarget: OutputPreviewTarget | null
  preview: OutputPreviewResult | null
  loading: boolean
}

export interface ChapterEditorViewState {
  hasTitleLine: boolean
  draftTitle: string
  draftBody: string
  status: ChapterEditorStatus
  loading: boolean
  oversize: boolean
  error: string
  cacheEpoch?: number
}

export interface ChapterDiffViewState {
  open: boolean
  data: ChapterDiff | null
  loading: boolean
  reverting: boolean
}

export interface OutlineRevealRequest {
  seq: number
  chapterId: string
  align: 'auto' | 'center'
  clearSearch?: boolean
}
