import { defineComponent } from 'vue'
import { describe, expect, it, vi } from 'vite-plus/test'
import { mount } from '@vue/test-utils'
import ChapterFindBar from '@/components/workbench/ChapterFindBar.vue'
import HighlightedText from '@/components/workbench/HighlightedText.vue'
import SourcePreview from '@/components/workbench/SourcePreview.vue'
import WorkbenchLeftPane from '@/components/workbench/WorkbenchLeftPane.vue'
import { useWorkbenchSearchShortcuts } from '@/composables/useWorkbenchSearchShortcuts'
import { createLiteralSearchMatcher } from '@/domain/workbench'
import type { BookSearchViewState, ChapterFindViewState } from '@/types/search'
import type { ChapterEntry } from '@/types/workbench'

const sampleChapters: ChapterEntry[] = [
  {
    id: 'ch-1',
    kind: 'heading',
    title: '第一章 星海初见',
    level: 3,
    hasTitleLine: true,
    runes: 120,
    lines: 4,
    bytes: 360,
    contentSha256: 'sha-1',
    confidence: 1,
    updatedAt: '2026-12-02T00:00:00Z',
  },
  {
    id: 'ch-2',
    kind: 'heading',
    title: '第二章 归途',
    level: 3,
    hasTitleLine: true,
    runes: 90,
    lines: 3,
    bytes: 270,
    contentSha256: 'sha-2',
    confidence: 1,
    updatedAt: '2026-12-02T00:00:00Z',
  },
]

const sampleSearchState: BookSearchViewState = {
  query: '星海',
  matchCase: false,
  regex: false,
  loading: false,
  error: '',
  activeMatchKey: null,
  collapsedChapterIds: new Set(),
  focusSeq: 0,
  result: {
    bookId: 'book-1',
    bookRevision: 1,
    query: '星海',
    totalMatches: 2,
    returnedMatches: 2,
    matchedChapters: 1,
    truncated: false,
    groups: [
      {
        chapterId: 'ch-1',
        chapterTitle: '第一章 星海初见',
        chapterIndex: 0,
        totalInBook: 2,
        matches: [
          {
            chapterId: 'ch-1',
            line: -1,
            inTitle: true,
            before: '第一章 ',
            match: '星海',
            after: '初见',
            matchCol: 0,
            start: 4,
            end: 6,
          },
          {
            chapterId: 'ch-1',
            line: 1,
            inTitle: false,
            before: '跨越',
            match: '星海',
            after: '的旅途',
            matchCol: 0,
            start: 2,
            end: 4,
          },
        ],
      },
    ],
  },
}

