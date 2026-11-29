import type {
  CleanRuleSpec,
  CleanSpec,
  FilterSpec,
  OutputSpec,
  RecognitionSpec,
  RuleSyntax,
  SplitSpec,
} from './recipe'

export type PresetKind = 'rule' | 'cleanset' | 'naming' | 'recipe'
export type PresetRuleLevel = 'part' | 'volume' | 'chapter' | 'section' | 'special'
export type ImportEntryStatus = 'new' | 'conflict' | 'invalid'
export type ImportSourceKind = 'librikit' | 'legado'
export type ImportConflictStrategy = 'rename' | 'skip'

export interface PresetItem {
  schema: string
  version: number
  kind: PresetKind
  id: string
  name?: string
  nameKey?: string
  builtin?: boolean
  enabled: boolean
  order?: number
  createdAt?: string
  updatedAt?: string

  level?: PresetRuleLevel
  syntax?: RuleSyntax
  pattern?: string
  example?: string
  maxTitleRunes?: number
  ignoreCase?: boolean

  rules?: CleanRuleSpec[]

  template?: string

  recognition?: RecognitionSpec | null
  clean?: CleanSpec | null
  filter?: FilterSpec | null
  split?: SplitSpec | null
  output?: OutputSpec | null

  brokenRefs?: string[]
}

export interface RuleMatchHit {
  line: number
  raw: string
  display: string
  ordinal?: number | null
}

export interface ImportPreviewEntry {
  item: PresetItem
  status: ImportEntryStatus
  sourceKind: ImportSourceKind
  warning?: string
}

export interface ImportResult {
  imported: PresetItem[]
  skipped: number
}
