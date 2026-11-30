import { flushPromises } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { resetPreviewWorkbench } from '@/api/preview/workbench'
import { workbenchApi } from '@/api/workbench'
import { useNoticeStore } from '@/stores/useNoticeStore'
import { usePresetsStore } from '@/stores/usePresetsStore'
import { useTasksStore } from '@/stores/useTasksStore'
import { useWorkbenchStore } from '@/stores/useWorkbenchStore'

const BOOK_SANGUO_ID = '01944000-0000-7000-8000-000000000001'
const BOOK_PRIDE_ID = '01944000-0000-7000-8000-000000000002'

describe('useWorkbenchStore (managed library, chapter editing, trash & clean)', () => {
  beforeEach(() => {
    resetPreviewWorkbench()
  })

  it('keeps previous active book when another book fails to open and supports multi-path import', async () => {
    const store = useWorkbenchStore()
    await store.loadMetadata()
    expect(store.books.length).toBe(3)

    expect(await store.openBook(BOOK_SANGUO_ID)).toBe(true)
    expect(store.activeBookId).toBe(BOOK_SANGUO_ID)

    const closeSpy = vi.spyOn(workbenchApi, 'closeBook')
    const openSpy = vi.spyOn(workbenchApi, 'openBook').mockRejectedValueOnce(new Error('corrupt'))
    try {
      expect(await store.openBook(BOOK_PRIDE_ID)).toBe(false)
      expect(store.activeBookId).toBe(BOOK_SANGUO_ID)
      expect(closeSpy).not.toHaveBeenCalledWith(BOOK_SANGUO_ID)
    } finally {
      closeSpy.mockRestore()
      openSpy.mockRestore()
    }

    const res = await store.importBookPaths(['/books/a.txt', '/books/b.md'])
    expect(res?.imported.length).toBe(2)
    expect(store.books.length).toBe(5)
  })

  it('edits chapter metadata, splits, merges, deletes with toast undo, restores trash, and exports task', async () => {
    const presetsStore = usePresetsStore()
    const tasksStore = useTasksStore()
    const noticeStore = useNoticeStore()
    const store = useWorkbenchStore()
    await presetsStore.loadAll()
    await store.loadMetadata()

    expect(await store.openBook(BOOK_SANGUO_ID)).toBe(true)
    expect(store.activeBookName).toBe('三国演义_节选')
    expect(store.canExecute).toBe(true)

    const initialCount = store.chapters.length
    const ch1 = store.chapters.find((c) => c.id === 'ch-1')!
    const ch2 = store.chapters.find((c) => c.id === 'ch-2')!

    // Rename chapter metadata.
    expect(await store.editChapterMeta(ch1.id, '第一章 桃园三结义（精校）', null)).toBe(true)
    expect(store.chapters.find((c) => c.id === ch1.id)?.title).toBe('第一章 桃园三结义（精校）')

    // Split ch-1 at body line 1 -> creates a new chapter right after ch-1.
    expect(await store.splitChapter(ch1.id, 1, '手动拆分章节', 3)).toBe(true)
    expect(store.chapters.length).toBe(initialCount + 1)
    expect(store.selectedChapter?.title).toBe('手动拆分章节')

    // Delete ch-2 -> moves to book-local trash and publishes Undo notice.
    noticeStore.dismiss()
    const countBeforeDelete = store.chapters.length
    expect(await store.deleteChapters([ch2.id])).toBe(true)
    expect(store.chapters.length).toBe(countBeforeDelete - 1)
    expect(store.trashedChapters.some((t) => t.id === ch2.id)).toBe(true)
    const undoNotice = noticeStore.notices.find((n) => n.actionLabel && n.onAction)
    expect(undoNotice).toBeDefined()

    // Trigger Toast Undo -> restores ch-2 back into outline.
    void undoNotice!.onAction!()
    await flushPromises()
    expect(store.chapters.some((c) => c.id === ch2.id)).toBe(true)
    expect(store.trashedChapters).toHaveLength(0)

    // Adjacent selection + merge into one chapter.
    const first = store.chapters[0]!.id
    const second = store.chapters[1]!.id
    store.selectChapter(first)
    store.selectChapterRange(second)
    expect(store.selectedChapterIds).toEqual([first, second])
    expect(await store.mergeSelectedChapters()).toBe(true)
    expect(store.chapters.length).toBe(countBeforeDelete - 1)

    // Execute export queues task linked to activeBookId.
    const task = await store.executeExport()
    expect(task).not.toBeNull()
    expect(tasksStore.tasks.some((t) => t.id === task!.id)).toBe(true)
  })

  it('supports ChapterEditor debounced autosave, flush on mode switch, and preserves draft when deleting another chapter', async () => {
    vi.useFakeTimers()
    try {
      const store = useWorkbenchStore()
      await store.openBook(BOOK_SANGUO_ID)
      await flushPromises()

      store.selectChapter('ch-1')
      await store.setContentMode('edit')
      await flushPromises()
      expect(store.contentMode).toBe('edit')
      expect(store.editorChapterId).toBe('ch-1')
      expect(store.editorHasTitleLine).toBe(true)

      // Typing marks dirty and autosaves after 600ms debounce.
      store.updateDraft({ body: '全新改写的第一章正文。\n第二段。' })
      expect(store.editorStatus).toBe('dirty')
      expect(store.isEditorDirty).toBe(true)

      // Deleting a DIFFERENT chapter while editing ch-1 preserves ch-1's dirty draft untouched!
      await store.deleteChapters(['ch-5'])
      expect(store.editorChapterId).toBe('ch-1')
      expect(store.draftBody).toBe('全新改写的第一章正文。\n第二段。')

      // Advance 600ms -> autosave flushes to managed library.
      vi.advanceTimersByTime(650)
      await flushPromises()
      expect(store.editorStatus).toBe('saved')
      expect(store.chapters.find((c) => c.id === 'ch-1')?.edited).toBe(true)

      // Deleting the CURRENTLY edited chapter flushes unsaved edits first so Undo restores latest content!
      store.updateDraft({ body: '删除前最后一次编辑。' })
      expect(store.isEditorDirty).toBe(true)
      await store.deleteChapters(['ch-1'])
      await flushPromises()
      expect(store.trashedChapters.some((c) => c.id === 'ch-1')).toBe(true)

      await store.restoreChapters(['ch-1'])
      await flushPromises()
      await store.setContentMode('edit')
      await flushPromises()
      expect(store.draftBody).toBe('删除前最后一次编辑。')

      // Deleting the active book while its editor has unsaved edits must not flush to the deleted book.
      store.updateDraft({ body: '即将删书时的未保存草稿' })
      const saveSpy = vi.spyOn(workbenchApi, 'saveChapterContent')
      try {
        expect(await store.deleteBook(BOOK_SANGUO_ID)).toBe(true)
        expect(store.activeBookId).toBeNull()
        expect(saveSpy).not.toHaveBeenCalled()
      } finally {
        saveSpy.mockRestore()
      }
    } finally {
      vi.useRealTimers()
    }
  })

  it('applies book cleaning directly, reports re-recognize impact, and resets on confirmed re-recognize', async () => {
    const store = useWorkbenchStore()
    await store.openBook(BOOK_SANGUO_ID)
    await flushPromises()

    await store.previewClean()
    expect(store.cleanReport?.changed).toBe(true)

    expect(await store.applyClean()).toBe(true)
    expect(store.activeBook?.stats.cleanAppliedCount).toBe(1)
    expect(store.cleanReport?.changed).toBe(false)

    const impact = await store.inspectReRecognizeImpact()
    expect(impact?.cleanAppliedCount).toBe(1)

    expect(
      await store.reRecognize(store.activeBook!.source.encoding.charset, { mode: 'auto' }, true),
    ).toBe(true)
    expect(store.activeBook?.stats.cleanAppliedCount).toBe(0)
  })

  it('sets editorOversize when backend reports book.chapter_too_large', async () => {
    const store = useWorkbenchStore()
    await store.openBook(BOOK_SANGUO_ID)
    await flushPromises()

    const spy = vi
      .spyOn(workbenchApi, 'readChapterForEdit')
      .mockRejectedValueOnce(new Error('{"code":"book.chapter_too_large","message":"too large"}'))
    try {
      await store.setContentMode('edit')
      await flushPromises()
      expect(store.editorOversize).toBe(true)
    } finally {
      spy.mockRestore()
    }
  })

  it('skips previewPlan while manual recognition or filter drafts are incomplete', async () => {
    const store = useWorkbenchStore()
    const noticeStore = useNoticeStore()
    noticeStore.dismiss()
    await store.openBook(BOOK_SANGUO_ID)

    const planSpy = vi.spyOn(workbenchApi, 'previewPlan')
    try {
      store.recipe.recognition = { mode: 'manual', rules: undefined, custom: null }
      await store.recomputePlan()
      expect(planSpy).not.toHaveBeenCalled()
      expect(store.blockingReasonKey).toBe('workbench.blocking.manualRecognitionEmpty')
      expect(noticeStore.notices).toHaveLength(0)

      store.recipe.recognition = { mode: 'auto' }
      store.recipe.filter = {
        operator: 'AND',
        conditions: [{ match: 'contains', scope: 'title', keyword: '' }],
      }
      await store.recomputePlan()
      expect(planSpy).not.toHaveBeenCalled()
      expect(store.blockingReasonKey).toBe('workbench.blocking.emptyFilterKeyword')
    } finally {
      planSpy.mockRestore()
    }
  })
})
