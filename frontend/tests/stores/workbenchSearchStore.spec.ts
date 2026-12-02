import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { createPinia, setActivePinia } from 'pinia'
import { flushPromises } from '@vue/test-utils'
import { registerPreviewBook, resetPreviewWorkbench } from '@/api/preview/workbench'
import {
  byteLength,
  countLines,
  countRunes,
  createPreviewBookRecord,
  recomputeStats,
  simpleHash,
} from '@/api/preview/fixtures/bookFixture'
import { workbenchApi } from '@/api/workbench'
import { MAX_ACCUMULATED_LINES, PREVIEW_FULL_LOAD_LINES } from '@/stores/helpers/workbenchPreview'
import { useNoticeStore } from '@/stores/useNoticeStore'
import { useWorkbenchStore } from '@/stores/useWorkbenchStore'

function registerCustomBook(
  id: string,
  name: string,
  chapters: Array<{ id: string; title: string; body: string; hasTitleLine?: boolean }>,
) {
  const rec = createPreviewBookRecord({ id, name })
  const now = '2026-12-02T00:00:00Z'
  rec.bodies.clear()
  rec.baselines.clear()
  rec.outline.trash = []
  rec.outline.chapters = chapters.map((spec) => {
    const hash = simpleHash(spec.body)
    rec.bodies.set(spec.id, spec.body)
    return {
      id: spec.id,
      kind: 'heading' as const,
      title: spec.title,
      originalDisplay: spec.title,
      level: 3 as const,
      hasTitleLine: spec.hasTitleLine ?? true,
      runes: countRunes(spec.title) + countRunes(spec.body),
      lines: countLines(spec.body),
      bytes: byteLength(spec.body),
      contentSha256: hash,
      originalSha256: hash,
      confidence: 1,
      updatedAt: now,
    }
  })
  rec.book.stats = recomputeStats(rec.outline, 0, false)
  registerPreviewBook(rec)
}

