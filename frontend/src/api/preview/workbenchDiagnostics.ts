import type { ChapterEntry, Diagnostic, OutlineStyle } from '@/types/workbench'
import { countRunes, type PreviewBookRecord } from './fixtures/bookFixture'

const TINY_CHAPTER_RUNES = 50
const HARD_OVERSIZED_RUNES = 40_000
const SMALL_SAMPLE_OVERSIZED_RUNES = 12_000
const AUTHOR_NOTE_MAX_BODY_RUNES = 400
const MAX_GAP_SPAN = 5000
const MAX_EXPANDED_GAP = 20

const LEVEL_NAMES: Record<number, string> = {
  1: 'part',
  2: 'volume',
  3: 'chapter',
  4: 'section',
}

const GLOBAL_DIAG_CODES = new Set([
  'textio.low_confidence',
  'textio.maybe_wrong_charset',
  'outline.low_structure_score',
])

const PRESERVED_NODE_DIAG_CODES = new Set([
  'outline.suspicious_title',
  'outline.author_note',
  'outline.recovered',
])

export function detectPreviewOutlineStyle(chapters: readonly ChapterEntry[]): OutlineStyle {
  let hasPart = false
  let hasVolume = false
  for (const ch of chapters) {
    if (ch.kind !== 'heading') continue
    if (ch.level === 1) hasPart = true
    else if (ch.level === 2) hasVolume = true
  }
  if (hasPart) return 'part_volume_chapter'
  if (hasVolume) return 'volume_chapter'
  return 'flat'
}

function isContainer(ch: ChapterEntry): boolean {
  if (ch.kind === 'front_matter' || ch.kind === 'full_text') return true
  return ch.kind === 'heading' && (ch.level === 1 || ch.level === 2)
}

function extractAsciiOrdinal(title: string): number | null {
  const m = title.match(/\b(\d{1,6})\b/)
  if (!m?.[1]) return null
  const val = Number.parseInt(m[1], 10)
  return Number.isFinite(val) ? val : null
}

/** 仅在标题含阿拉伯数字时同步更新预览模式章节序号，其余保持原值。 */
export function syncPreviewChapterOrdinal(ch: ChapterEntry, titleChanged: boolean): void {
  if (!ch.hasTitleLine || ch.kind !== 'heading') {
    ch.ordinal = null
    return
  }
  if (!titleChanged) return
  const parsed = extractAsciiOrdinal(ch.title)
  if (parsed !== null) ch.ordinal = parsed
}

