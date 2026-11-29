import { nextTick, type Ref } from 'vue'
import type { Virtualizer } from '@tanstack/vue-virtual'
import { findNextDiagnosticNodeId } from '@/domain/workbench'
import type { Diagnostic, OutlineNode } from '@/types/workbench'

export const OUTLINE_SELECT_ATTR = 'data-outline-select'

export interface OutlineKeyContext {
  allNodes: readonly OutlineNode[]
  visibleNodes: readonly OutlineNode[]
  diagnostics: readonly Diagnostic[]
  buttonNodeId: string | null
  selectedNodeId: string | null
  selectedNodeIds: readonly string[]
  batchSelectMode: boolean
  showBatchBar: boolean
}

export type OutlineKeyAction =
  | { type: 'select'; id: string }
  | { type: 'focus'; id: string }
  | { type: 'range-select'; id: string }
  | { type: 'toggle-multi'; id: string }
  | { type: 'clear-multi' }
  | { type: 'edit'; id: string }
  | { type: 'exclude'; targets: readonly string[] }

export function readOutlineSelectId(el: Element | null): string | null {
  return el?.getAttribute(OUTLINE_SELECT_ATTR) ?? null
}

function resolveMoveTarget(
  key: string,
  nodes: readonly OutlineNode[],
  currentIndex: number,
): OutlineNode | null {
  switch (key) {
    case 'ArrowDown':
      return nodes[Math.min(nodes.length - 1, Math.max(0, currentIndex + 1))] ?? null
    case 'ArrowUp':
      return nodes[Math.max(0, currentIndex - 1)] ?? null
    case 'Home':
      return nodes[0] ?? null
    case 'End':
      return nodes.at(-1) ?? null
    default:
      return null
  }
}

function resolveMoveAction(
  targetId: string,
  shiftKey: boolean,
  batchSelectMode: boolean,
): OutlineKeyAction {
  if (shiftKey) return { type: 'range-select', id: targetId }
  if (batchSelectMode) return { type: 'focus', id: targetId }
  return { type: 'select', id: targetId }
}

function resolveExcludeTargets(ctx: OutlineKeyContext, activeId: string | null): readonly string[] {
  if (ctx.batchSelectMode) return ctx.selectedNodeIds
  if (ctx.selectedNodeIds.length > 1) return ctx.selectedNodeIds
  if (activeId) return [activeId]
  return []
}

/** 将目录树的键盘事件解析为无副作用的语义动作。 */
export function resolveOutlineKeyAction(
  ev: KeyboardEvent,
  ctx: OutlineKeyContext,
): OutlineKeyAction | null {
  if (ev.altKey || ev.ctrlKey || ev.metaKey) return null

  if (ev.key === 'Escape') {
    if (ev.shiftKey || !ctx.showBatchBar) return null
    return { type: 'clear-multi' }
  }

  if (ctx.visibleNodes.length === 0) return null

  const activeId = ctx.buttonNodeId ?? ctx.selectedNodeId
  const currentIndex = ctx.visibleNodes.findIndex((node) => node.id === activeId)
  const moveTarget = resolveMoveTarget(ev.key, ctx.visibleNodes, currentIndex)
  if (moveTarget) {
    return resolveMoveAction(moveTarget.id, ev.shiftKey, ctx.batchSelectMode)
  }

  if (ev.key === ' ') {
    if (ev.shiftKey || !activeId) return null
    return { type: 'toggle-multi', id: activeId }
  }

  if (ev.key === 'F2') {
    if (ev.shiftKey || ctx.batchSelectMode || !activeId || currentIndex < 0) return null
    return { type: 'edit', id: activeId }
  }

  if (ev.key === 'Delete' || ev.key === 'Backspace') {
    if (ev.shiftKey) return null
    const targets = resolveExcludeTargets(ctx, activeId)
    if (targets.length === 0) return null
    return { type: 'exclude', targets }
  }

  const lowerKey = ev.key.toLowerCase()
  if (lowerKey === 'j' || lowerKey === 'k') {
    const direction = lowerKey === 'j' ? 1 : -1
    const nextId = findNextDiagnosticNodeId(ctx.allNodes, ctx.diagnostics, activeId, direction)
    if (!nextId) return null
    return { type: 'select', id: nextId }
  }

  return null
}

/** 管理虚拟化章节目录的滚动定位与键盘焦点恢复。 */
export function useOutlineFocus(
  scrollElement: Readonly<Ref<HTMLElement | null>>,
  virtualizer: Readonly<Ref<Virtualizer<HTMLElement, Element>>>,
  nodes: Readonly<Ref<readonly OutlineNode[]>>,
  selectNode: (id: string) => void,
) {
  let focusRequest = 0

  const focusRow = async (id: string) => {
    const index = nodes.value.findIndex((node) => node.id === id)
    if (index < 0) return
    const request = ++focusRequest
    virtualizer.value.scrollToIndex(index)
    await nextTick()
    if (request !== focusRequest) return
    const list = scrollElement.value
    const row = list?.querySelector<HTMLElement>(`[${OUTLINE_SELECT_ATTR}="${CSS.escape(id)}"]`)
    const target = row ?? list
    target?.focus({ preventScroll: true })
  }

  const selectAndFocus = (id: string) => {
    selectNode(id)
    void focusRow(id)
  }

  return { focusRow, selectAndFocus }
}