describe('workbenchSearchStore & Plan C chapter loading', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    setActivePinia(createPinia())
    resetPreviewWorkbench()
  })

  afterEach(() => {
    vi.restoreAllMocks()
    vi.useRealTimers()
  })

  it('loads normal chapters in full from line 0 even when jumping to a deep targetLine', async () => {
    const lines = Array.from({ length: 1200 }, (_, i) => `正文第 ${i + 1} 行：星辰大海`)
    registerCustomBook('book-plan-c-normal', '常规长章样书', [
      { id: 'ch-long', title: '第一章 长章', body: lines.join('\n') },
    ])

    const store = useWorkbenchStore()
    await store.openBook('book-plan-c-normal')
    await flushPromises()

    expect(store.previewStartLine).toBe(0)
    expect(store.previewLines).toHaveLength(1200)
    expect(store.previewTruncated).toBe(false)
    expect(store.previewHasPrev).toBe(false)

    // 跳转到深处行也不应触发前文分页横幅。
    store.jumpToChapterLine('ch-long', 900)
    await flushPromises()
    expect(store.previewStartLine).toBe(0)
    expect(store.previewHasPrev).toBe(false)
    expect(store.highlightLine).toBe(900)
    const seqBefore = store.highlightSeq
    store.jumpToChapterLine('ch-long', 900)
    expect(store.highlightSeq).toBe(seqBefore + 1)
  })

  it('guards loadMorePreview against re-entrancy, error retry loops, and accumulated cap', async () => {
    const lines = Array.from({ length: PREVIEW_FULL_LOAD_LINES + 500 }, (_, i) => `第${i + 1}行`)
    registerCustomBook('book-oversize', '未分章巨著', [
      { id: 'ch-huge', title: '全文', body: lines.join('\n') },
    ])

    const store = useWorkbenchStore()
    await store.openBook('book-oversize')
    await flushPromises()

    expect(store.previewTruncated).toBe(true)
    expect(store.previewLines.length).toBeLessThan(lines.length)
    expect(store.previewAutoLoadCapped).toBe(false)

    // 模拟加载失败：置 previewLoadMoreError = true 防止自动续载死循环。
    const spy = vi.spyOn(workbenchApi, 'readChapterWindow').mockRejectedValueOnce(new Error('io'))
    await store.loadMorePreview()
    expect(store.previewLoadMoreError).toBe(true)
    spy.mockRestore()

    // 手动再次点击重试成功后错误态清除。
    await store.loadMorePreview()
    expect(store.previewLoadMoreError).toBe(false)
    expect(store.previewLines.length).toBeGreaterThan(2000)
    expect(MAX_ACCUMULATED_LINES).toBeGreaterThanOrEqual(20_000)
  })

  it('performs debounced book search, handles regex error inline, jumps to title/line, and refreshes on revision change', async () => {
    registerCustomBook('book-search-demo', '全书搜索样书', [
      { id: 'ch-1', title: '第一章 青莲剑歌', body: '青莲出尘，剑指星河。\n普通段落。' },
      { id: 'ch-2', title: '第二章 归途', body: '远处再见青莲影子。\n青莲与青莲相映。' },
    ])

    const store = useWorkbenchStore()
    const noticeStore = useNoticeStore()
    await store.openBook('book-search-demo')
    await flushPromises()

    store.openBookSearch()
    expect(store.leftTab).toBe('search')

    store.setBookSearchQuery('青莲')
    vi.advanceTimersByTime(200)
    await flushPromises()

    expect(store.bookSearchError).toBe('')
    expect(store.bookSearchResult?.matchedChapters).toBe(2)
    expect(store.bookSearchResult?.totalMatches).toBe(5)

    // 点击标题命中跳转到 -1 并高亮标题。
    const titleHit = store.bookSearchResult!.groups[0]!.matches[0]!
    expect(titleHit.inTitle).toBe(true)
    store.jumpToBookSearchMatch(titleHit)
    await flushPromises()
    expect(store.selectedChapterId).toBe('ch-1')
    expect(store.highlightLine).toBe(-1)
    expect(store.activeTextHighlight?.activeInTitle).toBe(true)

    // 点击第二章第二处正文命中。
    const bodyHit = store.bookSearchResult!.groups[1]!.matches[1]!
    store.jumpToBookSearchMatch(bodyHit)
    await flushPromises()
    expect(store.selectedChapterId).toBe('ch-2')
    expect(store.highlightLine).toBe(bodyHit.line)
    expect(store.activeTextHighlight?.activeLine).toBe(bodyHit.line)
    expect(store.activeTextHighlight?.activeMatchCol).toBe(bodyHit.matchCol)

    // 修改第二章内容触发 revision 递增，活跃全书搜索自动刷新。
    await store.setContentMode('edit')
    await flushPromises()
    store.updateDraft({ body: '已经改掉全部关键词。' })
    await store.flushPendingEdit()
    vi.advanceTimersByTime(220)
    await flushPromises()
    expect(store.bookSearchResult?.matchedChapters).toBe(1)

    // 非法正则只走内联错误提示，不弹出 Toast。
    const beforeNotices = noticeStore.notices.length
    store.setBookSearchRegex(true)
    store.setBookSearchQuery('[invalid')
    vi.advanceTimersByTime(200)
    await flushPromises()
    expect(store.bookSearchError).not.toBe('')
    expect(noticeStore.notices.length).toBe(beforeNotices)
  })

  it('supports local zero-IPC chapter find, remote fallback on truncated chapters, and promote to book search', async () => {
    registerCustomBook('book-chapter-find', '章内查找样书', [
      { id: 'ch-1', title: '第一章 明月', body: '明月几时有\n把酒问青天\n明月照归人' },
      { id: 'ch-2', title: '第二章 尾声', body: '明月依旧在' },
    ])

    const store = useWorkbenchStore()
    await store.openBook('book-chapter-find')
    await flushPromises()

    const searchSpy = vi.spyOn(workbenchApi, 'searchBook')
    store.openChapterFind('明月')
    await flushPromises()

    // 常规完整章零 IPC 直接命中标题 + 第 0 行 + 第 2 行。
    expect(searchSpy).not.toHaveBeenCalled()
    expect(store.chapterFindMatches).toHaveLength(3)
    expect(store.chapterFindIndex).toBe(0)
    expect(store.highlightLine).toBe(-1)

    store.stepChapterFind(1)
    expect(store.chapterFindIndex).toBe(1)
    expect(store.highlightLine).toBe(0)

    store.stepChapterFind(-1)
    expect(store.chapterFindIndex).toBe(0)

    // 一键转全书搜索：关闭章内查找条并切换左栏全书搜索立即检索。
    store.promoteChapterFindToBook()
    await flushPromises()
    expect(store.chapterFindOpen).toBe(false)
    expect(store.leftTab).toBe('search')
    expect(searchSpy).toHaveBeenCalledTimes(1)
    expect(store.bookSearchResult?.matchedChapters).toBe(2)

    // 正则模式在常规章也统一走后端单章搜索，保证前后端引擎与错误体系一致，并产出精确行内高亮区间。
    searchSpy.mockClear()
    store.openChapterFind('明月|青天')
    store.setChapterFindRegex(true)
    vi.advanceTimersByTime(300)
    await flushPromises()
    expect(searchSpy).toHaveBeenCalledTimes(1)
    expect(searchSpy).toHaveBeenCalledWith(
      'book-chapter-find',
      expect.objectContaining({ chapterId: 'ch-1', regex: true }),
    )
    expect(store.chapterFindMatches).toHaveLength(4)
    expect(store.activeTextHighlight?.mode).toBe('spans')
    if (store.activeTextHighlight?.mode === 'spans') {
      expect(store.activeTextHighlight.lineSpans.get(1)).toEqual([
        { start: 3, end: 5, matchCol: 0 },
      ])
    }
    store.setChapterFindRegex(false)
    store.closeChapterFind()

    // 超大截断章走后端单章兜底。
    const hugeLines = Array.from({ length: PREVIEW_FULL_LOAD_LINES + 100 }, (_, i) =>
      i === PREVIEW_FULL_LOAD_LINES + 50 ? '远方孤星锚点' : `填充第${i + 1}行`,
    )
    registerCustomBook('book-huge-find', '超大单章查找', [
      { id: 'ch-huge', title: '大章', body: hugeLines.join('\n') },
    ])
    await store.openBook('book-huge-find')
    await flushPromises()
    expect(store.previewTruncated).toBe(true)

    store.openChapterFind('远方孤星锚点')
    vi.advanceTimersByTime(220)
    await flushPromises()
    expect(store.chapterFindMatches).toHaveLength(1)
    expect(store.chapterFindMatches[0]!.line).toBe(PREVIEW_FULL_LOAD_LINES + 50)
    // 窗口应自动跳转定位到该远端命中行附近。
    expect(store.previewStartLine).toBeGreaterThan(0)
  })

  it('resets chapter-find index on chapter switch and clears highlightLine on query clear', async () => {
    registerCustomBook('book-find-polish', '边界回归样书', [
      { id: 'ch-1', title: '第一章 晨曦', body: '星光一\n星光二\n星光三' },
      { id: 'ch-2', title: '第二章 暮色', body: '星光甲\n星光乙\n星光丙\n星光丁' },
    ])

    const store = useWorkbenchStore()
    await store.openBook('book-find-polish')
    await flushPromises()

    // 第一章停在下标 2 后切到第二章：下标清零且不强行拉走新章阅读顶部。
    store.openChapterFind('星光')
    await flushPromises()
    store.stepChapterFind(1)
    store.stepChapterFind(1)
    expect(store.chapterFindIndex).toBe(2)

    store.selectChapter('ch-2')
    await flushPromises()
    expect(store.chapterFindIndex).toBe(-1)
    expect(store.highlightLine).toBeNull()

    // 在第二章步进后再清空查询词：行级底色高亮同步清零。
    store.stepChapterFind(1)
    expect(store.chapterFindIndex).toBe(0)
    expect(store.highlightLine).toBe(0)

    store.setChapterFindQuery('')
    await flushPromises()
    expect(store.highlightLine).toBeNull()

    // 全书搜索跳转后清空查询词：同样清除行级底色残影。
    store.openBookSearch('星光')
    await flushPromises()
    const hit = store.bookSearchResult!.groups[0]!.matches[0]!
    store.jumpToBookSearchMatch(hit)
    await flushPromises()
    expect(store.highlightLine).toBe(hit.line)

    store.setBookSearchQuery('')
    await flushPromises()
    expect(store.highlightLine).toBeNull()
  })
})
