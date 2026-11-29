import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import { workbenchApi } from '@/api/workbench'
import { t } from '@/lib/i18n'
import {
  createDefaultRecipe,
  validateDispositions,
  type DispositionBlockReason,
} from '@/domain/workbench'
import { createWorkbenchEditsFlow } from '@/stores/helpers/workbenchEdits'
import { createNodePreviewFlow, type OutputPreviewTarget } from '@/stores/helpers/workbenchPreview'
import { createRecentFilesFlow } from '@/stores/helpers/workbenchRecent'
import { createWorkbenchSessionFlow } from '@/stores/helpers/workbenchSession'
import { useNoticeStore } from '@/stores/useNoticeStore'
import { usePresetsStore } from '@/stores/usePresetsStore'
import { useSettingsStore } from '@/stores/useSettingsStore'
import { useTasksStore } from '@/stores/useTasksStore'
import type { Recipe } from '@/types/recipe'
import type {
  BookMetadataPatch,
  BuiltinCleanDef,
  OutlineNode,
  PreviewViewMode,
  SessionSnapshot,
} from '@/types/workbench'
import { validateRecipeDraft } from '@/validate/recipe'

export type WorkbenchStepKey = 'recognition' | 'clean' | 'filter' | 'split' | 'output'

export const useWorkbenchStore = defineStore('workbench', () => {
  const noticeStore = useNoticeStore()
  const settingsStore = useSettingsStore()
  const presetsStore = usePresetsStore()
  const tasksStore = useTasksStore()

  const snapshot = ref<SessionSnapshot | null>(null)
  const recipe = ref<Recipe>(createDefaultRecipe())
  const selectedRecipeId = ref('')
  const selectedNodeId = ref<string | null>(null)
  const selectedNodeIds = ref<string[]>([])
  const activeStep = ref<WorkbenchStepKey>('recognition')
  const stepPanelCollapsed = ref(false)
  const diagnosticsOpen = ref(false)
  const ignoredDiagnosticCodes = ref<string[]>([])
  const highlightLine = ref<number | null>(null)
  const batchSelectMode = ref(false)

  const recentFlow = createRecentFilesFlow((err) => noticeStore.showError(err))
  const supportedCharsets = ref<string[]>(['UTF-8', 'GB18030'])
  const builtinCleanDefs = ref<BuiltinCleanDef[]>([])
  const metadataLoaded = ref(false)
  const isOpening = ref(false)
  const isAddingBook = ref(false)
  const isBusy = ref(false)
  const isExecuting = ref(false)

  const preview = createNodePreviewFlow(snapshot, (err) => noticeStore.showError(err))

  const selectedNode = computed<OutlineNode | null>(() => {
    if (!snapshot.value || !selectedNodeId.value) return null
    return snapshot.value.outline.nodes.find((n) => n.id === selectedNodeId.value) ?? null
  })

  const previewNode = computed<OutlineNode | null>(() => {
    if (!snapshot.value || !preview.previewNodeId.value) return null
    return snapshot.value.outline.nodes.find((n) => n.id === preview.previewNodeId.value) ?? null
  })

  const activeBookName = computed(() => {
    const snap = snapshot.value
    if (!snap) return ''
    if (!snap.isMerge && snap.source.path) {
      const matched = recentFlow.recentFiles.value.find((item) => item.path === snap.source.path)
      if (matched?.name) return matched.name
    }
    return snap.source.name
  })

  const dispositionBlockReason = computed<DispositionBlockReason | null>(() =>
    snapshot.value
      ? validateDispositions(snapshot.value.outline.nodes, snapshot.value.edits)
      : null,
  )

  const blockingReasonKey = computed<string | null>(() => {
    if (!snapshot.value) return null
    if (dispositionBlockReason.value) return `workbench.blocking.${dispositionBlockReason.value}`
    const issue = validateRecipeDraft(recipe.value)
    if (issue) return `workbench.blocking.${issue}`
    return snapshot.value.planError || null
  })

  const isReadyToExecute = computed(
    () =>
      Boolean(snapshot.value) &&
      !isExecuting.value &&
      !blockingReasonKey.value &&
      Boolean(snapshot.value?.plan && snapshot.value.plan.files.length > 0),
  )

  const canExecute = computed(() => isReadyToExecute.value && !isBusy.value)

  const activeFilterMatchedIds = computed<ReadonlySet<string> | null>(() => {
    const filter = recipe.value.filter
    const ids = snapshot.value?.plan?.matchedNodeIds
    if (!filter || filter.conditions.length === 0 || !ids) return null
    return new Set(ids)
  })

  const sessionFlow = createWorkbenchSessionFlow({
    snapshot,
    recipe,
    selectedRecipeId,
    selectedNodeId,
    selectedNodeIds,
    ignoredDiagnosticCodes,
    highlightLine,
    diagnosticsOpen,
    batchSelectMode,
    isOpening,
    isBusy,
    isExecuting,
    canExecute,
    previewMode: preview.previewMode,
    clearPreview: preview.clearPreview,
    loadNodePreview: preview.loadNodePreview,
    loadOutputPreview: preview.loadOutputPreview,
    refreshRecentFiles: recentFlow.refreshRecentFiles,
    getSettings: () => settingsStore.settings,
    getPresetById: (id) => presetsStore.getById(id),
    savePresetItem: (item) => presetsStore.saveItem(item),
    upsertTask: (record) => tasksStore.upsertTask(record),
    onError: (err, fallback) => noticeStore.showError(err, fallback),
    onInfo: (msg) => noticeStore.showInfo(msg),
    onSuccess: (msg, options) => noticeStore.showSuccess(msg, options),
  })

  const editsFlow = createWorkbenchEditsFlow({
    snapshot,
    selectedNodeId,
    selectedNodeIds,
    highlightLine,
    batchSelectMode,
    acceptSnapshot: sessionFlow.acceptSnapshot,
    loadNodePreview: preview.loadNodePreview,
    recomputePlan: sessionFlow.recomputePlan,
    onError: (err) => noticeStore.showError(err),
  })

  const loadMetadata = async (): Promise<void> => {
    try {
      const [recent, charsets, cleanDefs] = await Promise.all([
        workbenchApi.listRecent(),
        workbenchApi.supportedCharsets(),
        workbenchApi.builtinCleanRules(),
      ])
      recentFlow.setRecentFiles(recent)
      supportedCharsets.value = charsets
      builtinCleanDefs.value = cleanDefs
      metadataLoaded.value = true
    } catch (err) {
      noticeStore.showError(err)
    }
  }

  const setPreviewMode = (mode: PreviewViewMode) => {
    preview.previewMode.value = mode
    if (mode === 'output' && snapshot.value) {
      void preview.loadOutputPreview(recipe.value)
    }
  }

  const openOutputFilePreview = (target: OutputPreviewTarget) => {
    preview.previewMode.value = 'output'
    void preview.loadOutputPreview(recipe.value, target)
  }

  const jumpToLine = (line: number) => {
    const node = snapshot.value?.outline.nodes.find(
      (n) => line >= n.range.startLine && line <= n.range.endLine,
    )
    if (node) {
      preview.previewMode.value = 'source'
      editsFlow.selectNode(node.id, line)
    }
  }

  const ignoreDiagnosticCode = (code: string) => {
    if (!ignoredDiagnosticCodes.value.includes(code)) {
      ignoredDiagnosticCodes.value = [...ignoredDiagnosticCodes.value, code]
    }
  }

  const toggleStepPanel = () => {
    stepPanelCollapsed.value = !stepPanelCollapsed.value
  }

  const addRecentBook = async (path: string, meta: BookMetadataPatch): Promise<boolean> => {
    isAddingBook.value = true
    try {
      const ok = await recentFlow.addRecentBook(path, meta)
      if (ok) {
        noticeStore.showSuccess(t('workbench.bookDialog.addedNotice'))
      }
      return ok
    } finally {
      isAddingBook.value = false
    }
  }

  const updateRecentMetadata = async (path: string, patch: BookMetadataPatch): Promise<boolean> => {
    const ok = await recentFlow.updateRecentMetadata(path, patch)
    if (ok) {
      noticeStore.showSuccess(t('workbench.bookDialog.updatedNotice'))
    }
    return ok
  }

  return {
    snapshot,
    recipe,
    selectedRecipeId,
    selectedNodeId,
    selectedNodeIds,
    selectedNode,
    previewNode,
    activeBookName,
    activeStep,
    stepPanelCollapsed,
    diagnosticsOpen,
    ignoredDiagnosticCodes,
    previewMode: preview.previewMode,
    diffMode: preview.diffMode,
    highlightLine,
    batchSelectMode,
    recentFiles: recentFlow.recentFiles,
    supportedCharsets,
    builtinCleanDefs,
    metadataLoaded,
    isOpening,
    isAddingBook,
    isBusy,
    isExecuting,
    previewLines: preview.previewLines,
    previewStartLine: preview.previewStartLine,
    previewEndLine: preview.previewEndLine,
    previewTotalLines: preview.previewTotalLines,
    previewHasPrev: preview.previewHasPrev,
    previewTruncated: preview.previewTruncated,
    previewLoading: preview.previewLoading,
    previewLoadingMore: preview.previewLoadingMore,
    activeOutputTarget: preview.activeOutputTarget,
    outputPreview: preview.outputPreview,
    outputPreviewLoading: preview.outputPreviewLoading,
    blockingReasonKey,
    isReadyToExecute,
    canExecute,
    activeFilterMatchedIds,
    acceptSnapshot: sessionFlow.acceptSnapshot,
    loadMetadata,
    loadNodePreview: preview.loadNodePreview,
    loadMorePreview: preview.loadMorePreview,
    loadPrevPreview: preview.loadPrevPreview,
    setPreviewMode,
    openOutputFilePreview,
    selectNode: editsFlow.selectNode,
    toggleNodeSelection: editsFlow.toggleNodeSelection,
    selectNodeRange: editsFlow.selectNodeRange,
    clearMultiSelection: editsFlow.clearMultiSelection,
    selectAdjacentNode: editsFlow.selectAdjacentNode,
    jumpToLine,
    openFile: sessionFlow.openFile,
    parseBookFilename: recentFlow.parseBookFilename,
    addRecentBook,
    updateRecentMetadata,
    removeRecentFile: recentFlow.removeRecentFile,
    clearRecentFiles: recentFlow.clearRecentFiles,
    attachSessionSnapshot: sessionFlow.attachSessionSnapshot,
    closeSession: sessionFlow.closeSession,
    setEncoding: sessionFlow.setEncoding,
    recomputeRecognition: sessionFlow.recomputeRecognition,
    setDispositions: editsFlow.setDispositions,
    mergeSelectedNodes: editsFlow.mergeSelectedNodes,
    editNode: editsFlow.editNode,
    addManualSplit: editsFlow.addManualSplit,
    removeManualSplit: editsFlow.removeManualSplit,
    previewClean: sessionFlow.previewClean,
    recomputePlan: sessionFlow.recomputePlan,
    applyPresetRecipe: sessionFlow.applyPresetRecipe,
    saveCurrentAsRecipe: sessionFlow.saveCurrentAsRecipe,
    execute: sessionFlow.execute,
    ignoreDiagnosticCode,
    toggleStepPanel,
  }
})
