import type { Tone } from '@/constants/tone'
import { t } from '@/lib/i18n'
import { getHeadingLevelLabel, getRuleDisplayName, type RuleDisplayRef } from '@/presentation/task'
import type { Diagnostic, DiagnosticAction, DiagnosticSeverity } from '@/types/workbench'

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
  'outline.sparse_headings': 'diagnostics.codes.outlineSparseHeadings',
  'outline.dense_headings': 'diagnostics.codes.outlineDenseHeadings',
  'outline.oversized_front_matter': 'diagnostics.codes.outlineOversizedFrontMatter',
  'outline.toc_cluster': 'diagnostics.codes.outlineTocCluster',
  'outline.ordinal_gap': 'diagnostics.codes.outlineOrdinalGap',
  'outline.ordinal_reorder': 'diagnostics.codes.outlineOrdinalReorder',
  'outline.duplicate_ordinal': 'diagnostics.codes.outlineDuplicateOrdinal',
  'outline.ordinal_reset': 'diagnostics.codes.outlineOrdinalReset',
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

export function formatDiagnosticDetail(
  diag: Diagnostic,
  rules?: readonly RuleDisplayRef[],
): string {
  const key = DIAG_KEY_MAP[diag.code]
  if (!key) return diag.code
  const params: Record<string, string> = { ...diag.params }
  if (diag.code === 'outline.low_structure_score' && params.rule) {
    params.rule = getRuleDisplayName(params.rule, rules)
  }
  if (diag.code === 'outline.level_jump') {
    if (params.from) params.from = getHeadingLevelLabel(params.from)
    if (params.to) params.to = getHeadingLevelLabel(params.to)
  }
  if (diag.code === 'outline.oversized' && params.ratio && Number(params.ratio) >= 1.5) {
    return t('diagnostics.codes.outlineOversized.detailWithRatio', params)
  }
  return t(`${key}.detail`, params)
}

export function formatDiagnosticActionLabel(
  action: DiagnosticAction,
  rules?: readonly RuleDisplayRef[],
): string {
  switch (action.kind) {
    case 'split_at_line':
      return t('diagnostics.actions.splitHere')
    case 'attach_previous':
      return t('diagnostics.actions.attachPrevious')
    case 'delete_chapter':
      if (action.chapterIds && action.chapterIds.length > 1) {
        return t('diagnostics.actions.deleteChaptersCount', {
          count: String(action.chapterIds.length),
        })
      }
      return t('diagnostics.actions.deleteChapter')
    case 'switch_rule':
      return t('diagnostics.actions.switchRule', {
        rule: getRuleDisplayName(action.ruleId, rules),
      })
    case 'open_recognition':
      return t('diagnostics.actions.openRecognition')
    default:
      return action.kind
  }
}

export function formatChapterDiagnosticTooltip(codes: readonly string[]): string {
  return codes.map((code) => formatDiagnosticCodeTitle(code)).join(' · ')
}
