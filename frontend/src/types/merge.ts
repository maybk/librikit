import type { DocumentFormat } from './recipe'
import type { Encoding } from './workbench'

export type MergeHeadingMode = 'none' | 'volume' | 'chapter'

export interface ScannedFile {
  path: string
  name: string
  format: DocumentFormat
  size: number
  encoding: Encoding
}

export interface MergeInputFile {
  path: string
  encoding?: string
  title?: string
}

export interface MergeOptions {
  name: string
  headingMode: MergeHeadingMode
  blankLinesBetween: number
}

export interface MergeOpenRequest {
  name: string
  files: MergeInputFile[]
  options: MergeOptions
}

export interface FilePreviewResult {
  path: string
  name: string
  encoding: Encoding
  totalLines: number
  text: string
  truncated: boolean
}