/** 以预览书库当前活跃章节为事实源，同步刷新 outlineStyle 与 diagnostics（统一 line = -1）。 */
export function refreshPreviewDiagnostics(
  rec: PreviewBookRecord,
  touchedChapterIds?: ReadonlySet<string>,
): void {
  const chapters = rec.outline.chapters
  rec.book.outlineStyle = detectPreviewOutlineStyle(chapters)

  const activeById = new Map<string, ChapterEntry>()
  for (const ch of chapters) activeById.set(ch.id, ch)

  const preservedGlobal: Diagnostic[] = []
  const preservedNode: Diagnostic[] = []
  const seenGlobal = new Set<string>()
  const seenNode = new Set<string>()

  for (const diag of rec.book.diagnostics) {
    if (GLOBAL_DIAG_CODES.has(diag.code)) {
      if (seenGlobal.has(diag.code)) continue
      seenGlobal.add(diag.code)
      preservedGlobal.push({ ...diag, nodeId: undefined, line: -1 })
      continue
    }
    if (!PRESERVED_NODE_DIAG_CODES.has(diag.code) || !diag.nodeId) continue
    const ch = activeById.get(diag.nodeId)
    if (!ch || ch.edited || touchedChapterIds?.has(ch.id)) continue
    if (diag.code === 'outline.author_note') {
      const bodyRunes = countRunes(rec.bodies.get(ch.id) ?? '')
      if (isContainer(ch) || bodyRunes > AUTHOR_NOTE_MAX_BODY_RUNES) continue
    }
    const key = `${diag.code}:${ch.id}`
    if (seenNode.has(key)) continue
    seenNode.add(key)
    preservedNode.push({ ...diag, line: -1 })
  }

  if (chapters.length === 1 && chapters[0]!.kind === 'full_text') {
    rec.book.diagnostics = [
      ...preservedGlobal,
      { code: 'outline.no_heading', severity: 'info', nodeId: chapters[0]!.id, line: -1 },
    ]
    return
  }

  const computed: Diagnostic[] = []
  const hasVolume = chapters.some((ch) => ch.kind === 'heading' && ch.level === 2)
  let prevLevel = 0
  let prevTitle = ''
  let lastOrdIdx = -1
  let lastStart = 0
  let lastEnd = 0
  let crossedContainer = false

  chapters.forEach((ch, idx) => {
    if (ch.kind === 'heading') {
      if (prevLevel > 0 && ch.level > prevLevel + 1) {
        if (!(prevLevel === 1 && ch.level === 3 && !hasVolume)) {
          computed.push({
            code: 'outline.level_jump',
            severity: 'info',
            nodeId: ch.id,
            line: -1,
            params: {
              from: LEVEL_NAMES[prevLevel] ?? String(prevLevel),
              to: LEVEL_NAMES[ch.level] ?? String(ch.level),
            },
          })
        }
      }
      prevLevel = ch.level
    }

    if (ch.kind === 'heading' && (ch.level === 1 || ch.level === 2)) {
      crossedContainer = true
    } else if (ch.kind === 'heading' && ch.level === 3 && typeof ch.ordinal === 'number') {
      const ord = ch.ordinal
      const endOrd = typeof ch.ordinalEnd === 'number' && ch.ordinalEnd >= ord ? ch.ordinalEnd : ord
      if (lastOrdIdx < 0 || (ord === 1 && (crossedContainer || lastEnd > 1))) {
        lastOrdIdx = idx
        lastStart = ord
        lastEnd = endOrd
      } else if (ord === lastStart) {
        lastOrdIdx = idx
        if (endOrd > lastEnd) lastEnd = endOrd
      } else if (ord < lastStart) {
        if (!crossedContainer) {
          computed.push({
            code: 'outline.ordinal_reorder',
            severity: 'warning',
            nodeId: ch.id,
            line: -1,
            params: { from: String(lastEnd), to: String(ord) },
          })
        }
        lastOrdIdx = idx
        lastStart = ord
        lastEnd = endOrd
      } else {
        const gap = ord - lastEnd - 1
        if (gap > 0 && gap <= MAX_GAP_SPAN) {
          const after = chapters[lastOrdIdx]!.title
          if (gap <= MAX_EXPANDED_GAP) {
            for (let m = lastEnd + 1; m < ord; m += 1) {
              computed.push({
                code: 'outline.ordinal_gap',
                severity: 'warning',
                nodeId: ch.id,
                line: -1,
                params: { missing: String(m), after, before: ch.title },
              })
            }
          } else {
            computed.push({
              code: 'outline.ordinal_gap',
              severity: 'warning',
              nodeId: ch.id,
              line: -1,
              params: { missing: `${lastEnd + 1}..${ord - 1}`, after, before: ch.title },
            })
          }
        }
        lastOrdIdx = idx
        lastStart = ord
        lastEnd = endOrd
      }
      crossedContainer = false
    }

    if (ch.kind === 'front_matter' || ch.kind === 'full_text') return
    if (ch.title && ch.title === prevTitle) {
      computed.push({
        code: 'outline.duplicate_title',
        severity: 'warning',
        nodeId: ch.id,
        line: -1,
        params: { title: ch.title },
      })
    }
    prevTitle = ch.title

    if (isContainer(ch)) return
    const bodyRunes = countRunes(rec.bodies.get(ch.id) ?? '')
    if (bodyRunes < TINY_CHAPTER_RUNES) {
      computed.push({
        code: 'outline.tiny_chapter',
        severity: 'info',
        scope: 'chapter',
        source: 'diagnose',
        nodeId: ch.id,
        line: -1,
        params: { runes: String(bodyRunes) },
        actions:
          idx > 0
            ? [{ kind: 'attach_previous' }, { kind: 'delete_chapter' }]
            : [{ kind: 'delete_chapter' }],
      })
    }
    if (
      ch.runes > HARD_OVERSIZED_RUNES ||
      (chapters.length < 4 && ch.runes > SMALL_SAMPLE_OVERSIZED_RUNES)
    ) {
      computed.push({
        code: 'outline.oversized',
        severity: 'warning',
        scope: 'chapter',
        source: 'diagnose',
        nodeId: ch.id,
        line: -1,
        params: { runes: String(ch.runes) },
      })
    }
  })

  rec.book.diagnostics = [...preservedGlobal, ...computed, ...preservedNode]
}
