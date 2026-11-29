import type { Tone } from '@/constants/tone'
import { t } from '@/lib/i18n'
import type { Diagnostic, DiagnosticSeverity } from '@/types/workbench'

export function diagnosticSeverityTone(severity: DiagnosticSeverity): Tone {
  switch (severity) {
    case 'error':
      return 'danger'
    case 'warning':
      return 'warning'
    default:
      return 'info'
  }
}

const DIAG_KEY_MAP: Record<string, string> = {
  'textio.low_confidence': 'diagnostics.codes.textioLowConfidence',
  'textio.maybe_wrong_charset': 'diagnostics.codes.textioMaybeWrongCharset',
  'clean.mojibake_line': 'diagnostics.codes.cleanMojibakeLine',
  'outline.no_heading': 'diagnostics.codes.outlineNoHeading',
  'outline.low_structure_score': 'diagnostics.codes.outlineLowStructureScore',
  'outline.ordinal_gap': 'diagnostics.codes.outlineOrdinalGap',
  'outline.ordinal_reorder': 'diagnostics.codes.outlineOrdinalReorder',
  'outline.duplicate_title': 'diagnostics.codes.outlineDuplicateTitle',
  'outline.level_jump': 'diagnostics.codes.outlineLevelJump',
  'outline.oversized': 'diagnostics.codes.outlineOversized',
  'outline.tiny_chapter': 'diagnostics.codes.outlineTinyChapter',
  'outline.suspicious_title': 'diagnostics.codes.outlineSuspiciousTitle',
  'outline.author_note': 'diagnostics.codes.outlineAuthorNote',
  'outline.recovered': 'diagnostics.codes.outlineRecovered',
}

export function formatDiagnosticCodeTitle(code: string): string {
  const key = DIAG_KEY_MAP[code]
  return key ? t(`${key}.title`) : code
}

export function formatDiagnosticDetail(diag: Diagnostic): string {
  const key = DIAG_KEY_MAP[diag.code]
  if (!key) return diag.code
  return t(`${key}.detail`, diag.params ?? {})
}
