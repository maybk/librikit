import type { ChapterEntry, PlanPreview } from '@/types/workbench'

export const MANUAL_SPLIT_RULE_ID = 'manual:split'

export interface OutlineSummary {
  totalChapters: number
  totalRunes: number
  averageRunes: number
}

export interface SplitBoundaryMarker {
  fileIndex: number
  fileName: string
  isFirstInFile: boolean
  subPartIndex?: number
  subPartTotal?: number
}

export type MergeSelectionReason = 'tooFew' | 'nonAdjacent'

export interface MergeSelectionCheck {
  canMerge: boolean
  reason: MergeSelectionReason | null
  orderedChapterIds: string[]
}

export function computeOutlineSummary(chapters: readonly ChapterEntry[]): OutlineSummary {
  const totalChapters = chapters.length
  let totalRunes = 0
  for (const ch of chapters) {
    totalRunes += ch.runes
  }
  return {
    totalChapters,
    totalRunes,
    averageRunes: totalChapters > 0 ? Math.round(totalRunes / totalChapters) : 0,
  }
}

export function buildSplitBoundaryMap(plan?: PlanPreview | null): Map<string, SplitBoundaryMarker> {
  const map = new Map<string, SplitBoundaryMarker>()
  if (!plan) return map
  const contentFiles = plan.files.filter((f) => !f.isToc)
  if (contentFiles.length <= 1) return map

  for (const file of contentFiles) {
    const ids = file.nodeIds ?? []
    ids.forEach((chapterId, idx) => {
      if (map.has(chapterId)) return
      map.set(chapterId, {
        fileIndex: file.index,
        fileName: file.fileName,
        isFirstInFile: idx === 0,
        subPartIndex: file.subPartIndex,
        subPartTotal: file.subPartTotal,
      })
    })
  }
  return map
}

export function checkMergeSelection(
  chapters: readonly ChapterEntry[],
  selectedChapterIds: readonly string[],
): MergeSelectionCheck {
  const uniqueSet = new Set(selectedChapterIds)
  if (uniqueSet.size < 2) {
    return { canMerge: false, reason: 'tooFew', orderedChapterIds: [] }
  }
  const indices: number[] = []
  const orderedChapterIds: string[] = []
  chapters.forEach((ch, idx) => {
    if (uniqueSet.has(ch.id)) {
      indices.push(idx)
      orderedChapterIds.push(ch.id)
    }
  })
  if (indices.length < 2) {
    return { canMerge: false, reason: 'tooFew', orderedChapterIds: [] }
  }
  for (let i = 1; i < indices.length; i += 1) {
    if (indices[i]! !== indices[i - 1]! + 1) {
      return { canMerge: false, reason: 'nonAdjacent', orderedChapterIds }
    }
  }
  return { canMerge: true, reason: null, orderedChapterIds }
}

/** 与后端 SplitChapter 边界一致：有独立标题行时可从第 0 行起拆，无标题行时禁止拆第 0 行。 */
export function canSplitChapterAtLine(
  line: number,
  totalLines: number,
  hasTitleLine: boolean,
): boolean {
  if (totalLines <= 0) return false
  const minLine = hasTitleLine ? 0 : 1
  return line >= minLine && line < totalLines
}

export function suggestSplitTitleFromLine(rawLine: string, fallbackLabel: string): string {
  const cleaned = rawLine.trim().replace(/\s+/g, ' ')
  if (!cleaned) return fallbackLabel
  const chars = Array.from(cleaned)
  if (chars.length <= 60) return cleaned
  return chars.slice(0, 60).join('').trim()
}

const naturalCollator = new Intl.Collator(undefined, {
  numeric: true,
  sensitivity: 'base',
})

export function naturalCompareNames(a: string, b: string): number {
  return naturalCollator.compare(a, b)
}
