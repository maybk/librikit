import type { DocumentFormat, HeadingLevel, Recipe, RecognitionSpec } from './recipe'

export type EncodingMethod = 'bom' | 'utf8' | 'detect' | 'manual'
export type NodeKind = 'front_matter' | 'heading' | 'special' | 'full_text'
export type OutlineStyle = 'flat' | 'volume_chapter' | 'part_volume_chapter'
export type DiagnosticSeverity = 'info' | 'warning' | 'error'

export interface Encoding {
  charset: string
  confidence: number
  method: EncodingMethod
  hasBom?: boolean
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

export interface BookSourceInfo {
  originPath?: string
  originDir?: string
  fileName: string
  format: DocumentFormat
  isMerged?: boolean
  encoding: Encoding
  originalSize: number
  originalSha256: string
}

export interface BookStats {
  chapters: number
  trashedChapters: number
  runes: number
  bytes: number
  editedChapters: number
  cleanAppliedCount: number
  structureModified?: boolean
}

export interface BookManifest {
  schemaVersion: number
  id: string
  revision: number
  sourceRevision: number
  name: string
  author?: string
  genre?: string
  source: BookSourceInfo
  recognition: RecognitionSpec
  ruleSummary: RuleSummary
  outlineStyle: OutlineStyle
  diagnostics: Diagnostic[]
  stats: BookStats
  createdAt: string
  updatedAt: string
  lastOpenedAt: string
}

export interface BookSummary {
  id: string
  revision: number
  name: string
  author?: string
  genre?: string
  format: DocumentFormat
  isMerged?: boolean
  encoding: string
  chapters: number
  trashedChapters: number
  runes: number
  bytes: number
  editedChapters: number
  diagnosticsCount: number
  hasErrors?: boolean
  originPath?: string
  createdAt: string
  updatedAt: string
  lastOpenedAt: string
}

export interface ChapterEntry {
  id: string
  kind: NodeKind
  title: string
  rawTitle?: string
  originalDisplay?: string
  ordinal?: number | null
  ordinalEnd?: number | null
  level: HeadingLevel
  hasTitleLine: boolean
  runes: number
  lines: number
  bytes: number
  contentSha256: string
  originalSha256?: string
  ruleId?: string
  confidence: number
  edited?: boolean
  cleaned?: boolean
  updatedAt: string
}

export interface TrashedChapter extends ChapterEntry {
  deletedAt: string
  originalIndex: number
}

export interface BookOutline {
  schemaVersion: number
  chapters: ChapterEntry[]
  trash: TrashedChapter[]
}

export interface BookState {
  book: BookManifest
  outline: BookOutline
}

export interface BookMetadataPatch {
  name: string
  author: string
  genre: string
}

export interface ChapterWindow {
  chapterId: string
  startLine: number
  endLine: number
  totalLines: number
  lines: string[]
  hasPrev: boolean
  truncated: boolean
  nextLine: number
}

export interface ChapterEditContent {
  chapter: ChapterEntry
  text: string
  bookRevision: number
}

export type DiffOp = 'equal' | 'delete' | 'insert'

export interface DiffInlineSpan {
  op: DiffOp
  text: string
}

export interface DiffLine {
  op: DiffOp
  /** 0-based line index in baseline text, or -1 for inserted lines. */
  oldLine: number
  /** 0-based line index in current text, or -1 for deleted lines. */
  newLine: number
  text: string
  spans?: DiffInlineSpan[]
}

export interface DiffHunk {
  index: number
  /** 0-based starting line index in baseline text. */
  oldStart: number
  oldLines: number
  /** 0-based starting line index in current text. */
  newStart: number
  newLines: number
  lines: DiffLine[]
}

export interface ChapterDiff {
  bookId: string
  bookRevision: number
  chapterId: string
  canRevert: boolean
  titleChanged?: boolean
  originalTitle?: string
  currentTitle?: string
  bodyChanged?: boolean
  addedLines?: number
  deletedLines?: number
  truncated?: boolean
  hunks: DiffHunk[]
}

export interface ChapterMutationResult {
  book: BookManifest
  chapter: ChapterEntry
}

export interface RevertChapterHunkResult {
  book: BookManifest
  chapter: ChapterEntry
  diff: ChapterDiff
}

export interface ReRecognizeImpact {
  editedChapters: number
  trashedChapters: number
  cleanAppliedCount: number
  runningTasks: number
}

export interface ImportPathFailure {
  path: string
  error: string
}

export interface ImportPathsResult {
  imported: BookSummary[]
  failed: ImportPathFailure[]
}

export interface BuiltinCleanDef {
  id: string
  nameKey: string
  defaultEnabled: boolean
  detectOnly?: boolean
  defaultParams?: Record<string, unknown>
}

export interface BookCleanRuleHit {
  chapterId: string
  line: number
}

export interface BookCleanRuleReport {
  ruleId: string
  hits: number
  linesDel: number
  firstHits?: BookCleanRuleHit[]
  err?: string
}

export interface BookCleanDiffSample {
  chapterId: string
  chapterTitle: string
  ruleId: string
  line: number
  before: string
  after: string
}

export interface BookCleanReport {
  rules: BookCleanRuleReport[]
  changed: boolean
  changedChapters: number
  samples: BookCleanDiffSample[]
  diagnostics: Diagnostic[]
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

export interface BookPlanResult {
  bookId: string
  bookRevision: number
  plan: PlanPreview | null
  planError?: string
}

export interface BookSessionSnapshot {
  book: BookManifest
  outline: BookOutline
  recipe: Recipe
  plan?: PlanPreview | null
  planError?: string
}

export interface SplitChapterResult {
  state: BookState
  newChapterId: string
}

export interface MergeChaptersResult {
  state: BookState
  hostChapterId: string
}

export interface ApplyCleanResult {
  state: BookState
  report: BookCleanReport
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

export interface BookUpdatedEvent {
  bookId: string
  revision: number
  part: string
}
