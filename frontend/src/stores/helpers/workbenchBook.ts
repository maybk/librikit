import { workbenchApi } from '@/api/workbench'
import { readUserError } from '@/domain/error'
import { cloneRecipe, createDefaultRecipe } from '@/domain/workbench'
import { t } from '@/lib/i18n'
import type { ChapterDiffFlow } from '@/stores/helpers/workbenchDiff'
import {
  evictChapterEditorCacheForBook,
  type ChapterEditorFlow,
} from '@/stores/helpers/workbenchEditor'
import type { ChapterPreviewFlow } from '@/stores/helpers/workbenchPreview'
import type { WorkbenchReadingFlow } from '@/stores/helpers/workbenchReading'
import type { WorkbenchRuntimeState } from '@/stores/helpers/workbenchState'
import type { PresetItem } from '@/types/preset'
import type { Recipe, RecognitionSpec } from '@/types/recipe'
import type { Settings } from '@/types/settings'
import type { TaskSummary } from '@/types/task'
import type { ReRecognizeImpact } from '@/types/workbench'
import { deepClone } from '@/utils/clone'
import { validateRecipeDraft, validateRecognitionSpec } from '@/validate/recipe'

export interface WorkbenchBookDeps {
  getSettings: () => Settings
  getPresetById: (id: string) => PresetItem | undefined
  savePresetItem: (item: PresetItem) => Promise<PresetItem | null>
  upsertTask: (record: TaskSummary) => void
  onError: (err: unknown, fallback?: string) => void
  onInfo: (message: string) => void
  onSuccess: (message: string, options?: { actionLabel?: string; onAction?: () => void }) => void
  dismissOutlineUndo: () => void
}

export function buildRecipeFromPreset(settings: Settings, preset: PresetItem | undefined): Recipe {
  const base = createDefaultRecipe({
    defaultOutput: settings.defaultOutput,
    conflict: settings.conflict,
  })
  if (!preset || preset.kind !== 'recipe') return base
  return {
    version: 1,
    recognition: preset.recognition ? deepClone(preset.recognition) : base.recognition,
    clean: preset.clean ? deepClone(preset.clean) : base.clean,
    filter: preset.filter ? deepClone(preset.filter) : null,
    split: preset.split ? deepClone(preset.split) : base.split,
    output: preset.output
      ? {
          ...base.output,
          ...deepClone(preset.output),
          location: {
            ...base.output.location,
            ...preset.output.location,
          },
        }
      : base.output,
  }
}