describe('WorkbenchLeftPane, ChapterFindBar, HighlightedText & search shortcuts', () => {
  it('switches outline/search tabs in WorkbenchLeftPane, shows badge, and emits match selection', async () => {
    const wrapper = mount(WorkbenchLeftPane, {
      props: {
        activeTab: 'outline',
        chapters: sampleChapters,
        diagnostics: [],
        selectedChapterId: 'ch-1',
        selectedChapterIds: ['ch-1'],
        searchState: sampleSearchState,
      },
    })

    expect(wrapper.find('[data-testid="left-pane-search-badge"]').text()).toBe('2')
    await wrapper.find('[data-testid="left-pane-tab-search"]').trigger('click')
    expect(wrapper.emitted('update:activeTab')).toEqual([['search']])

    await wrapper.setProps({ activeTab: 'search' })
    expect(wrapper.find('[data-testid="book-search-summary"]').text()).toContain('2')
    await wrapper.find('[data-testid="book-search-toggle-all"]').trigger('click')
    expect(wrapper.emitted('toggle-all-search-groups')).toHaveLength(1)
  })

  it('renders ChapterFindBar interactions, keyboard navigation, and inline error', async () => {
    const find: ChapterFindViewState = {
      open: true,
      query: '星海',
      matchCase: false,
      regex: false,
      loading: false,
      error: '',
      currentIndex: 1,
      totalCount: 5,
      truncated: false,
      focusSeq: 1,
    }
    const wrapper = mount(ChapterFindBar, { props: { find } })
    expect(wrapper.find('[data-testid="chapter-find-count"]').text()).toBe('2 / 5')

    const input = wrapper.find('[data-testid="chapter-find-input"]')
    await input.trigger('keydown', { key: 'Enter' })
    await input.trigger('keydown', { key: 'Enter', shiftKey: true })
    await input.trigger('keydown', { key: 'Escape' })
    await wrapper.find('[data-testid="chapter-find-promote"]').trigger('click')

    expect(wrapper.emitted('next')).toHaveLength(1)
    expect(wrapper.emitted('prev')).toHaveLength(1)
    expect(wrapper.emitted('close')).toHaveLength(1)
    expect(wrapper.emitted('promote-book-search')).toHaveLength(1)

    await wrapper.setProps({ find: { ...find, error: 'Invalid regex' } })
    expect(wrapper.find('[data-testid="chapter-find-error"]').text()).toBe('Invalid regex')
  })

  it('renders HighlightedText and SourcePreview heading highlight with safe <mark> tags', async () => {
    const matcher = createLiteralSearchMatcher('星海', false)

    const hl = mount(HighlightedText, {
      props: { text: '星海与星海', matcher, activeMatchCol: 1 },
    })
    const marks = hl.findAll('mark')
    expect(marks).toHaveLength(2)
    expect(marks[0]!.attributes('data-active-match')).toBeUndefined()
    expect(marks[1]!.attributes('data-active-match')).toBe('true')

    const spanHl = mount(HighlightedText, {
      props: {
        text: '星海与星海',
        spans: [{ start: 4, end: 6, matchCol: 0 }],
        offsetShift: 4,
        activeMatchCol: 0,
      },
    })
    expect(spanHl.findAll('mark')).toHaveLength(1)
    expect(spanHl.find('mark').text()).toBe('星海')

    const preview = mount(SourcePreview, {
      props: {
        bookId: 'book-1',
        chapters: sampleChapters,
        chapter: sampleChapters[0]!,
        previewMode: 'source',
        contentMode: 'reading',
        sourceWindow: {
          chapter: sampleChapters[0]!,
          lines: ['第一行星海内容', '第二行普通内容'],
          startLine: 0,
          totalLines: 2,
          hasPrev: false,
          truncated: false,
          loading: false,
          highlightLine: -1,
        },
        textHighlight: {
          mode: 'literal',
          query: '星海',
          matchCase: false,
          activeLine: -1,
          activeMatchCol: 0,
          activeInTitle: true,
        },
      },
    })

    expect(preview.find('[data-testid="preview-open-chapter-find"]').exists()).toBe(false)
    const heading = preview.find('[data-testid="source-chapter-heading"]')
    expect(heading.classes()).toContain('bg-muted/55')
    const headingMarks = heading.findAll('mark')
    expect(headingMarks).toHaveLength(1)
    expect(headingMarks[0]!.attributes('data-active-match')).toBe('true')

    // 即使存在活跃搜索高亮，非搜索焦点行（如诊断跳转）仍保留 warning 警示底色。
    await preview.setProps({
      textHighlight: {
        mode: 'literal',
        query: '星海',
        matchCase: false,
        activeLine: 0,
        activeMatchCol: 0,
        activeInTitle: false,
      },
    })
    expect(preview.find('[data-testid="source-chapter-heading"]').classes()).toContain(
      'bg-tone-warning-soft/75',
    )
  })

  it('routes Mod+Shift+F to book search and Mod+F to chapter find without hijacking edit mode', () => {
    const openBookSearch = vi.fn()
    const openChapterFind = vi.fn()
    let editing = false

    const Host = defineComponent({
      setup() {
        useWorkbenchSearchShortcuts({
          isActiveBookOpen: () => true,
          canOpenChapterFind: () => true,
          isEditingChapter: () => editing,
          openBookSearch,
          openChapterFind,
        })
        return () => null
      },
    })
    const wrapper = mount(Host)

    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'f', metaKey: true, shiftKey: true }))
    expect(openBookSearch).toHaveBeenCalledTimes(1)

    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'f', ctrlKey: true }))
    expect(openChapterFind).toHaveBeenCalledTimes(1)

    // 编辑模式放行 Mod+F 给 CodeMirror，不触发只读章内查找。
    editing = true
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'f', metaKey: true }))
    expect(openChapterFind).toHaveBeenCalledTimes(1)

    // 编辑模式按 Mod+Shift+F 仍可唤起全书搜索。
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'f', ctrlKey: true, shiftKey: true }))
    expect(openBookSearch).toHaveBeenCalledTimes(2)

    wrapper.unmount()
  })
})
