import { ref, type Ref } from 'vue'
import { workbenchApi } from '@/api/workbench'
import { readUserError } from '@/domain/error'
import type { WorkbenchRuntimeState } from '@/stores/helpers/workbenchState'
import type { Recipe } from '@/types/recipe'
import type { BookCleanReport, OutputPreviewResult, PreviewViewMode } from '@/types/workbench'
import { validateRecipeDraft } from '@/validate/recipe'

const OUTPUT_PREVIEW_BYTES = 128 * 1024

export interface OutputPreviewTarget {
  fileIndex: number
  isToc: boolean
}

export function createWorkbenchPlanFlow(
  state: WorkbenchRuntimeState,
  previewMode: Ref<PreviewViewMode>,
  onError: (err: unknown) => void,
  isCleanStepActive: () => boolean,
) {
  const activeOutputTarget = ref<OutputPreviewTarget | null>(null)
  const outputPreview = ref<OutputPreviewResult | null>(null)
  const outputPreviewLoading = ref(false)

  let outputSeq = 0
  let planSeq = 0
  let cleanSeq = 0
  let cleanReportStale = true

  const clearPlanState = () => {
    outputSeq += 1
    planSeq += 1
    cleanSeq += 1
    cleanReportStale = true
    activeOutputTarget.value = null
    outputPreview.value = null
    outputPreviewLoading.value = false
  }

  const resolveOutputTarget = (
    requested?: OutputPreviewTarget | null,
  ): OutputPreviewTarget | null => {
    const files = state.plan.value?.files ?? []
    if (files.length === 0) return null
    const candidate = requested ?? activeOutputTarget.value
    if (candidate) {
      const match = files.find(
        (f) => Boolean(f.isToc) === candidate.isToc && f.index === candidate.fileIndex,
      )
      if (match) return { fileIndex: match.index, isToc: Boolean(match.isToc) }
    }
    const first = files[0]!
    return { fileIndex: first.index, isToc: Boolean(first.isToc) }
  }

  const loadOutputPreview = async (
    recipe: Recipe,
    requested?: OutputPreviewTarget | null,
  ): Promise<void> => {
    const current = state.bookState.value
    if (!current) return
    const target = resolveOutputTarget(requested)
    if (!target) {
      outputSeq += 1
      outputPreviewLoading.value = false
      activeOutputTarget.value = null
      outputPreview.value = null
      return
    }
    activeOutputTarget.value = target
    const reqId = ++outputSeq
    outputPreviewLoading.value = true
    try {
      const res = await workbenchApi.previewOutput(
        current.book.id,
        recipe,
        target.fileIndex,
        target.isToc,
        OUTPUT_PREVIEW_BYTES,
      )
      if (reqId !== outputSeq || !state.isCurrent(current.book.id)) return
      outputPreview.value = res
    } catch (err) {
      if (reqId === outputSeq && readUserError(err)?.code !== 'canceled') {
        outputPreview.value = null
        onError(err)
      }
    } finally {
      if (reqId === outputSeq) outputPreviewLoading.value = false
    }
  }

  const recomputePlan = async (): Promise<void> => {
    const bookId = state.bookState.value?.book.id
    if (!bookId || validateRecipeDraft(state.recipe.value)) return
    const req = ++planSeq
    try {
      const res = await workbenchApi.previewPlan(bookId, state.recipe.value)
      if (req !== planSeq || !state.isCurrent(bookId)) return
      state.plan.value = res.plan
      state.planError.value = res.planError || null
      if (previewMode.value === 'output') {
        void loadOutputPreview(state.recipe.value)
      }
    } catch (err) {
      if (req === planSeq && state.isCurrent(bookId) && readUserError(err)?.code !== 'canceled') {
        onError(err)
      }
    }
  }

  const previewClean = async (): Promise<void> => {
    const bookId = state.bookState.value?.book.id
    if (!bookId) return
    const req = ++cleanSeq
    try {
      const report = await workbenchApi.previewClean(bookId, state.recipe.value.clean)
      if (req !== cleanSeq || !state.isCurrent(bookId)) return
      state.cleanReport.value = report
      cleanReportStale = false
    } catch (err) {
      if (req === cleanSeq && state.isCurrent(bookId) && readUserError(err)?.code !== 'canceled') {
        onError(err)
      }
    }
  }

  const acceptCleanReport = (report: BookCleanReport) => {
    cleanSeq += 1
    state.cleanReport.value = report
    cleanReportStale = false
  }

  const markCleanStale = () => {
    cleanSeq += 1
    cleanReportStale = true
    state.cleanReport.value = null
    if (state.bookState.value && (isCleanStepActive() || previewMode.value === 'diff')) {
      void previewClean()
    }
  }

  const ensureCleanPreview = async (): Promise<void> => {
    if (!state.bookState.value || (!cleanReportStale && state.cleanReport.value)) return
    await previewClean()
  }

  return {
    activeOutputTarget,
    outputPreview,
    outputPreviewLoading,
    clearPlanState,
    loadOutputPreview,
    recomputePlan,
    previewClean,
    acceptCleanReport,
    markCleanStale,
    ensureCleanPreview,
  }
}
