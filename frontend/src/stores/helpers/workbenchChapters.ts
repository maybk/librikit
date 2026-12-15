import { ref } from 'vue'
import { workbenchApi } from '@/api/workbench'
import { checkMergeSelection } from '@/domain/workbench'
import { t } from '@/lib/i18n'
import { formatChapterTitle } from '@/presentation/format'
import type { ChapterDiffFlow } from '@/stores/helpers/workbenchDiff'
import type { ChapterEditorFlow } from '@/stores/helpers/workbenchEditor'
import type { ChapterPreviewFlow } from '@/stores/helpers/workbenchPreview'
import type { WorkbenchReadingFlow } from '@/stores/helpers/workbenchReading'
import type { WorkbenchRuntimeState } from '@/stores/helpers/workbenchState'
import type { NoticeOptions } from '@/stores/useNoticeStore'
import type { HeadingLevel } from '@/types/recipe'
import type { AttachDirection } from '@/types/workbench'

export const OUTLINE_UNDO_NOTICE_KEY = 'workbench:outline-undo'

export interface ChapterFlowNotices {
  onError: (err: unknown) => void
  onInfo: (message: string, options?: NoticeOptions) => void
  onSuccess: (message: string) => void
  dismissByKey: (replaceKey: string) => void
}

export function createWorkbenchChaptersFlow(
  state: WorkbenchRuntimeState,
  preview: ChapterPreviewFlow,
  editor: ChapterEditorFlow,
  diff: ChapterDiffFlow,
  reading: WorkbenchReadingFlow,
  notices: ChapterFlowNotices,
) {
  const selectionAnchorId = ref<string | null>(null)

  const syncAfterChapterSelect = (
    chapterId: string,
    targetLine: number | null = null,
    force = false,
  ) => {
    if (editor.contentMode.value === 'edit') {
      void editor.loadChapterForEdit(chapterId, force)
    } else {
      void preview.loadChapterPreview(chapterId, { targetLine, force })
    }
  }

  const selectChapter = (chapterId: string, lineToHighlight: number | null = null) => {
    if (state.selectedChapterId.value === chapterId && lineToHighlight === null) {
      state.selectedChapterIds.value = [chapterId]
      selectionAnchorId.value = chapterId
      state.setHighlightLine(null)
      return
    }
    state.selectedChapterId.value = chapterId
    state.selectedChapterIds.value = [chapterId]
    selectionAnchorId.value = chapterId
    state.setHighlightLine(lineToHighlight)
    diff.closeChapterDiff()
    const targetLine = lineToHighlight !== null ? Math.max(0, lineToHighlight) : null
    reading.onChapterChanged(chapterId, targetLine ?? 0)
    syncAfterChapterSelect(chapterId, targetLine)
  }

  const toggleChapterSelection = (chapterId: string) => {
    const exists = state.selectedChapterIds.value.includes(chapterId)
    state.selectedChapterIds.value = exists
      ? state.selectedChapterIds.value.filter((id) => id !== chapterId)
      : [...state.selectedChapterIds.value, chapterId]
    state.selectedChapterId.value = chapterId
    selectionAnchorId.value = chapterId
    syncAfterChapterSelect(chapterId)
  }

  const selectChapterRange = (targetId: string) => {
    const chapters = state.bookState.value?.outline.chapters ?? []
    if (chapters.length === 0) return
    const anchorId = selectionAnchorId.value ?? state.selectedChapterId.value ?? targetId
    const startIdx = chapters.findIndex((c) => c.id === anchorId)
    const endIdx = chapters.findIndex((c) => c.id === targetId)
    if (startIdx < 0 || endIdx < 0) {
      selectChapter(targetId)
      return
    }
    const lo = Math.min(startIdx, endIdx)
    const hi = Math.max(startIdx, endIdx)
    state.selectedChapterIds.value = chapters.slice(lo, hi + 1).map((c) => c.id)
    state.selectedChapterId.value = targetId
    syncAfterChapterSelect(targetId)
  }

  const clearMultiSelection = () => {
    state.batchSelectMode.value = false
    state.selectedChapterIds.value = state.selectedChapterId.value
      ? [state.selectedChapterId.value]
      : []
    selectionAnchorId.value = state.selectedChapterId.value
  }

  const selectAdjacentChapter = (delta: -1 | 1) => {
    const chapters = state.bookState.value?.outline.chapters ?? []
    if (chapters.length === 0) return
    const curIdx = state.selectedChapterId.value
      ? chapters.findIndex((c) => c.id === state.selectedChapterId.value)
      : -1
    const nextIdx = curIdx < 0 ? 0 : Math.min(chapters.length - 1, Math.max(0, curIdx + delta))
    const next = chapters[nextIdx]
    if (next && next.id !== state.selectedChapterId.value) {
      selectChapter(next.id)
      state.requestOutlineReveal(next.id, { align: 'auto' })
    }
  }

  const focusChapterAfterMutation = (chapterId: string) => {
    editor.invalidateCache()
    state.selectedChapterId.value = chapterId
    state.selectedChapterIds.value = [chapterId]
    selectionAnchorId.value = chapterId
    state.highlightLine.value = null
    diff.closeChapterDiff()
    reading.onChapterChanged(chapterId, 0)
    state.requestOutlineReveal(chapterId, { align: 'auto' })
    syncAfterChapterSelect(chapterId, null, true)
  }

  const editChapterMeta = async (
    chapterId: string,
    title: string | null,
    level: HeadingLevel | null,
  ): Promise<boolean> => {
    const bookId = state.bookState.value?.book.id
    if (!bookId) return false
    try {
      const mutated = await workbenchApi.editChapterMeta(bookId, chapterId, title, level)
      if (!state.isCurrent(bookId)) return false
      state.acceptChapterMutation(mutated)
      if (title !== null && title.trim()) {
        editor.syncTitleFromOutline(chapterId, title.trim())
      }
      if (diff.chapterDiffOpen.value && diff.chapterDiff.value?.chapterId === chapterId) {
        void diff.openChapterDiff(chapterId)
      }
      await preview.recomputePlan()
      return true
    } catch (err) {
      notices.onError(err)
      return false
    }
  }

  const splitChapter = async (
    chapterId: string,
    splitLine: number,
    newTitle: string,
    level: HeadingLevel = 3,
  ): Promise<boolean> => {
    const bookId = state.bookState.value?.book.id
    if (!bookId) return false
    const saved = await editor.flushPendingEdit()
    if (!saved) return false
    try {
      const res = await workbenchApi.splitChapter(bookId, chapterId, splitLine, newTitle, level)
      if (!state.isCurrent(bookId)) return false
      state.acceptBookState(res.state)
      state.highlightLine.value = null
      focusChapterAfterMutation(res.newChapterId)
      preview.markCleanStale()
      await preview.recomputePlan()
      return true
    } catch (err) {
      notices.onError(err)
      return false
    }
  }

  const mergeChapters = async (chapterIds: string[], title = ''): Promise<boolean> => {
    const bookId = state.bookState.value?.book.id
    if (!bookId || chapterIds.length < 2) return false
    const saved = await editor.flushPendingEdit()
    if (!saved) return false
    try {
      const res = await workbenchApi.mergeChapters(bookId, chapterIds, title)
      if (!state.isCurrent(bookId)) return false
      state.acceptBookState(res.state)
      state.batchSelectMode.value = false
      focusChapterAfterMutation(res.hostChapterId)
      preview.markCleanStale()
      await preview.recomputePlan()
      return true
    } catch (err) {
      notices.onError(err)
      return false
    }
  }

  const mergeSelectedChapters = async (): Promise<boolean> => {
    const chapters = state.bookState.value?.outline.chapters ?? []
    const check = checkMergeSelection(chapters, state.selectedChapterIds.value)
    if (!check.canMerge) return false
    return mergeChapters(check.orderedChapterIds)
  }

  const attachChapter = async (chapterId: string, direction: AttachDirection): Promise<boolean> => {
    const bookId = state.bookState.value?.book.id
    if (!bookId) return false
    const saved = await editor.flushPendingEdit()
    if (!saved) return false
    try {
      const res = await workbenchApi.attachChapter(bookId, chapterId, direction)
      if (!state.isCurrent(bookId)) return false
      state.acceptBookState(res.state)
      focusChapterAfterMutation(res.hostChapterId)
      preview.markCleanStale()
      await preview.recomputePlan()
      return true
    } catch (err) {
      notices.onError(err)
      return false
    }
  }

  const deleteChapters = async (chapterIds: string[]): Promise<boolean> => {
    const current = state.bookState.value
    if (!current || chapterIds.length === 0) return false
    const bookId = current.book.id
    const targetSet = new Set(chapterIds)
    const deletedEntries = current.outline.chapters.filter((c) => targetSet.has(c.id))
    if (deletedEntries.length === 0) return false

    const editingTarget = Boolean(
      editor.editorChapterId.value && targetSet.has(editor.editorChapterId.value),
    )
    if (editingTarget) {
      // 删当前编辑章节前先保存最新正文，保障撤销恢复到最新内容；删其他章时不触碰编辑器状态。
      await editor.flushPendingEdit()
    }

    const oldChapters = current.outline.chapters
    const firstDeletedIdx = oldChapters.findIndex((c) => targetSet.has(c.id))
    const selectedWasDeleted = Boolean(
      state.selectedChapterId.value && targetSet.has(state.selectedChapterId.value),
    )

    try {
      const next = await workbenchApi.deleteChapters(bookId, chapterIds)
      if (!state.isCurrent(bookId)) return false
      state.acceptBookState(next)
      editor.invalidateCache()
      if (editingTarget) editor.clearEditor()
      if (diff.chapterDiff.value && targetSet.has(diff.chapterDiff.value.chapterId)) {
        diff.closeChapterDiff()
      }

      if (selectedWasDeleted) {
        const remaining = next.outline.chapters
        const neighbor = remaining[Math.min(firstDeletedIdx, remaining.length - 1)] ?? null
        state.selectedChapterId.value = neighbor?.id ?? null
        state.selectedChapterIds.value = neighbor ? [neighbor.id] : []
        selectionAnchorId.value = neighbor?.id ?? null
        if (neighbor) {
          reading.onChapterChanged(neighbor.id, 0)
          state.requestOutlineReveal(neighbor.id, { align: 'auto' })
          syncAfterChapterSelect(neighbor.id)
        } else {
          reading.clear()
        }
      } else {
        state.selectedChapterIds.value = state.selectedChapterIds.value.filter(
          (id) => !targetSet.has(id),
        )
        if (state.selectedChapterIds.value.length === 0 && state.selectedChapterId.value) {
          state.selectedChapterIds.value = [state.selectedChapterId.value]
        }
      }

      const deletedBookId = bookId
      const deletedIds = deletedEntries.map((c) => c.id)
      const undoMessage =
        deletedEntries.length === 1
          ? t('workbench.outline.deletedChapterToast', {
              title: formatChapterTitle(deletedEntries[0]!),
            })
          : t('workbench.outline.deletedChaptersToast', { count: String(deletedEntries.length) })
      notices.onInfo(undoMessage, {
        replaceKey: OUTLINE_UNDO_NOTICE_KEY,
        actionLabel: t('common.undo'),
        onAction: async () => {
          await restoreChapters(deletedIds, deletedBookId)
        },
      })
      preview.markCleanStale()
      await preview.recomputePlan()
      return true
    } catch (err) {
      notices.onError(err)
      return false
    }
  }

  const restoreChapters = async (
    chapterIds: string[] = [],
    expectedBookId?: string,
  ): Promise<boolean> => {
    const bookId = state.bookState.value?.book.id
    if (!bookId || (expectedBookId && bookId !== expectedBookId)) return false
    try {
      const next = await workbenchApi.restoreChapters(bookId, chapterIds)
      if (!state.isCurrent(bookId)) return false
      state.acceptBookState(next)
      editor.invalidateCache()
      notices.dismissByKey(OUTLINE_UNDO_NOTICE_KEY)
      if (chapterIds.length === 1 && next.outline.chapters.some((c) => c.id === chapterIds[0])) {
        selectChapter(chapterIds[0]!)
        state.requestOutlineReveal(chapterIds[0]!, { align: 'auto' })
      }
      notices.onSuccess(t('workbench.outline.restoredNotice'))
      preview.markCleanStale()
      await preview.recomputePlan()
      return true
    } catch (err) {
      notices.onError(err)
      return false
    }
  }

  const emptyTrash = async (): Promise<boolean> => {
    const bookId = state.bookState.value?.book.id
    if (!bookId) return false
    try {
      const next = await workbenchApi.emptyTrash(bookId)
      if (!state.isCurrent(bookId)) return false
      state.acceptBookState(next)
      notices.dismissByKey(OUTLINE_UNDO_NOTICE_KEY)
      notices.onSuccess(t('workbench.outline.trashEmptiedNotice'))
      return true
    } catch (err) {
      notices.onError(err)
      return false
    }
  }

  return {
    selectChapter,
    toggleChapterSelection,
    selectChapterRange,
    clearMultiSelection,
    selectAdjacentChapter,
    editChapterMeta,
    splitChapter,
    mergeChapters,
    mergeSelectedChapters,
    attachChapter,
    deleteChapters,
    restoreChapters,
    emptyTrash,
  }
}
