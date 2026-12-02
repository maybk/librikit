import type { ChapterEntry, Diagnostic, DiagnosticSeverity } from '@/types/workbench'

export interface DiagnosticGroup {
  code: string
  severity: DiagnosticSeverity
  items: Diagnostic[]
}

const SEVERITY_ORDER: Record<DiagnosticSeverity, number> = {
  error: 0,
  warning: 1,
  info: 2,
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
    const existing = map.get(diag.code)
    if (existing) {
      existing.items.push(diag)
      if (SEVERITY_ORDER[diag.severity] < SEVERITY_ORDER[existing.severity]) {
        existing.severity = diag.severity
      }
    } else {
      map.set(diag.code, {
        code: diag.code,
        severity: diag.severity,
        items: [diag],
      })
    }
  }
  return Array.from(map.values()).sort((a, b) => {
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

export function collectSuspiciousChapterIds(diagnostics: readonly Diagnostic[]): string[] {
  const seen = new Set<string>()
  const ids: string[] = []
  for (const diag of diagnostics) {
    if (diag.code === 'outline.suspicious_title' && diag.nodeId && !seen.has(diag.nodeId)) {
      seen.add(diag.nodeId)
      ids.push(diag.nodeId)
    }
  }
  return ids
}
