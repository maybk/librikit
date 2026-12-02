import { computed, ref } from 'vue'
import { createDefaultRecipe } from '@/domain/workbench'
import type { Recipe } from '@/types/recipe'
import type {
  BookCleanReport,
  BookManifest,
  BookState,
  ChapterMutationResult,
  OutlineRevealRequest,
  PlanPreview,
} from '@/types/workbench'
import { validateRecipeDraft } from '@/validate/recipe'

/** 聚合单书工作台核心响应式状态与修订号单调更新逻辑，消除各流程模块之间的环依赖与冗余参数袋。 */
export function createWorkbenchState(onManifestAccepted: (manifest: BookManifest) => void) {
  const bookState = ref<BookState | null>(null)
  const recipe = ref<Recipe>(createDefaultRecipe())
  const selectedRecipeId = ref('')
  const selectedChapterId = ref<string | null>(null)
  const selectedChapterIds = ref<string[]>([])
  const plan = ref<PlanPreview | null>(null)
  const planError = ref<string | null>(null)
  const cleanReport = ref<BookCleanReport | null>(null)
  const ignoredDiagnosticCodes = ref<string[]>([])
  const highlightLine = ref<number | null>(null)
  const highlightSeq = ref(0)
  const outlineRevealRequest = ref<OutlineRevealRequest | null>(null)
  let outlineRevealSeq = 0
  const diagnosticsOpen = ref(false)
  const batchSelectMode = ref(false)
  const isOpening = ref(false)
  const isBusy = ref(false)
  const isExecuting = ref(false)

  const blockingReasonKey = computed<string | null>(() => {
    if (!bookState.value) return null
    const issue = validateRecipeDraft(recipe.value)
    if (issue) return `workbench.blocking.${issue}`
    return planError.value
  })

  const isReadyToExecute = computed(
    () =>
      Boolean(bookState.value) &&
      !isExecuting.value &&
      !blockingReasonKey.value &&
      Boolean(plan.value && plan.value.files.length > 0),
  )

  const canExecute = computed(() => isReadyToExecute.value && !isBusy.value)

  const isCurrent = (bookId: string) => bookState.value?.book.id === bookId

  const acceptBookState = (next: BookState, force = false): boolean => {
    const current = bookState.value
    if (
      !force &&
      current &&
      current.book.id === next.book.id &&
      next.book.revision < current.book.revision
    ) {
      return false
    }
    bookState.value = next
    onManifestAccepted(next.book)

    const chapters = next.outline.chapters
    if (chapters.length > 0) {
      if (!selectedChapterId.value || !chapters.some((c) => c.id === selectedChapterId.value)) {
        selectedChapterId.value = chapters[0]!.id
        selectedChapterIds.value = [chapters[0]!.id]
      } else {
        const validSet = new Set(chapters.map((c) => c.id))
        selectedChapterIds.value = selectedChapterIds.value.filter((id) => validSet.has(id))
        if (selectedChapterIds.value.length === 0) {
          selectedChapterIds.value = [selectedChapterId.value]
        }
      }
    } else {
      selectedChapterId.value = null
      selectedChapterIds.value = []
    }
    return true
  }

  const acceptChapterMutation = (next: ChapterMutationResult): boolean => {
    const current = bookState.value
    if (!current || current.book.id !== next.book.id) return false
    if (next.book.revision < current.book.revision) return false
    const idx = current.outline.chapters.findIndex((c) => c.id === next.chapter.id)
    if (idx < 0) return false
    const chapters = current.outline.chapters.slice()
    chapters[idx] = next.chapter
    bookState.value = {
      book: next.book,
      outline: { ...current.outline, chapters },
    }
    onManifestAccepted(next.book)
    return true
  }

  const requestOutlineReveal = (
    chapterId: string,
    opts: { align?: 'auto' | 'center'; clearSearch?: boolean } = {},
  ) => {
    outlineRevealSeq += 1
    outlineRevealRequest.value = {
      seq: outlineRevealSeq,
      chapterId,
      align: opts.align ?? 'auto',
      clearSearch: opts.clearSearch,
    }
  }

  const clearOutlineReveal = () => {
    outlineRevealRequest.value = null
  }

  const setHighlightLine = (line: number | null) => {
    highlightLine.value = line
    if (line !== null) {
      highlightSeq.value += 1
    }
  }

  return {
    bookState,
    recipe,
    selectedRecipeId,
    selectedChapterId,
    selectedChapterIds,
    plan,
    planError,
    cleanReport,
    ignoredDiagnosticCodes,
    highlightLine,
    highlightSeq,
    outlineRevealRequest,
    diagnosticsOpen,
    batchSelectMode,
    isOpening,
    isBusy,
    isExecuting,
    blockingReasonKey,
    isReadyToExecute,
    canExecute,
    isCurrent,
    acceptBookState,
    acceptChapterMutation,
    requestOutlineReveal,
    clearOutlineReveal,
    setHighlightLine,
  }
}

export type WorkbenchRuntimeState = ReturnType<typeof createWorkbenchState>
