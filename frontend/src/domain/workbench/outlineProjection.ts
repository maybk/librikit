import type { Disposition, Dispositions, OutlineNode, PlanPreview } from '@/types/workbench'
import { getEffectiveDisposition } from './disposition'

export const MANUAL_SPLIT_RULE_ID = 'manual:split'

export interface OutlineSummary {
  totalNodes: number
  includedChapters: number
  totalRunes: number
  averageRunes: number
}

export interface MergedHostMeta {
  attachedCount: number
  totalRunes: number
  sourceNodeIds: string[]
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
  orderedNodeIds: string[]
}

export function computeOutlineSummary(
  nodes: readonly OutlineNode[],
  edits: Dispositions,
): OutlineSummary {
  let includedChapters = 0
  let totalRunes = 0
  for (const node of nodes) {
    const disp = getEffectiveDisposition(node, edits)
    if (disp === 'exclude') continue
    totalRunes += node.runes
    if (disp === 'include') {
      includedChapters += 1
    }
  }
  return {
    totalNodes: nodes.length,
    includedChapters,
    totalRunes,
    averageRunes: includedChapters > 0 ? Math.round(totalRunes / includedChapters) : 0,
  }
}

export function buildMergedHostMap(
  nodes: readonly OutlineNode[],
  edits: Dispositions,
): Map<string, MergedHostMeta> {
  const result = new Map<string, MergedHostMeta>()
  let pendingNext: OutlineNode[] = []
  let lastHostId: string | null = null

  for (const node of nodes) {
    const disp = getEffectiveDisposition(node, edits)
    if (disp === 'exclude') {
      pendingNext = []
      continue
    }
    if (disp === 'attach_next') {
      pendingNext.push(node)
      continue
    }
    if (disp === 'attach_previous') {
      if (lastHostId) {
        const host = result.get(lastHostId)
        if (host) {
          host.attachedCount += 1
          host.totalRunes += node.runes
          host.sourceNodeIds.push(node.id)
        }
      }
      continue
    }
    const sourceNodeIds = [...pendingNext.map((n) => n.id), node.id]
    const totalRunes = pendingNext.reduce((sum, n) => sum + n.runes, 0) + node.runes
    result.set(node.id, {
      attachedCount: pendingNext.length,
      totalRunes,
      sourceNodeIds,
    })
    lastHostId = node.id
    pendingNext = []
  }

  for (const [id, meta] of result) {
    if (meta.attachedCount === 0) {
      result.delete(id)
    }
  }
  return result
}

export function buildSplitBoundaryMap(plan?: PlanPreview | null): Map<string, SplitBoundaryMarker> {
  const map = new Map<string, SplitBoundaryMarker>()
  if (!plan) return map
  const contentFiles = plan.files.filter((f) => !f.isToc)
  if (contentFiles.length <= 1) return map

  for (const file of contentFiles) {
    const ids = file.nodeIds ?? []
    ids.forEach((nodeId, idx) => {
      if (map.has(nodeId)) return
      map.set(nodeId, {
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
  nodes: readonly OutlineNode[],
  selectedNodeIds: readonly string[],
): MergeSelectionCheck {
  const uniqueSet = new Set(selectedNodeIds)
  if (uniqueSet.size < 2) {
    return { canMerge: false, reason: 'tooFew', orderedNodeIds: [] }
  }
  const indices: number[] = []
  const orderedNodeIds: string[] = []
  nodes.forEach((node, idx) => {
    if (uniqueSet.has(node.id)) {
      indices.push(idx)
      orderedNodeIds.push(node.id)
    }
  })
  if (indices.length < 2) {
    return { canMerge: false, reason: 'tooFew', orderedNodeIds: [] }
  }
  for (let i = 1; i < indices.length; i += 1) {
    if (indices[i]! !== indices[i - 1]! + 1) {
      return { canMerge: false, reason: 'nonAdjacent', orderedNodeIds }
    }
  }
  return { canMerge: true, reason: null, orderedNodeIds }
}

export function buildMergeDispositionUpdates(
  nodes: readonly OutlineNode[],
  selectedNodeIds: readonly string[],
): Record<string, Disposition> | null {
  const check = checkMergeSelection(nodes, selectedNodeIds)
  if (!check.canMerge || check.orderedNodeIds.length < 2) return null
  const updates: Record<string, Disposition> = {}
  check.orderedNodeIds.forEach((id, idx) => {
    updates[id] = idx === 0 ? 'include' : 'attach_previous'
  })
  return updates
}

export function suggestSplitTitleFromLine(rawLine: string, fallbackLabel: string): string {
  const cleaned = rawLine.trim().replace(/\s+/g, ' ')
  if (!cleaned) return fallbackLabel
  const chars = Array.from(cleaned)
  if (chars.length <= 60) return cleaned
  return chars.slice(0, 60).join('').trim()
}