export function createWorkbenchBookFlow(
  state: WorkbenchRuntimeState,
  preview: ChapterPreviewFlow,
  editor: ChapterEditorFlow,
  diff: ChapterDiffFlow,
  reading: WorkbenchReadingFlow,
  deps: WorkbenchBookDeps,
) {
  let transition = 0
  let pendingOperations = 0

  const startOperation = (bookId: string) => {
    pendingOperations += 1
    state.isBusy.value = true
    return () => {
      if (!state.isCurrent(bookId)) return
      pendingOperations = Math.max(0, pendingOperations - 1)
      state.isBusy.value = pendingOperations > 0
    }
  }

  const refreshSelectedContent = () => {
    const chId = state.selectedChapterId.value
    if (!chId) return
    if (editor.contentMode.value === 'edit') {
      void editor.loadChapterForEdit(chId, true)
    } else {
      void preview.loadChapterPreview(chId, { force: true })
    }
  }

  const applyClean = async (): Promise<boolean> => {
    const bookId = state.bookState.value?.book.id
    if (!bookId) return false
    await editor.flushPendingEdit()
    const finish = startOperation(bookId)
    try {
      const res = await workbenchApi.applyClean(bookId, state.recipe.value.clean)
      if (!state.isCurrent(bookId)) return false
      preview.invalidateCache()
      evictChapterEditorCacheForBook(bookId)
      diff.closeChapterDiff()
      state.acceptBookState(res.state, true)
      refreshSelectedContent()
      await preview.recomputePlan()
      if (res.report.changed) {
        await preview.previewClean()
        deps.onSuccess(
          t('workbench.notices.cleanApplied', { count: String(res.report.changedChapters) }),
        )
      } else {
        preview.acceptCleanReport(res.report)
        deps.onInfo(t('workbench.notices.cleanNoChanges'))
      }
      return true
    } catch (err) {
      if (state.isCurrent(bookId)) deps.onError(err)
      return false
    } finally {
      finish()
    }
  }

  const openBook = async (bookId: string): Promise<boolean> => {
    if (!bookId.trim()) return false
    const prior = state.bookState.value
    if (prior && prior.book.id !== bookId) {
      await editor.flushPendingEdit()
      await reading.flush()
    }
    const req = ++transition
    state.isOpening.value = true
    try {
      const opened = await workbenchApi.openBook(bookId)
      if (req !== transition) return false
      if (prior && prior.book.id !== bookId) {
        evictChapterEditorCacheForBook(prior.book.id)
        void workbenchApi.closeBook(prior.book.id).catch(() => {})
      }
      deps.dismissOutlineUndo()
      pendingOperations = 0
      state.isBusy.value = false
      state.recipe.value = opened.recipe
      state.selectedRecipeId.value = ''
      state.ignoredDiagnosticCodes.value = []
      state.selectedChapterId.value = null
      state.selectedChapterIds.value = []
      state.batchSelectMode.value = false
      state.highlightLine.value = null
      state.clearOutlineReveal()
      state.diagnosticsOpen.value = false
      state.plan.value = opened.plan ?? null
      state.planError.value = opened.planError || null
      state.cleanReport.value = null
      preview.clearPreview()
      editor.clearEditor()
      diff.closeChapterDiff()
      reading.clear()
      editor.contentMode.value = 'reading'

      state.acceptBookState({ book: opened.book, outline: opened.outline }, true)
      const savedPos = opened.readingPosition
      const matchedSavedChapter = savedPos
        ? opened.outline.chapters.find((c) => c.id === savedPos.chapterId)
        : undefined
      if (savedPos && matchedSavedChapter) {
        const clampedLine =
          matchedSavedChapter.lines <= 0
            ? 0
            : Math.min(Math.max(0, savedPos.line), matchedSavedChapter.lines - 1)
        state.selectedChapterId.value = matchedSavedChapter.id
        state.selectedChapterIds.value = [matchedSavedChapter.id]
        reading.prepareRestore(opened.book.id, { ...savedPos, line: clampedLine })
        state.requestOutlineReveal(matchedSavedChapter.id, { align: 'center' })
        void preview.loadChapterPreview(matchedSavedChapter.id, {
          targetLine: clampedLine,
          force: true,
        })
      } else if (state.selectedChapterId.value) {
        void preview.loadChapterPreview(state.selectedChapterId.value, { force: true })
      }
      preview.markCleanStale()
      await preview.recomputePlan()
      return req === transition
    } catch (err) {
      if (req === transition) deps.onError(err, t('workbench.notices.openFailed'))
      return false
    } finally {
      if (req === transition) state.isOpening.value = false
    }
  }

  const closeBook = async (): Promise<void> => {
    await editor.flushPendingEdit()
    await reading.flush()
    transition += 1
    state.isOpening.value = false
    pendingOperations = 0
    state.isBusy.value = false
    const current = state.bookState.value
    state.bookState.value = null
    state.selectedChapterId.value = null
    state.selectedChapterIds.value = []
    state.batchSelectMode.value = false
    state.highlightLine.value = null
    state.clearOutlineReveal()
    state.plan.value = null
    state.planError.value = null
    state.cleanReport.value = null
    preview.clearPreview()
    editor.clearEditor()
    diff.closeChapterDiff()
    reading.clear()
    deps.dismissOutlineUndo()
    if (current) {
      evictChapterEditorCacheForBook(current.book.id)
      await workbenchApi.closeBook(current.book.id).catch(() => {})
    }
  }

  const inspectReRecognizeImpact = async (): Promise<ReRecognizeImpact | null> => {
    const bookId = state.bookState.value?.book.id
    if (!bookId) return null
    await editor.flushPendingEdit()
    if (!state.isCurrent(bookId)) return null
    try {
      return await workbenchApi.inspectReRecognizeImpact(bookId)
    } catch (err) {
      deps.onError(err)
      return null
    }
  }

  const reRecognize = async (
    encoding: string,
    spec: RecognitionSpec,
    acknowledgeReset: boolean,
    successNotice?: string,
  ): Promise<boolean> => {
    const bookId = state.bookState.value?.book.id
    if (!bookId || validateRecognitionSpec(spec)) return false
    if (!acknowledgeReset) {
      await editor.flushPendingEdit()
    }
    const finish = startOperation(bookId)
    try {
      const next = await workbenchApi.reRecognize(bookId, encoding, spec, acknowledgeReset)
      if (!state.isCurrent(bookId)) return false
      preview.invalidateCache()
      evictChapterEditorCacheForBook(bookId)
      editor.clearEditor()
      diff.closeChapterDiff()
      reading.clear()
      deps.dismissOutlineUndo()
      state.recipe.value.recognition = next.book.recognition
      state.acceptBookState(next, true)
      if (state.selectedChapterId.value) {
        state.requestOutlineReveal(state.selectedChapterId.value, { align: 'auto' })
      }
      refreshSelectedContent()
      preview.markCleanStale()
      await preview.recomputePlan()
      if (successNotice) deps.onSuccess(successNotice)
      return true
    } catch (err) {
      if (state.isCurrent(bookId) && readUserError(err)?.code !== 'canceled') {
        deps.onError(err, t('workbench.notices.recognizeFailed'))
      }
      return false
    } finally {
      finish()
    }
  }

  const saveRecipe = async (): Promise<void> => {
    const bookId = state.bookState.value?.book.id
    if (!bookId || validateRecipeDraft(state.recipe.value)) return
    try {
      await workbenchApi.saveRecipe(bookId, state.recipe.value)
    } catch {
      // 配方静默保存失败不打断用户编辑，导出时会再次校验落盘。
    }
  }

  const applyPresetRecipe = async (presetId: string): Promise<void> => {
    state.selectedRecipeId.value = presetId
    const preset = deps.getPresetById(presetId)
    if (!preset || preset.kind !== 'recipe') return
    const next = buildRecipeFromPreset(deps.getSettings(), preset)
    // 切换配方时保留书籍当前的识别配置，避免静默触发破坏性重切。
    if (state.bookState.value) {
      next.recognition = cloneRecipe(state.recipe.value).recognition
    }
    state.recipe.value = next
    if (state.bookState.value) {
      void saveRecipe()
      preview.markCleanStale()
      await preview.recomputePlan()
    }
  }

  const saveCurrentAsRecipe = async (name: string): Promise<boolean> => {
    const cloned = cloneRecipe(state.recipe.value)
    const saved = await deps.savePresetItem({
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
    if (saved) state.selectedRecipeId.value = saved.id
    return Boolean(saved)
  }

  const executeExport = async (onOpenTasks?: () => void): Promise<TaskSummary | null> => {
    if (!state.bookState.value || !state.canExecute.value) return null
    await editor.flushPendingEdit()
    state.isExecuting.value = true
    try {
      const record = await workbenchApi.executeExport(
        state.bookState.value.book.id,
        state.recipe.value,
      )
      deps.upsertTask(record)
      deps.onSuccess(t('workbench.notices.taskQueued'), {
        actionLabel: onOpenTasks ? t('workbench.notices.viewTasks') : undefined,
        onAction: onOpenTasks,
      })
      return record
    } catch (err) {
      deps.onError(err, t('workbench.notices.executeFailed'))
      return null
    } finally {
      state.isExecuting.value = false
    }
  }

  return {
    openBook,
    closeBook,
    applyClean,
    inspectReRecognizeImpact,
    reRecognize,
    saveRecipe,
    applyPresetRecipe,
    saveCurrentAsRecipe,
    executeExport,
  }
}
