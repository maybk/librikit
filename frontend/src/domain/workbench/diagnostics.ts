import type {
  ChapterEntry,
  Diagnostic,
  DiagnosticScope,
  DiagnosticSeverity,
} from '@/types/workbench'

export interface DiagnosticGroup {
  code: string
  scope: DiagnosticScope
  severity: DiagnosticSeverity
  items: Diagnostic[]
}

export interface ChapterDiagnosticBadge {
  severity: DiagnosticSeverity
  codes: string[]
}

const SEVERITY_ORDER: Record<DiagnosticSeverity, number> = {
  error: 0,
  warning: 1,
  info: 2,
}

const BOOK_LEVEL_CODES = new Set([
  'textio.low_confidence',
  'textio.maybe_wrong_charset',
  'outline.no_heading',
  'outline.low_structure_score',
  'outline.sparse_headings',
  'outline.dense_headings',
  'outline.oversized_front_matter',
])

export function resolveDiagnosticScope(diag: Diagnostic): DiagnosticScope {
  if (diag.scope === 'book' || diag.scope === 'chapter') return diag.scope
  if (BOOK_LEVEL_CODES.has(diag.code) || !diag.nodeId) return 'book'
  return 'chapter'
}

export function filterActiveDiagnostics(
  diagnostics: readonly Diagnostic[],
  ignoredCodes?: ReadonlySet<string>,
): Diagnostic[] {
  if (!ignoredCodes || ignoredCodes.size === 0) return [...diagnostics]
  return diagnostics.filter((diag) => !ignoredCodes.has(diag.code))
}

export function groupDiagnostics(
  diagnostics: readonly Diagnostic[],
  ignoredCodes?: ReadonlySet<string>,
): DiagnosticGroup[] {
  const map = new Map<string, DiagnosticGroup>()
  for (const diag of diagnostics) {
    if (ignoredCodes?.has(diag.code)) continue
    const scope = resolveDiagnosticScope(diag)
    const existing = map.get(diag.code)
    if (existing) {
      existing.items.push(diag)
      if (SEVERITY_ORDER[diag.severity] < SEVERITY_ORDER[existing.severity]) {
        existing.severity = diag.severity
      }
      if (scope === 'book') {
        existing.scope = 'book'
      }
    } else {
      map.set(diag.code, {
        code: diag.code,
        scope,
        severity: diag.severity,
        items: [diag],
      })
    }
  }
  return Array.from(map.values()).sort((a, b) => {
    const scopeDiff = (a.scope === 'book' ? 0 : 1) - (b.scope === 'book' ? 0 : 1)
    if (scopeDiff !== 0) return scopeDiff
    const sevDiff = SEVERITY_ORDER[a.severity] - SEVERITY_ORDER[b.severity]
    if (sevDiff !== 0) return sevDiff
    return b.items.length - a.items.length
  })
}

export function findNextDiagnosticChapterId(
  chapters: readonly ChapterEntry[],
  diagnostics: readonly Diagnostic[],
  currentChapterId: string | null,
  direction: 1 | -1,
): string | null {
  const diagChapterIds = new Set(
    diagnostics.map((d) => d.nodeId).filter((id): id is string => Boolean(id)),
  )
  const ordered = chapters.filter((ch) => diagChapterIds.has(ch.id)).map((ch) => ch.id)
  if (ordered.length === 0) return null
  if (!currentChapterId) return direction === 1 ? ordered[0]! : ordered[ordered.length - 1]!
  const idx = ordered.indexOf(currentChapterId)
  if (idx < 0) return ordered[0]!
  const nextIdx = (idx + direction + ordered.length) % ordered.length
  return ordered[nextIdx]!
}

export function buildChapterSeverityMap(
  diagnostics: readonly Diagnostic[],
): Map<string, DiagnosticSeverity> {
  const map = new Map<string, DiagnosticSeverity>()
  for (const diag of diagnostics) {
    if (!diag.nodeId) continue
    const prev = map.get(diag.nodeId)
    if (!prev || SEVERITY_ORDER[diag.severity] < SEVERITY_ORDER[prev]) {
      map.set(diag.nodeId, diag.severity)
    }
  }
  return map
}

export function buildChapterDiagnosticBadgeMap(
  diagnostics: readonly Diagnostic[],
): Map<string, ChapterDiagnosticBadge> {
  const map = new Map<string, ChapterDiagnosticBadge>()
  for (const diag of diagnostics) {
    if (!diag.nodeId) continue
    const cur = map.get(diag.nodeId)
    if (!cur) {
      map.set(diag.nodeId, { severity: diag.severity, codes: [diag.code] })
      continue
    }
    if (SEVERITY_ORDER[diag.severity] < SEVERITY_ORDER[cur.severity]) {
      cur.severity = diag.severity
    }
    if (cur.codes.length < 4 && !cur.codes.includes(diag.code)) {
      cur.codes.push(diag.code)
    }
  }
  return map
}

export function collectSuspiciousChapterIds(
  diagnostics: readonly Diagnostic[],
  chapters?: readonly ChapterEntry[],
): string[] {
  const firstChapterId = chapters && chapters.length > 0 ? chapters[0]!.id : null
  const seen = new Set<string>()
  const ids: string[] = []
  for (const diag of diagnostics) {
    if (
      diag.code === 'outline.suspicious_title' &&
      diag.nodeId &&
      diag.nodeId !== firstChapterId &&
      !seen.has(diag.nodeId)
    ) {
      seen.add(diag.nodeId)
      ids.push(diag.nodeId)
    }
  }
  return ids
}
