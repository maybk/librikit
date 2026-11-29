import type { ComputedRef, Ref } from 'vue'
import { workbenchApi } from '@/api/workbench'
import { readUserError } from '@/domain/error'
import { cloneRecipe } from '@/domain/workbench'
import { t } from '@/lib/i18n'
import { buildRecipeFromPreset } from '@/stores/helpers/workbenchPreview'
import type { PresetItem } from '@/types/preset'
import type { Recipe } from '@/types/recipe'
import type { Settings } from '@/types/settings'
import type { TaskRecord } from '@/types/task'
import type { PreviewViewMode, SessionSnapshot } from '@/types/workbench'
import { validateRecipeDraft, validateRecognitionSpec } from '@/validate/recipe'

export interface WorkbenchSessionContext {
  snapshot: Ref<SessionSnapshot | null>
  recipe: Ref<Recipe>
  selectedRecipeId: Ref<string>
  selectedNodeId: Ref<string | null>
  selectedNodeIds: Ref<string[]>
  ignoredDiagnosticCodes: Ref<string[]>
  highlightLine: Ref<number | null>
  diagnosticsOpen: Ref<boolean>
  batchSelectMode: Ref<boolean>
  isOpening: Ref<boolean>
  isBusy: Ref<boolean>
  isExecuting: Ref<boolean>
  canExecute: ComputedRef<boolean>
  previewMode: Ref<PreviewViewMode>
  clearPreview: () => void
  loadNodePreview: (
    nodeId: string,
    options?: { targetLine?: number | null; force?: boolean },
  ) => Promise<void>
  loadOutputPreview: (recipe: Recipe) => Promise<void>
  refreshRecentFiles: () => Promise<void>
  getSettings: () => Settings
  getPresetById: (id: string) => PresetItem | undefined
  savePresetItem: (item: PresetItem) => Promise<PresetItem | null>
  upsertTask: (record: TaskRecord) => void
  onError: (err: unknown, fallback?: string) => void
  onInfo: (message: string) => void
  onSuccess: (message: string, options?: { actionLabel?: string; onAction?: () => void }) => void
}

