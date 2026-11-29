import type { HeadingLevel } from '@/types/recipe'
import type { Disposition, Dispositions, OutlineNode } from '@/types/workbench'

export type DispositionBlockReason =
  | 'danglingAttachPrevious'
  | 'danglingAttachNext'
  | 'danglingAttachConflict'
  | 'noIncludedNodes'

export function getEffectiveDisposition(node: OutlineNode, edits: Dispositions): Disposition {
  return edits[node.id]?.disposition ?? node.disposition ?? 'include'
}

export function getEffectiveTitle(node: OutlineNode, edits: Dispositions): string {
  const override = edits[node.id]?.titleOverride
  if (typeof override === 'string' && override.trim().length > 0) {
    return override
  }
  return node.title.display || node.title.raw
}

export function getEffectiveLevel(node: OutlineNode, edits: Dispositions): HeadingLevel {
  return edits[node.id]?.levelOverride ?? node.level
}

export function validateDispositions(
  nodes: readonly OutlineNode[],
  edits: Dispositions,
): DispositionBlockReason | null {
  if (nodes.length === 0) return null
  let hasIncluded = false
  let pendingAttachNext = false
  for (const node of nodes) {
    const disp = getEffectiveDisposition(node, edits)
    switch (disp) {
      case 'attach_next':
        pendingAttachNext = true
        break
      case 'attach_previous':
        if (pendingAttachNext) return 'danglingAttachConflict'
        if (!hasIncluded) return 'danglingAttachPrevious'
        break
      case 'exclude':
        if (pendingAttachNext) return 'danglingAttachNext'
        break
      case 'include':
        pendingAttachNext = false
        hasIncluded = true
        break
    }
  }
  if (pendingAttachNext) return 'danglingAttachNext'
  if (!hasIncluded) return 'noIncludedNodes'
  return null
}

const naturalCollator = new Intl.Collator(undefined, {
  numeric: true,
  sensitivity: 'base',
})

export function naturalCompareNames(a: string, b: string): number {
  return naturalCollator.compare(a, b)
}
