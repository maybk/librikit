import { ref, type Ref } from 'vue'
import { workbenchApi } from '@/api/workbench'
import { buildMergeDispositionUpdates } from '@/domain/workbench'
import type { HeadingLevel } from '@/types/recipe'
import type { Disposition, SessionSnapshot } from '@/types/workbench'

export interface WorkbenchEditsContext {
  snapshot: Ref<SessionSnapshot | null>
  selectedNodeId: Ref<string | null>
  selectedNodeIds: Ref<string[]>
  highlightLine: Ref<number | null>
  batchSelectMode: Ref<boolean>
  acceptSnapshot: (next: SessionSnapshot) => boolean
  loadNodePreview: (
    nodeId: string,
    options?: { targetLine?: number | null; force?: boolean },
  ) => Promise<void>
  recomputePlan: () => Promise<void>
  onError: (err: unknown) => void
}

export function createWorkbenchEditsFlow(ctx: WorkbenchEditsContext) {
  const { batchSelectMode } = ctx
  const selectionAnchorId = ref<string | null>(null)

  const selectNode = (nodeId: string, lineToHighlight: number | null = null) => {
    ctx.selectedNodeId.value = nodeId
    ctx.selectedNodeIds.value = [nodeId]
    selectionAnchorId.value = nodeId
    ctx.highlightLine.value = lineToHighlight
    void ctx.loadNodePreview(nodeId, { targetLine: lineToHighlight })
  }

  const toggleNodeSelection = (nodeId: string) => {
    const exists = ctx.selectedNodeIds.value.includes(nodeId)
    ctx.selectedNodeIds.value = exists
      ? ctx.selectedNodeIds.value.filter((id) => id !== nodeId)
      : [...ctx.selectedNodeIds.value, nodeId]
    ctx.selectedNodeId.value = nodeId
    selectionAnchorId.value = nodeId
    void ctx.loadNodePreview(nodeId)
  }

  const selectNodeRange = (targetNodeId: string) => {
    const nodes = ctx.snapshot.value?.outline.nodes ?? []
    if (nodes.length === 0) return
    const anchorId = selectionAnchorId.value ?? ctx.selectedNodeId.value ?? targetNodeId
    const startIdx = nodes.findIndex((n) => n.id === anchorId)
    const endIdx = nodes.findIndex((n) => n.id === targetNodeId)
    if (startIdx < 0 || endIdx < 0) {
      selectNode(targetNodeId)
      return
    }
    const lo = Math.min(startIdx, endIdx)
    const hi = Math.max(startIdx, endIdx)
    ctx.selectedNodeIds.value = nodes.slice(lo, hi + 1).map((n) => n.id)
    ctx.selectedNodeId.value = targetNodeId
    void ctx.loadNodePreview(targetNodeId)
  }

  const clearMultiSelection = () => {
    batchSelectMode.value = false
    ctx.selectedNodeIds.value = ctx.selectedNodeId.value ? [ctx.selectedNodeId.value] : []
    selectionAnchorId.value = ctx.selectedNodeId.value
  }

  const selectAdjacentNode = (delta: -1 | 1) => {
    const nodes = ctx.snapshot.value?.outline.nodes ?? []
    if (nodes.length === 0) return
    const curIdx = ctx.selectedNodeId.value
      ? nodes.findIndex((n) => n.id === ctx.selectedNodeId.value)
      : -1
    const nextIdx = curIdx < 0 ? 0 : Math.min(nodes.length - 1, Math.max(0, curIdx + delta))
    const nextNode = nodes[nextIdx]
    if (nextNode && nextNode.id !== ctx.selectedNodeId.value) {
      selectNode(nextNode.id)
    }
  }

  const setDispositions = async (updates: Record<string, Disposition>): Promise<boolean> => {
    const snap = ctx.snapshot.value
    if (!snap || Object.keys(updates).length === 0) return false
    try {
      ctx.acceptSnapshot(await workbenchApi.setDispositions(snap.id, updates))
      if (ctx.snapshot.value?.id !== snap.id) return false
      await ctx.recomputePlan()
      return ctx.snapshot.value?.id === snap.id
    } catch (err) {
      if (ctx.snapshot.value?.id === snap.id) ctx.onError(err)
      return false
    }
  }

  const mergeSelectedNodes = async (): Promise<boolean> => {
    const snap = ctx.snapshot.value
    if (!snap) return false
    const updates = buildMergeDispositionUpdates(snap.outline.nodes, ctx.selectedNodeIds.value)
    if (!updates) return false
    const hostId = Object.keys(updates)[0] ?? null
    if (!(await setDispositions(updates))) return false
    batchSelectMode.value = false
    if (hostId) {
      selectNode(hostId)
    }
    return true
  }

  const editNode = async (
    nodeId: string,
    title: string | null,
    level: HeadingLevel | null,
  ): Promise<void> => {
    const snap = ctx.snapshot.value
    if (!snap) return
    try {
      ctx.acceptSnapshot(await workbenchApi.editNode(snap.id, nodeId, title, level))
      if (ctx.snapshot.value?.id === snap.id) await ctx.recomputePlan()
    } catch (err) {
      if (ctx.snapshot.value?.id === snap.id) ctx.onError(err)
    }
  }

  const addManualSplit = async (
    line: number,
    title: string,
    level: HeadingLevel = 3,
  ): Promise<boolean> => {
    const snap = ctx.snapshot.value
    if (!snap) return false
    try {
      const next = await workbenchApi.addManualSplit(snap.id, line, title, level)
      if (!ctx.acceptSnapshot(next)) return false
      const created = next.outline.nodes.find((n) => n.range.startLine === line)
      if (created) {
        ctx.selectedNodeId.value = created.id
        ctx.selectedNodeIds.value = [created.id]
        selectionAnchorId.value = created.id
        ctx.highlightLine.value = line
        void ctx.loadNodePreview(created.id, { targetLine: line, force: true })
      }
      await ctx.recomputePlan()
      return ctx.snapshot.value?.id === snap.id
    } catch (err) {
      if (ctx.snapshot.value?.id === snap.id) ctx.onError(err)
      return false
    }
  }

  const removeManualSplit = async (line: number): Promise<boolean> => {
    const snap = ctx.snapshot.value
    if (!snap) return false
    try {
      const next = await workbenchApi.removeManualSplit(snap.id, line)
      if (!ctx.acceptSnapshot(next)) return false
      const enclosing = next.outline.nodes.find(
        (n) => line >= n.range.startLine && line <= n.range.endLine,
      )
      if (enclosing) {
        ctx.selectedNodeId.value = enclosing.id
        ctx.selectedNodeIds.value = [enclosing.id]
        selectionAnchorId.value = enclosing.id
        ctx.highlightLine.value = line
        void ctx.loadNodePreview(enclosing.id, { targetLine: line, force: true })
      }
      await ctx.recomputePlan()
      return ctx.snapshot.value?.id === snap.id
    } catch (err) {
      if (ctx.snapshot.value?.id === snap.id) ctx.onError(err)
      return false
    }
  }

  return {
    batchSelectMode,
    selectNode,
    toggleNodeSelection,
    selectNodeRange,
    clearMultiSelection,
    selectAdjacentNode,
    setDispositions,
    mergeSelectedNodes,
    editNode,
    addManualSplit,
    removeManualSplit,
  }
}