export function createWorkbenchSessionFlow(ctx: WorkbenchSessionContext) {
  let transition = 0
  let pendingOperations = 0
  let cleanSeq = 0

  const isCurrent = (sessionId: string) => ctx.snapshot.value?.id === sessionId

  const acceptSnapshot = (
    next: SessionSnapshot,
    options: { force?: boolean; preservePlan?: boolean } = {},
  ): boolean => {
    const force = Boolean(options.force)
    const preservePlan = Boolean(options.preservePlan)
    const current = ctx.snapshot.value
    if (!force && (!current || current.id !== next.id || next.revision <= current.revision)) {
      return false
    }
    const sameSession = Boolean(current && current.id === next.id)
    const prevDropped = sameSession ? (current?.droppedEdits ?? 0) : 0
    const committed: SessionSnapshot =
      preservePlan && sameSession && !next.plan && !next.planError && current?.plan
        ? { ...next, plan: current.plan }
        : next
    ctx.snapshot.value = committed
    if ((committed.droppedEdits ?? 0) > prevDropped) {
      ctx.onInfo(t('workbench.notices.droppedEdits', { count: String(committed.droppedEdits) }))
    }
    const nodes = committed.outline.nodes
    if (nodes.length > 0) {
      if (!ctx.selectedNodeId.value || !nodes.some((n) => n.id === ctx.selectedNodeId.value)) {
        ctx.selectedNodeId.value = nodes[0]!.id
        ctx.selectedNodeIds.value = [ctx.selectedNodeId.value]
      } else {
        const validSet = new Set(nodes.map((n) => n.id))
        ctx.selectedNodeIds.value = ctx.selectedNodeIds.value.filter((id) => validSet.has(id))
        if (ctx.selectedNodeIds.value.length === 0) {
          ctx.selectedNodeIds.value = [ctx.selectedNodeId.value]
        }
      }
    } else {
      ctx.selectedNodeId.value = null
      ctx.selectedNodeIds.value = []
    }
    return true
  }

  const recomputePlan = async (): Promise<void> => {
    const sessionId = ctx.snapshot.value?.id
    if (!sessionId) return
    if (validateRecipeDraft(ctx.recipe.value)) return
    try {
      const accepted = acceptSnapshot(await workbenchApi.previewPlan(sessionId, ctx.recipe.value))
      if (accepted && ctx.previewMode.value === 'output') {
        void ctx.loadOutputPreview(ctx.recipe.value)
      }
    } catch (err) {
      if (isCurrent(sessionId) && readUserError(err)?.code !== 'canceled') {
        ctx.onError(err)
      }
    }
  }

  const bootstrapSession = async (snap: SessionSnapshot) => {
    const settings = ctx.getSettings()
    const defId = settings.defaultRecipe
    const preset = defId ? ctx.getPresetById(defId) : undefined
    ctx.selectedRecipeId.value = preset?.kind === 'recipe' ? preset.id : ''
    ctx.recipe.value = buildRecipeFromPreset(settings, preset)
    ctx.ignoredDiagnosticCodes.value = []
    ctx.selectedNodeId.value = null
    ctx.selectedNodeIds.value = []
    ctx.clearPreview()
    ctx.batchSelectMode.value = false
    ctx.highlightLine.value = null
    ctx.diagnosticsOpen.value = false
    acceptSnapshot(snap, { force: true })
    if (ctx.selectedNodeId.value) {
      void ctx.loadNodePreview(ctx.selectedNodeId.value, { force: true })
    }
    const sessionId = snap.id
    const req = ++cleanSeq
    try {
      acceptSnapshot(await workbenchApi.previewClean(sessionId, ctx.recipe.value.clean, false))
    } catch (err) {
      if (req === cleanSeq && isCurrent(sessionId) && readUserError(err)?.code !== 'canceled') {
        ctx.onError(err)
      }
    }
    if (req === cleanSeq && isCurrent(sessionId)) await recomputePlan()
  }

  const switchSession = async (snap: SessionSnapshot) => {
    const prior = ctx.snapshot.value
    cleanSeq++
    pendingOperations = 0
    ctx.isBusy.value = false
    const ready = bootstrapSession(snap)
    if (prior && prior.id !== snap.id) {
      void workbenchApi.close(prior.id).catch(() => {})
    }
    await ready
  }

  const openFile = async (path: string, encoding = ''): Promise<boolean> => {
    if (!path.trim()) return false
    const request = ++transition
    ctx.isOpening.value = true
    try {
      const opened = await workbenchApi.open(path, encoding)
      if (request !== transition) {
        void workbenchApi.close(opened.id).catch(() => {})
        return false
      }
      await switchSession(opened)
      if (request !== transition) return false
      await ctx.refreshRecentFiles()
      return request === transition
    } catch (err) {
      if (request === transition) ctx.onError(err, t('workbench.notices.openFailed'))
      return false
    } finally {
      if (request === transition) ctx.isOpening.value = false
    }
  }

  const attachSessionSnapshot = async (snap: SessionSnapshot): Promise<void> => {
    transition++
    ctx.isOpening.value = false
    await switchSession(snap)
  }

  const closeSession = async (): Promise<void> => {
    transition++
    cleanSeq++
    ctx.isOpening.value = false
    pendingOperations = 0
    ctx.isBusy.value = false
    const current = ctx.snapshot.value
    ctx.snapshot.value = null
    ctx.selectedNodeId.value = null
    ctx.selectedNodeIds.value = []
    ctx.batchSelectMode.value = false
    ctx.clearPreview()
    if (current) {
      await workbenchApi.close(current.id).catch(() => {})
      void ctx.refreshRecentFiles()
    }
  }

  const startOperation = (sessionId: string) => {
    pendingOperations++
    ctx.isBusy.value = true
    return () => {
      if (!isCurrent(sessionId)) return
      pendingOperations--
      ctx.isBusy.value = pendingOperations > 0
    }
  }

  const refreshRecognition = async (
    sessionId: string,
    request: () => Promise<SessionSnapshot>,
    fallback: string,
  ): Promise<void> => {
    const finish = startOperation(sessionId)
    try {
      acceptSnapshot(await request(), { preservePlan: true })
      if (!isCurrent(sessionId)) return
      if (ctx.selectedNodeId.value) {
        void ctx.loadNodePreview(ctx.selectedNodeId.value, { force: true })
      }
      await recomputePlan()
      if (isCurrent(sessionId)) void ctx.refreshRecentFiles()
    } catch (err) {
      if (isCurrent(sessionId) && readUserError(err)?.code !== 'canceled')
        ctx.onError(err, fallback)
    } finally {
      finish()
    }
  }

  const setEncoding = async (charset: string): Promise<void> => {
    const snap = ctx.snapshot.value
    if (!snap || snap.isMerge) return
    const currentSpec = ctx.recipe.value.recognition
    const safeSpec = validateRecognitionSpec(currentSpec)
      ? { mode: 'auto' as const, markdownHeadings: currentSpec.markdownHeadings }
      : currentSpec
    await refreshRecognition(
      snap.id,
      () => workbenchApi.setEncoding(snap.id, charset, safeSpec),
      t('workbench.notices.encodingFailed'),
    )
  }

  const recomputeRecognition = async (): Promise<void> => {
    const sessionId = ctx.snapshot.value?.id
    if (!sessionId) return
    if (validateRecognitionSpec(ctx.recipe.value.recognition)) return
    await refreshRecognition(
      sessionId,
      () => workbenchApi.recognize(sessionId, ctx.recipe.value.recognition),
      t('workbench.notices.recognizeFailed'),
    )
  }

  const previewClean = async (fullScan = false): Promise<void> => {
    const sessionId = ctx.snapshot.value?.id
    if (!sessionId) return
    const req = ++cleanSeq
    try {
      acceptSnapshot(await workbenchApi.previewClean(sessionId, ctx.recipe.value.clean, fullScan))
      if (req === cleanSeq && isCurrent(sessionId)) await recomputePlan()
    } catch (err) {
      if (req === cleanSeq && isCurrent(sessionId) && readUserError(err)?.code !== 'canceled') {
        ctx.onError(err)
      }
    }
  }

  const applyPresetRecipe = async (presetId: string): Promise<void> => {
    ctx.selectedRecipeId.value = presetId
    const preset = ctx.getPresetById(presetId)
    if (!preset || preset.kind !== 'recipe') return
    ctx.recipe.value = buildRecipeFromPreset(ctx.getSettings(), preset)
    const sessionId = ctx.snapshot.value?.id
    if (sessionId) {
      await recomputeRecognition()
      if (isCurrent(sessionId)) await previewClean(false)
    }
  }

  const saveCurrentAsRecipe = async (name: string): Promise<boolean> => {
    const cloned = cloneRecipe(ctx.recipe.value)
    const saved = await ctx.savePresetItem({
      schema: 'librikit/preset',
      version: 1,
      kind: 'recipe',
      id: '',
      name,
      enabled: true,
      recognition: cloned.recognition,
      clean: cloned.clean,
      filter: cloned.filter,
      split: cloned.split,
      output: cloned.output,
    })
    if (saved) ctx.selectedRecipeId.value = saved.id
    return Boolean(saved)
  }

  const execute = async (onOpenTasks?: () => void): Promise<TaskRecord | null> => {
    if (!ctx.snapshot.value || !ctx.canExecute.value) return null
    ctx.isExecuting.value = true
    try {
      const record = await workbenchApi.execute(ctx.snapshot.value.id, ctx.recipe.value)
      ctx.upsertTask(record)
      ctx.onSuccess(t('workbench.notices.taskQueued'), {
        actionLabel: onOpenTasks ? t('workbench.notices.viewTasks') : undefined,
        onAction: onOpenTasks,
      })
      return record
    } catch (err) {
      ctx.onError(err, t('workbench.notices.executeFailed'))
      return null
    } finally {
      ctx.isExecuting.value = false
    }
  }

  return {
    acceptSnapshot,
    recomputePlan,
    openFile,
    attachSessionSnapshot,
    closeSession,
    setEncoding,
    recomputeRecognition,
    previewClean,
    applyPresetRecipe,
    saveCurrentAsRecipe,
    execute,
  }
}
