import { flushPromises } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { resetPreviewWorkbench } from '@/api/preview/workbench'
import { workbenchApi } from '@/api/workbench'
import { OUTLINE_UNDO_NOTICE_KEY } from '@/stores/helpers/workbenchChapters'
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

  it('does not loop autosave when chapter title draft is cleared to empty', async () => {
    vi.useFakeTimers()
    try {
      const store = useWorkbenchStore()
      await store.openBook(BOOK_SANGUO_ID)
      await flushPromises()

      store.selectChapter('ch-1')
      await store.setContentMode('edit')
      await flushPromises()

      const saveSpy = vi.spyOn(workbenchApi, 'saveChapterContent')
      const planSpy = vi.spyOn(workbenchApi, 'previewPlan')
      try {
        // 清空标题但不改正文时，不标记脏改，不触发自动保存循环。
        store.updateDraft({ title: '   ' })
        expect(store.isEditorDirty).toBe(false)
        expect(store.editorStatus).toBe('idle')
        vi.advanceTimersByTime(3000)
        await flushPromises()
        expect(saveSpy).not.toHaveBeenCalled()
        expect(planSpy).not.toHaveBeenCalled()

        // 同时修改正文并保留空标题时，仅保存一次正文并立即收敛，不再重复触发。
        store.updateDraft({ body: '正文有更新，标题暂时清空。' })
        expect(store.isEditorDirty).toBe(true)
        vi.advanceTimersByTime(650)
        await flushPromises()
        expect(saveSpy).toHaveBeenCalledTimes(1)
        expect(store.isEditorDirty).toBe(false)
        expect(store.editorStatus).toBe('saved')

        vi.advanceTimersByTime(3000)
        await flushPromises()
        expect(saveSpy).toHaveBeenCalledTimes(1)
        expect(planSpy).toHaveBeenCalledTimes(1)
      } finally {
        saveSpy.mockRestore()
        planSpy.mockRestore()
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

  it('auto-clears edited flag when body returns to baseline and supports hunk and full chapter revert', async () => {
    const store = useWorkbenchStore()
    await store.openBook(BOOK_SANGUO_ID)
    await flushPromises()

    store.selectChapter('ch-2')
    await store.setContentMode('edit')
    await flushPromises()
    const originalBody = store.draftBody
    const originalTitle = store.draftTitle

    // Modify body -> blue dot appears.
    store.updateDraft({ body: `${originalBody}\n新增的一行校对备注。` })
    await store.flushPendingEdit()
    expect(store.chapters.find((c) => c.id === 'ch-2')?.edited).toBe(true)

    // Restore exact original body manually -> blue dot clears automatically!
    store.updateDraft({ body: originalBody })
    await store.flushPendingEdit()
    expect(store.chapters.find((c) => c.id === 'ch-2')?.edited).toBe(false)

    // Edit again -> open diff -> revert hunk -> returns to baseline and closes diff view.
    store.updateDraft({ body: `${originalBody}\n临时修改行。` })
    await store.flushPendingEdit()
    await store.openChapterDiff('ch-2')
    expect(store.chapterDiffOpen).toBe(true)
    expect(store.chapterDiff?.bodyChanged).toBe(true)
    expect(store.chapterDiff?.hunks.length).toBeGreaterThan(0)
    // Verify canonical 0-based diff contract (-1 for absent side, matching Go libricore/diff).
    const insertedLine = store.chapterDiff?.hunks[0]?.lines.find((l) => l.op === 'insert')
    expect(insertedLine?.oldLine).toBe(-1)
    expect(insertedLine?.newLine).toBeGreaterThanOrEqual(0)

    expect(await store.revertChapterHunk(0)).toBe(true)
    expect(store.chapterDiffOpen).toBe(false)
    expect(store.chapters.find((c) => c.id === 'ch-2')?.edited).toBe(false)
    expect(store.draftBody).toBe(originalBody)

    // Edit both title and body -> failed revertChapter keeps open editor intact; succeeding restores both.
    store.updateDraft({ title: '第二章 临时改名', body: '彻底改写的正文' })
    await store.flushPendingEdit()
    expect(store.chapters.find((c) => c.id === 'ch-2')?.edited).toBe(true)

    const failSpy = vi.spyOn(workbenchApi, 'revertChapter').mockRejectedValueOnce(new Error('io'))
    try {
      expect(await store.revertChapter('ch-2')).toBe(false)
      expect(store.draftBody).toBe('彻底改写的正文')
    } finally {
      failSpy.mockRestore()
    }

    expect(await store.revertChapter('ch-2')).toBe(true)
    await flushPromises()
    const restored = store.chapters.find((c) => c.id === 'ch-2')!
    expect(restored.edited).toBe(false)
    expect(restored.title).toBe(originalTitle)
    expect(store.draftBody).toBe(originalBody)
  })

  it('defers previewClean until Clean step or Diff preview is entered and invalidates after edits', async () => {
    const store = useWorkbenchStore()
    const cleanSpy = vi.spyOn(workbenchApi, 'previewClean')
    try {
      expect(await store.openBook(BOOK_SANGUO_ID)).toBe(true)
      await flushPromises()
      expect(cleanSpy).not.toHaveBeenCalled()
      expect(store.cleanReport).toBeNull()

      // 首次切入清洗步骤时按需扫描一次。
      store.setActiveStep('clean')
      await flushPromises()
      expect(cleanSpy).toHaveBeenCalledTimes(1)
      expect(store.cleanReport).not.toBeNull()

      // 无内容变动切出再切回不重复扫描。
      store.setActiveStep('split')
      store.setActiveStep('clean')
      await flushPromises()
      expect(cleanSpy).toHaveBeenCalledTimes(1)

      // 切回其他步骤并编辑正文后标记陈旧，不立刻触发扫描；切到对比视图时按需重算一次。
      store.setActiveStep('recognition')
      store.selectChapter('ch-1')
      await store.setContentMode('edit')
      await flushPromises()
      store.updateDraft({ body: '编辑后的新正文内容。' })
      await store.flushPendingEdit()
      await flushPromises()
      expect(cleanSpy).toHaveBeenCalledTimes(1)

      await store.setPreviewMode('diff')
      await flushPromises()
      expect(cleanSpy).toHaveBeenCalledTimes(2)
    } finally {
      cleanSpy.mockRestore()
    }
  })

  it('replaces chapter-delete undo slot in place, dismisses on trash empty/book switch/close, and blocks cross-book undo', async () => {
    const store = useWorkbenchStore()
    const noticeStore = useNoticeStore()
    noticeStore.dismiss()
    await store.loadMetadata()
    expect(await store.openBook(BOOK_SANGUO_ID)).toBe(true)

    // Consecutive deletes replace the same undo slot instead of stacking multiple undo toasts.
    const [firstId, secondId, thirdId] = store.chapters.slice(0, 3).map((ch) => ch.id)
    expect(await store.deleteChapters([firstId!])).toBe(true)
    expect(await store.deleteChapters([secondId!])).toBe(true)
    const undoToasts = noticeStore.notices.filter((n) => n.replaceKey === OUTLINE_UNDO_NOTICE_KEY)
    expect(undoToasts).toHaveLength(1)

    // Emptying trash clears stale undo toast.
    expect(await store.emptyTrash()).toBe(true)
    expect(noticeStore.notices.some((n) => n.replaceKey === OUTLINE_UNDO_NOTICE_KEY)).toBe(false)

    // Capture undo callback before switching to another book; switching dismisses the toast,
    // and invoking the captured stale callback must never restore against the new book.
    expect(await store.deleteChapters([thirdId!])).toBe(true)
    const staleUndo = noticeStore.notices.find((n) => n.replaceKey === OUTLINE_UNDO_NOTICE_KEY)
    expect(staleUndo?.onAction).toBeTypeOf('function')

    const restoreSpy = vi.spyOn(workbenchApi, 'restoreChapters')
    try {
      expect(await store.openBook(BOOK_PRIDE_ID)).toBe(true)
      expect(noticeStore.notices.some((n) => n.replaceKey === OUTLINE_UNDO_NOTICE_KEY)).toBe(false)

      await staleUndo!.onAction!()
      expect(restoreSpy).not.toHaveBeenCalled()

      // Closing the active book also clears any active undo toast.
      expect(await store.deleteChapters([store.chapters[0]!.id])).toBe(true)
      expect(noticeStore.notices.some((n) => n.replaceKey === OUTLINE_UNDO_NOTICE_KEY)).toBe(true)
      await store.closeBook()
      expect(noticeStore.notices.some((n) => n.replaceKey === OUTLINE_UNDO_NOTICE_KEY)).toBe(false)
    } finally {
      restoreSpy.mockRestore()
    }
  })

  it('reveals outline on diagnostic jumps, clamps out-of-range lines, refreshes diagnostics on attach, and restores ignored codes', async () => {
    const store = useWorkbenchStore()
    await store.loadMetadata()
    expect(await store.openBook(BOOK_SANGUO_ID)).toBe(true)
    await flushPromises()

    // Jumping to a chapter-level diagnostic requests centered outline reveal with search clearing and no highlight line.
    store.jumpToChapterLine('ch-suspicious', null)
    await flushPromises()
    expect(store.selectedChapterId).toBe('ch-suspicious')
    expect(store.highlightLine).toBeNull()
    expect(store.outlineRevealRequest).toMatchObject({
      chapterId: 'ch-suspicious',
      align: 'center',
      clearSearch: true,
    })
    const firstSeq = store.outlineRevealRequest!.seq

    // Jumping with an out-of-range line clamps safely instead of returning an empty chapter window.
    store.jumpToChapterLine('ch-2', 99999)
    await flushPromises()
    expect(store.previewLines.length).toBeGreaterThan(0)
    expect(store.outlineRevealRequest!.seq).toBeGreaterThan(firstSeq)

    // Attaching the suspicious chapter immediately clears its diagnostics with zero dangling nodeIds.
    expect(
      store.activeBook?.diagnostics.some(
        (d) => d.code === 'outline.suspicious_title' && d.nodeId === 'ch-suspicious',
      ),
    ).toBe(true)
    expect(await store.attachChapter('ch-suspicious', 'previous')).toBe(true)
    await flushPromises()
    const validIds = new Set(store.chapters.map((c) => c.id))
    for (const d of store.activeBook?.diagnostics ?? []) {
      expect(d.line).toBe(-1)
      if (d.nodeId) expect(validIds.has(d.nodeId)).toBe(true)
    }
    expect(store.activeBook?.diagnostics.some((d) => d.code === 'outline.suspicious_title')).toBe(
      false,
    )
    expect(store.activeBook?.diagnostics.some((d) => d.code === 'outline.ordinal_reorder')).toBe(
      false,
    )

    // Ignoring and restoring diagnostic categories updates state cleanly.
    store.ignoreDiagnosticCode('outline.ordinal_gap')
    expect(store.ignoredDiagnosticCodes).toEqual(['outline.ordinal_gap'])
    store.restoreIgnoredDiagnostics()
    expect(store.ignoredDiagnosticCodes).toEqual([])
  })

  it('aborts splitChapter when flushing pending editor changes fails and splits cleanly once save succeeds', async () => {
    const store = useWorkbenchStore()
    await store.loadMetadata()
    expect(await store.openBook(BOOK_SANGUO_ID)).toBe(true)
    await flushPromises()

    await store.setContentMode('edit')
    await flushPromises()
    const targetChapterId = store.selectedChapterId!
    store.updateDraft({
      body: 'Intro paragraph\n第100章 新起点\nAfter heading',
    })

    const saveSpy = vi
      .spyOn(workbenchApi, 'saveChapterContent')
      .mockRejectedValueOnce(new Error('disk full'))
    const splitSpy = vi.spyOn(workbenchApi, 'splitChapter')

    try {
      expect(await store.splitChapter(targetChapterId, 1, '第100章 新起点', 3)).toBe(false)
      expect(splitSpy).not.toHaveBeenCalled()
      expect(store.editorStatus).toBe('error')

      // Retrying once persistence recovers flushes edits first, splits cleanly, and enters edit mode on the new chapter.
      expect(await store.splitChapter(targetChapterId, 1, '第100章 新起点', 3)).toBe(true)
      await flushPromises()
      expect(splitSpy).toHaveBeenCalledOnce()
      expect(store.contentMode).toBe('edit')
      expect(store.selectedChapterId).not.toBe(targetChapterId)
      expect(store.draftTitle).toBe('第100章 新起点')
    } finally {
      saveSpy.mockRestore()
      splitSpy.mockRestore()
    }
  })
})
