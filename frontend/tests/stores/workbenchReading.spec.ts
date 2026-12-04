import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { resetPreviewWorkbench } from '@/api/preview/workbench'
import { workbenchApi } from '@/api/workbench'
import { useWorkbenchStore } from '@/stores/useWorkbenchStore'

describe('workbench reading position memory and restore guard', () => {
  beforeEach(() => {
    resetPreviewWorkbench()
  })

  afterEach(() => {
    vi.useRealTimers()
    vi.restoreAllMocks()
  })

  it('persists debounced scroll position, flushes on close, restores silently without highlight, and resets on reRecognize', async () => {
    vi.useFakeTimers()
    const saveSpy = vi.spyOn(workbenchApi, 'saveReadingPosition')
    const store = useWorkbenchStore()
    await store.loadMetadata()
    const bookId = store.books[0]!.id

    expect(await store.openBook(bookId)).toBe(true)
    const secondChapter = store.chapters[1]!

    store.selectChapter(secondChapter.id)
    store.reading.reportVisibleLine(1)
    // 800ms 防抖期内尚未写盘。
    vi.advanceTimersByTime(400)
    expect(saveSpy).not.toHaveBeenCalled()

    vi.advanceTimersByTime(450)
    await vi.runOnlyPendingTimersAsync()
    expect(saveSpy).toHaveBeenCalledWith(bookId, secondChapter.id, 1)

    // 滚动到新行并在防抖前关书，应立即 flush 落盘。
    saveSpy.mockClear()
    store.reading.reportVisibleLine(2)
    await store.closeBook()
    expect(saveSpy).toHaveBeenCalledWith(bookId, secondChapter.id, 2)

    // 重新打开同一本书：自动恢复上次章节与静默滚动锚点，且不挂搜索/诊断高亮底色。
    saveSpy.mockClear()
    expect(await store.openBook(bookId)).toBe(true)
    expect(store.selectedChapterId).toBe(secondChapter.id)
    expect(store.highlightLine).toBeNull()
    expect(store.reading.restoreLine).not.toBeNull()
    expect(store.reading.restoreSeq).toBeGreaterThan(0)

    // 恢复定位消费完成前，瞬态上报 line 0 不应覆盖已保存进度。
    store.reading.reportVisibleLine(0)
    vi.advanceTimersByTime(1000)
    expect(saveSpy).not.toHaveBeenCalled()

    store.reading.markRestoreApplied()
    expect(store.reading.restoreLine).toBeNull()

    // 重新识别会重建章节 ID，旧续读位置应清空，重开回落到第 1 章。
    expect(
      await store.reRecognize(store.activeBook!.source.encoding.charset, { mode: 'auto' }, true),
    ).toBe(true)
    await store.closeBook()
    expect(await store.openBook(bookId)).toBe(true)
    expect(store.selectedChapterId).toBe(store.chapters[0]!.id)
    expect(store.reading.restoreLine).toBeNull()
  })

  it('preserves the current chapter reading line when switching to Edit mode and back to Read mode', async () => {
    const store = useWorkbenchStore()
    await store.loadMetadata()
    const bookId = store.books[0]!.id
    expect(await store.openBook(bookId)).toBe(true)

    const secondChapter = store.chapters[1]!
    store.selectChapter(secondChapter.id)
    store.reading.reportVisibleLine(2)
    expect(store.reading.getSessionLine(secondChapter.id)).toBe(2)

    await store.setContentMode('edit')
    expect(store.contentMode).toBe('edit')

    await store.setContentMode('reading')
    expect(store.contentMode).toBe('reading')
    expect(store.reading.restoreLine).toBe(2)
    expect(store.reading.restoreSeq).toBeGreaterThan(0)

    store.reading.markRestoreApplied()
    expect(store.reading.restoreLine).toBeNull()
  })
})
