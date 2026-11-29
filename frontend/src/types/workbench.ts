import type { DocumentFormat, HeadingLevel } from './recipe'

export type EncodingMethod = 'bom' | 'utf8' | 'detect' | 'manual'
export type NodeKind = 'front_matter' | 'heading' | 'special' | 'full_text'
export type Disposition = 'include' | 'exclude' | 'attach_previous' | 'attach_next'
export type OutlineStyle = 'flat' | 'volume_chapter' | 'part_volume_chapter'
export type DiagnosticSeverity = 'info' | 'warning' | 'error'

export interface Encoding {
  charset: string
  confidence: number
  method: EncodingMethod
  hasBom?: boolean
}

export interface Source {
  path?: string
  name: string
  format: DocumentFormat
  size?: number
  encoding: Encoding
}

export interface DocumentStats {
  runes: number
  lines: number
  bytes: number
  chapters: number
}

export interface Range {
  startLine: number
  endLine: number
  start: number
  end: number
}

export interface Title {
  raw: string
  display: string
  ordinal?: number | null
  ordinalEnd?: number | null
  line: number
}

export interface OutlineNode {
  id: string
  kind: NodeKind
  title: Title
  level: HeadingLevel
  range: Range
  runes: number
  ruleId?: string
  confidence: number
  disposition: Disposition
}

export interface RuleScore {
  ruleId: string
  total: number
  continuity: number
  uniformity: number
  count: number
  coherence: number
  coverage: number
}

export interface RuleSummary {
  winner: RuleScore
  runnerUp?: RuleScore | null
}

export interface Diagnostic {
  code: string
  severity: DiagnosticSeverity
  nodeId?: string
  line: number
  params?: Record<string, string>
}

export interface Outline {
  content: Range
  nodes: OutlineNode[]
  style: OutlineStyle
  rule: RuleSummary
  diagnostics?: Diagnostic[]
}

export interface NodeEdit {
  disposition?: Disposition | null
  titleOverride?: string | null
  levelOverride?: HeadingLevel | null
}

export type Dispositions = Record<string, NodeEdit>

export interface ManualSplit {
  line: number
  title?: string
  level?: HeadingLevel
}

export interface BuiltinCleanDef {
  id: string
  nameKey: string
  defaultEnabled: boolean
  detectOnly?: boolean
  defaultParams?: Record<string, unknown>
}

export interface CleanRuleReport {
  ruleId: string
  hits: number
  linesDel: number
  firstLines?: number[]
  err?: string
}

export interface CleanDiffSample {
  ruleId: string
  line: number
  before: string
  after: string
}

export interface CleanReport {
  rules: CleanRuleReport[]
  changed: boolean
  sampled?: boolean
  samples?: CleanDiffSample[]
  diagnostics?: Diagnostic[]
}

export interface PlannedFile {
  index: number
  fileName: string
  estimatedLen: number
  chapters: number
  firstTitle?: string
  lastTitle?: string
  nodeIds?: string[]
  subPartIndex?: number
  subPartTotal?: number
  isToc?: boolean
}

export interface PlanPreview {
  outputRoot: string
  subdir?: string
  outputDir: string
  files: PlannedFile[]
  totalBytes: number
  matchedNodeIds?: string[]
}

export interface SessionSnapshot {
  id: string
  revision: number
  isMerge?: boolean
  source: Source
  stats: DocumentStats
  outline: Outline
  diagnostics: Diagnostic[]
  edits: Dispositions
  manualSplits?: ManualSplit[]
  droppedEdits?: number
  clean?: CleanReport | null
  plan?: PlanPreview | null
  planError?: string
}

export interface RecentSummary {
  encoding: string
  chapters: number
  runes: number
  diagnosticsCount: number
  hasErrors?: boolean
}

export interface BookMetadataPatch {
  name: string
  author: string
  genre: string
}

export interface RecentFile {
  path: string
  name: string
  author?: string
  genre?: string
  format?: string
  size?: number
  openedAt: string
  summary?: RecentSummary
}

export interface ReadRangeResult {
  text: string
  truncated: boolean
}

export interface ReadWindowResult {
  startLine: number
  endLine: number
  totalLines: number
  text: string
  hasPrev: boolean
  truncated: boolean
  nextLine: number
}

export interface OutputPreviewResult {
  fileIndex: number
  fileName: string
  isToc?: boolean
  format: DocumentFormat
  encoding: string
  lineEnding: string
  text: string
  truncated: boolean
  estimatedLen: number
  chapters: number
  firstTitle?: string
  lastTitle?: string
}

export type PreviewViewMode = 'source' | 'diff' | 'output'

export interface SessionUpdatedEvent {
  sessionId: string
  revision: number
  part: string
}
