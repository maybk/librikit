import type { CleanRuleSpec, CleanSpec } from '@/types/recipe'
import type { BookCleanDiffSample, BookCleanReport, BookCleanRuleReport } from '@/types/workbench'
import type { PreviewBookRecord } from './fixtures/bookFixture'

const AD_PATTERN = /(最新章节|免费阅读|www\.|http:\/\/|https:\/\/|求月票)/i

export function runPreviewClean(
  record: PreviewBookRecord,
  spec: CleanSpec,
): { report: BookCleanReport; cleanedBodies: Map<string, string> } {
  const activeRules = resolveEffectiveRules(spec)
  const ruleStats = new Map<string, BookCleanRuleReport>()
  const samples: BookCleanDiffSample[] = []
  const cleanedBodies = new Map<string, string>()
  let changedChapters = 0

  for (const rule of activeRules) {
    const id = rule.ref || rule.id || 'custom'
    if (!ruleStats.has(id)) {
      ruleStats.set(id, { ruleId: id, hits: 0, linesDel: 0, firstHits: [] })
    }
  }

  for (const ch of record.outline.chapters) {
    const original = record.bodies.get(ch.id) ?? ''
    if (!original) continue
    let lines = original.split('\n')
    let chapterChanged = false

    for (const rule of activeRules) {
      const ruleId = rule.ref || rule.id || 'custom'
      const stat = ruleStats.get(ruleId)!
      const nextLines: string[] = []
      let blankRun = 0

      lines.forEach((line, idx) => {
        if (rule.ref === 'builtin:trailing-space') {
          const trimmed = line.replace(/[ \t\u3000]+$/g, '')
          if (trimmed !== line) {
            stat.hits += 1
            chapterChanged = true
            recordHit(stat, samples, ch.id, ch.title, ruleId, idx, line, trimmed)
          }
          nextLines.push(trimmed)
          return
        }
        if (rule.ref === 'builtin:blank-lines') {
          const maxBlanks = Number(rule.params?.max ?? 1)
          if (line.trim() === '') {
            blankRun += 1
            if (blankRun > maxBlanks) {
              stat.hits += 1
              stat.linesDel += 1
              chapterChanged = true
              return
            }
          } else {
            blankRun = 0
          }
          nextLines.push(line)
          return
        }
        if (rule.ref === 'builtin:ad-lines') {
          if (AD_PATTERN.test(line)) {
            stat.hits += 1
            stat.linesDel += 1
            chapterChanged = true
            recordHit(stat, samples, ch.id, ch.title, ruleId, idx, line, '')
            return
          }
          nextLines.push(line)
          return
        }
        if (rule.kind === 'delete-line' && rule.pattern) {
          const matched = matchLine(
            line,
            rule.pattern,
            Boolean(rule.regex),
            Boolean(rule.caseSensitive),
          )
          if (matched) {
            stat.hits += 1
            stat.linesDel += 1
            chapterChanged = true
            recordHit(stat, samples, ch.id, ch.title, ruleId, idx, line, '')
            return
          }
          nextLines.push(line)
          return
        }
        if (rule.kind === 'replace' && rule.pattern) {
          const replaced = replaceLine(
            line,
            rule.pattern,
            rule.replacement ?? '',
            Boolean(rule.regex),
            Boolean(rule.caseSensitive),
          )
          if (replaced !== line) {
            stat.hits += 1
            chapterChanged = true
            recordHit(stat, samples, ch.id, ch.title, ruleId, idx, line, replaced)
          }
          nextLines.push(replaced)
          return
        }
        nextLines.push(line)
      })
      lines = nextLines
    }

    if (chapterChanged) {
      changedChapters += 1
      cleanedBodies.set(ch.id, lines.join('\n'))
    }
  }

  return {
    cleanedBodies,
    report: {
      rules: Array.from(ruleStats.values()),
      changed: changedChapters > 0,
      changedChapters,
      samples,
      diagnostics: [],
    },
  }
}

function resolveEffectiveRules(spec: CleanSpec): CleanRuleSpec[] {
  if (spec.rules && spec.rules.length > 0) {
    return spec.rules.filter((r) => r.enabled)
  }
  if (spec.set) {
    const base: CleanRuleSpec[] = [
      { ref: 'builtin:trailing-space', enabled: true },
      { ref: 'builtin:blank-lines', enabled: true, params: { max: 1 } },
    ]
    if (spec.set === 'builtin:clean-webnovel') {
      base.push({ ref: 'builtin:ad-lines', enabled: true })
    }
    return base
  }
  return []
}

function recordHit(
  stat: BookCleanRuleReport,
  samples: BookCleanDiffSample[],
  chapterId: string,
  chapterTitle: string,
  ruleId: string,
  line: number,
  before: string,
  after: string,
) {
  if (!stat.firstHits) stat.firstHits = []
  if (stat.firstHits.length < 20) stat.firstHits.push({ chapterId, line })
  if (samples.length < 40) {
    samples.push({ chapterId, chapterTitle, ruleId, line, before, after })
  }
}

function matchLine(
  line: string,
  pattern: string,
  isRegex: boolean,
  caseSensitive: boolean,
): boolean {
  if (isRegex) {
    try {
      return new RegExp(pattern, caseSensitive ? '' : 'i').test(line)
    } catch {
      return false
    }
  }
  return caseSensitive ? line.includes(pattern) : line.toLowerCase().includes(pattern.toLowerCase())
}

function replaceLine(
  line: string,
  pattern: string,
  replacement: string,
  isRegex: boolean,
  caseSensitive: boolean,
): string {
  if (isRegex) {
    try {
      return line.replace(new RegExp(pattern, caseSensitive ? 'g' : 'gi'), replacement)
    } catch {
      return line
    }
  }
  if (caseSensitive) return line.split(pattern).join(replacement)
  const escaped = pattern.replace(/[.*+?^${}()|[\]\\]/g, '\\$&')
  return line.replace(new RegExp(escaped, 'gi'), replacement)
}
