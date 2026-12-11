import { ref } from 'vue'
import { workbenchApi } from '@/api/workbench'
import { readUserError } from '@/domain/error'
import { t } from '@/lib/i18n'
import type { ChapterEditorFlow } from '@/stores/helpers/workbenchEditor'
import type { ChapterPreviewFlow } from '@/stores/helpers/workbenchPreview'
import type { WorkbenchRuntimeState } from '@/stores/helpers/workbenchState'
import type { ChapterDiff } from '@/types/workbench'

export interface ChapterDiffNotices {
  onError: (err: unknown) => void
  onSuccess: (message: string) => void
}

export function createChapterDiffFlow(
  state: WorkbenchRuntimeState,
  preview: ChapterPreviewFlow,
  editor: ChapterEditorFlow,
  notices: ChapterDiffNotices,
) {
  const chapterDiffOpen = ref(false)
  const chapterDiff = ref<ChapterDiff | null>(null)
  const chapterDiffLoading = ref(false)
  const chapterDiffReverting = ref(false)

  let diffSeq = 0

  const closeChapterDiff = () => {
    diffSeq += 1
    chapterDiffOpen.value = false
    chapterDiff.value = null
    chapterDiffLoading.value = false
    chapterDiffReverting.value = false
  }

  const refreshChapterDisplay = (chapterId: string) => {
    if (state.selectedChapterId.value !== chapterId) return
    if (editor.contentMode.value === 'edit') {
      void editor.loadChapterForEdit(chapterId, true)
    } else {
      void preview.loadChapterPreview(chapterId, { force: true })
    }
  }

  const openChapterDiff = async (chapterId?: string): Promise<void> => {
    const current = state.bookState.value
    const targetId = chapterId ?? state.selectedChapterId.value
    if (!current || !targetId) return

    if (state.selectedChapterId.value !== targetId) {
      state.selectedChapterId.value = targetId
      state.selectedChapterIds.value = [targetId]
    }

    await editor.flushPendingEdit()
    const bookId = current.book.id
    if (!state.isCurrent(bookId)) return

    preview.previewMode.value = 'source'
    chapterDiffOpen.value = true
    chapterDiffLoading.value = true
    const req = ++diffSeq
    try {
      const diff = await workbenchApi.diffChapter(bookId, targetId)
      if (req !== diffSeq || !state.isCurrent(bookId)) return
      chapterDiff.value = diff
    } catch (err) {
      if (req === diffSeq && state.isCurrent(bookId)) {
        chapterDiffOpen.value = false
        chapterDiff.value = null
        notices.onError(err)
      }
    } finally {
      if (req === diffSeq) chapterDiffLoading.value = false
    }
  }

  const toggleChapterDiff = () => {
    if (chapterDiffOpen.value) {
      closeChapterDiff()
      return
    }
    void openChapterDiff()
  }

  const revertChapterHunk = async (hunkIndex: number): Promise<boolean> => {
    const current = state.bookState.value
    const activeDiff = chapterDiff.value
    if (!current || !activeDiff || chapterDiffReverting.value) return false

    const bookId = current.book.id
    const chapterId = activeDiff.chapterId
    chapterDiffReverting.value = true
    try {
      const res = await workbenchApi.revertChapterHunk(
        bookId,
        chapterId,
        hunkIndex,
        activeDiff.bookRevision,
      )
      if (!state.isCurrent(bookId)) return false
      preview.invalidateCache()
      editor.invalidateCache()
      state.acceptChapterMutation({ book: res.book, chapter: res.chapter })
      refreshChapterDisplay(chapterId)
      chapterDiff.value = res.diff

      if (!res.diff.titleChanged && !res.diff.bodyChanged) {
        closeChapterDiff()
        notices.onSuccess(t('workbench.diff.revertedToOriginalNotice'))
      } else {
        notices.onSuccess(t('workbench.diff.hunkRevertedNotice'))
      }
      preview.markCleanStale()
      void preview.recomputePlan()
      return true
    } catch (err) {
      if (!state.isCurrent(bookId)) return false
      notices.onError(err)
      if (readUserError(err)?.code === 'book.revision_conflict') {
        void openChapterDiff(chapterId)
      }
      return false
    } finally {
      chapterDiffReverting.value = false
    }
  }

  const revertChapter = async (chapterId?: string): Promise<boolean> => {
    const current = state.bookState.value
    const targetId = chapterId ?? state.selectedChapterId.value
    if (!current || !targetId || chapterDiffReverting.value) return false

    const bookId = current.book.id
    if (editor.editorChapterId.value === targetId) {
      editor.cancelPendingAutosave()
    }
    chapterDiffReverting.value = true
    try {
      const mutated = await workbenchApi.revertChapter(bookId, targetId)
      if (!state.isCurrent(bookId)) return false
      if (editor.editorChapterId.value === targetId) {
        editor.clearEditor()
      }
      preview.invalidateCache()
      editor.invalidateCache()
      state.acceptChapterMutation(mutated)
      if (chapterDiffOpen.value && chapterDiff.value?.chapterId === targetId) {
        closeChapterDiff()
      }
      refreshChapterDisplay(targetId)
      notices.onSuccess(t('workbench.diff.chapterRevertedNotice'))
      preview.markCleanStale()
      void preview.recomputePlan()
      return true
    } catch (err) {
      if (state.isCurrent(bookId)) notices.onError(err)
      return false
    } finally {
      chapterDiffReverting.value = false
    }
  }

  return {
    chapterDiffOpen,
    chapterDiff,
    chapterDiffLoading,
    chapterDiffReverting,
    openChapterDiff,
    closeChapterDiff,
    toggleChapterDiff,
    revertChapterHunk,
    revertChapter,
  }
}

export type ChapterDiffFlow = ReturnType<typeof createChapterDiffFlow>
