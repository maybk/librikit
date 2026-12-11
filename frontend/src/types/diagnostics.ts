import type { HeadingLevel } from './recipe'

export type DiagnosticSeverity = 'info' | 'warning' | 'error'
export type DiagnosticScope = 'book' | 'chapter'
export type DiagnosticSource = 'textio' | 'clean' | 'outline' | 'diagnose' | (string & {})

export type DiagnosticActionKind =
  | 'split_at_line'
  | 'attach_previous'
  | 'delete_chapter'
  | 'switch_rule'
  | 'open_recognition'

export interface DiagnosticCandidate {
  line: number
  text: string
  ruleId?: string
  ordinal?: number | null
}

export interface DiagnosticAction {
  kind: DiagnosticActionKind | (string & {})
  line?: number
  title?: string
  level?: HeadingLevel
  ruleId?: string
  chapterIds?: string[]
}

export interface Diagnostic {
  code: string
  severity: DiagnosticSeverity
  scope?: DiagnosticScope
  source?: DiagnosticSource
  nodeId?: string
  line: number
  params?: Record<string, string>
  candidates?: DiagnosticCandidate[]
  actions?: DiagnosticAction[]
}
