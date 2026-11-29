import type { ConflictPolicy, DefaultOutputMode } from './settings'

export type DocumentFormat = 'txt' | 'md'
export type HeadingLevel = 1 | 2 | 3 | 4
export type LineEnding = 'LF' | 'CRLF' | 'system'
export type RecognitionMode = 'auto' | 'manual'
export type RuleSyntax = 'template' | 'regex'
export type MarkdownHeadingMode = 'use_source' | 'redetect'
export type CleanRuleKind = 'replace' | 'delete-line' | 'delete-block'
export type FilterOperator = 'AND' | 'OR'
export type FilterMatch = 'contains' | 'not_contains'
export type FilterScope = 'title' | 'body' | 'all'
export type SplitMode = 'none' | 'size' | 'smart' | 'per_chapter' | 'every_n'
export type TxtHeadingStyle = 'keep' | 'display' | 'numbered'
export type MarkdownAnchorMode = 'auto' | 'explicit'

export interface CustomRuleSpec {
  syntax: RuleSyntax
  pattern: string
  level?: HeadingLevel
  maxTitleRunes?: number
}

export interface RecognitionSpec {
  mode: RecognitionMode
  rules?: string[]
  custom?: CustomRuleSpec | null
  markdownHeadings?: MarkdownHeadingMode
}

export interface CleanRuleSpec {
  id?: string
  ref?: string
  kind?: CleanRuleKind
  enabled: boolean
  pattern?: string
  replacement?: string
  start?: string
  end?: string
  untilHeading?: boolean
  regex?: boolean
  caseSensitive?: boolean
  params?: Record<string, unknown>
}

export interface CleanSpec {
  set?: string
  rules?: CleanRuleSpec[]
}

export interface FilterCondition {
  match: FilterMatch
  scope: FilterScope
  keyword: string
  regex?: boolean
  caseSensitive?: boolean
  wholeWord?: boolean
}

export interface FilterSpec {
  operator: FilterOperator
  conditions: FilterCondition[]
}

export interface SplitSpec {
  mode: SplitMode
  maxBytes?: number
  level?: HeadingLevel
  n?: number
  groupByVolume?: boolean
}

export interface TXTOutputSpec {
  headingStyle?: TxtHeadingStyle
  chapterBlankLines?: number
}

export interface MarkdownOutputSpec {
  inlineToc?: boolean
  separateToc?: boolean
  anchors?: MarkdownAnchorMode
  paragraphSpacing?: number
  stripIndent?: boolean | null
  escapeSyntax?: boolean | null
  bookTitle?: boolean
}

export interface NamingSpec {
  presetId?: string
  template?: string
}

export interface OutputLocation {
  mode: DefaultOutputMode
  path?: string
  createSubdir?: boolean | null
}

export interface OutputSpec {
  format: DocumentFormat
  encoding: string
  lineEnding: LineEnding
  txt?: TXTOutputSpec | null
  markdown?: MarkdownOutputSpec | null
  naming: NamingSpec
  location: OutputLocation
  conflict: ConflictPolicy
}

export interface Recipe {
  version: number
  recognition: RecognitionSpec
  clean: CleanSpec
  filter?: FilterSpec | null
  split: SplitSpec
  output: OutputSpec
}
