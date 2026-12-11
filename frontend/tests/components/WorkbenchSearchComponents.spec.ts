import { defineComponent, nextTick } from 'vue'
import { undoDepth } from '@codemirror/commands'
import { EditorView } from '@codemirror/view'
import { afterEach, describe, expect, it, vi } from 'vite-plus/test'
import { mount } from '@vue/test-utils'
import ChapterDiffView from '@/components/workbench/ChapterDiffView.vue'
import ChapterFindBar from '@/components/workbench/ChapterFindBar.vue'
import {
  clearChapterEditorCache,
  createChapterEditorEngine,
} from '@/components/workbench/chapterEditorEngine'
import HighlightedText from '@/components/workbench/HighlightedText.vue'
import SourcePreview from '@/components/workbench/SourcePreview.vue'
import WorkbenchLeftPane from '@/components/workbench/WorkbenchLeftPane.vue'
import { useWorkbenchSearchShortcuts } from '@/composables/useWorkbenchSearchShortcuts'
import { createLiteralSearchMatcher, previewSearchReplacement } from '@/domain/workbench'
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
  replaceOpen: false,
  replaceText: '',
  replacing: false,
  replaceFocusSeq: 0,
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
  afterEach(() => {
    vi.restoreAllMocks()
  })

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
    expect(wrapper.find('[data-testid="chapter-find-count"]').text()).toBe('2/5')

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

    // 可替换模式（编辑态）：折叠展开替换行、Enter 替换当前、Mod+Enter 全部替换。
    const editWrapper = mount(ChapterFindBar, {
      props: { find, replaceable: true, replaceOpen: false, replaceText: '银河' },
    })
    expect(editWrapper.find('[data-testid="chapter-find-replace-row"]').exists()).toBe(false)
    await editWrapper.find('[data-testid="chapter-find-toggle-replace"]').trigger('click')
    expect(editWrapper.emitted('update:replaceOpen')).toEqual([[true]])

    await editWrapper.setProps({ replaceOpen: true })
    const replaceInput = editWrapper.find('[data-testid="chapter-find-replace-input"]')
    expect(replaceInput.exists()).toBe(true)
    await replaceInput.trigger('keydown', { key: 'Enter' })
    await replaceInput.trigger('keydown', { key: 'Enter', metaKey: true })
    expect(editWrapper.emitted('replace-one')).toHaveLength(1)
    expect(editWrapper.emitted('replace-all')).toHaveLength(1)
  })

  it('renders book-wide replace preview (<del>/<ins>), non-nested row actions, and confirm dialog', async () => {
    // 验证字面量与正则捕获组替换预览（含中文紧跟 $1 边界）。
    expect(previewSearchReplacement('林凡', '林凡', '林帆$1', false, false)).toBe('林帆$1')
    expect(previewSearchReplacement('清溪宗', '(清溪)(宗)', '$1门', false, true)).toBe('清溪门')
    expect(previewSearchReplacement('清溪宗', '[invalid', '$1', false, true)).toBeNull()

    vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(400)
    vi.spyOn(HTMLElement.prototype, 'offsetHeight', 'get').mockReturnValue(400)
    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockReturnValue({
      x: 0,
      y: 0,
      top: 0,
      left: 0,
      right: 320,
      bottom: 400,
      width: 320,
      height: 400,
      toJSON: () => ({}),
    })

    const replaceBookAll = vi.fn().mockResolvedValue(true)
    const wrapper = mount(WorkbenchLeftPane, {
      props: {
        activeTab: 'search',
        chapters: sampleChapters,
        diagnostics: [],
        selectedChapterId: 'ch-1',
        selectedChapterIds: ['ch-1'],
        replaceBookAll,
        searchState: {
          ...sampleSearchState,
          replaceOpen: true,
          replaceText: '星河',
        },
      },
      attachTo: document.body,
    })
    await nextTick()

    expect(wrapper.find('[data-testid="book-search-replace-row"]').exists()).toBe(true)
    // 严格禁止按钮嵌套（<button> 内不得出现子 <button>）。
    expect(wrapper.findAll('button button')).toHaveLength(0)

    // 展开替换栏后，每条匹配展示行内红绿 diff 预览（<del> 旧词 + <ins> 新词）。
    const dels = wrapper.findAll('del')
    const ins = wrapper.findAll('ins')
    expect(dels.length).toBeGreaterThanOrEqual(1)
    expect(dels[0]!.text()).toBe('星海')
    expect(ins.length).toBeGreaterThanOrEqual(1)
    expect(ins[0]!.text()).toBe('星河')

    // 点击按章替换与单条替换按钮分别派发对应事件。
    await wrapper.find('[data-testid="book-search-replace-chapter-ch-1"]').trigger('click')
    expect(wrapper.emitted('replace-search-chapter')).toEqual([['ch-1']])

    await wrapper.find('[data-testid="book-search-replace-match-ch-1--1-0"]').trigger('click')
    expect(wrapper.emitted('replace-search-match')?.[0]?.[0]).toMatchObject({
      chapterId: 'ch-1',
      line: -1,
      inTitle: true,
      matchCol: 0,
    })

    // 点击全部替换弹出确认弹窗，确认后调用 replaceBookAll。
    await wrapper.find('[data-testid="book-search-replace-all"]').trigger('click')
    const confirmBtn = document.body.querySelector<HTMLButtonElement>(
      '[data-testid="book-replace-confirm-btn"]',
    )
    expect(confirmBtn).not.toBeNull()
    confirmBtn!.click()
    await vi.waitFor(() => {
      expect(replaceBookAll).toHaveBeenCalledTimes(1)
    })

    wrapper.unmount()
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

  it('routes cross-platform find and replace shortcuts without macOS Cmd+H conflict', () => {
    const openBookSearch = vi.fn()
    const openBookReplace = vi.fn()
    const openChapterFind = vi.fn()
    const openEditorFind = vi.fn()
    let editing = false
    let apple = false

    const Host = defineComponent({
      setup() {
        useWorkbenchSearchShortcuts({
          isActiveBookOpen: () => true,
          canOpenChapterFind: () => !editing,
          isEditingChapter: () => editing,
          openBookSearch,
          openBookReplace,
          openChapterFind,
          openEditorFind,
          isApple: () => apple,
        })
        return () => null
      },
    })
    const wrapper = mount(Host)

    // 全书搜索 & 全书替换（三端统一 Mod+Shift+F / Mod+Shift+H）。
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'f', metaKey: true, shiftKey: true }))
    expect(openBookSearch).toHaveBeenCalledTimes(1)
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'h', ctrlKey: true, shiftKey: true }))
    expect(openBookReplace).toHaveBeenCalledTimes(1)

    // 阅读态 Mod+F 唤起只读章内查找，Ctrl+H 不触发替换。
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'f', ctrlKey: true }))
    expect(openChapterFind).toHaveBeenCalledTimes(1)
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'h', ctrlKey: true }))
    expect(openEditorFind).not.toHaveBeenCalled()

    // Windows/Linux 编辑态：Mod+F 唤起编辑查找，Ctrl+H 与 Ctrl+Alt+F 唤起编辑替换。
    editing = true
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'f', ctrlKey: true }))
    expect(openEditorFind).toHaveBeenLastCalledWith(false, undefined)
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'h', ctrlKey: true }))
    expect(openEditorFind).toHaveBeenLastCalledWith(true, undefined)
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'f', ctrlKey: true, altKey: true }))
    expect(openEditorFind).toHaveBeenCalledTimes(3)

    // macOS 编辑态：Cmd+Option+F（即使 Option+F 产出 'ƒ'，凭 code=KeyF 仍命中）唤起编辑替换；Cmd+H 放行系统隐藏。
    apple = true
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'h', metaKey: true }))
    expect(openEditorFind).toHaveBeenCalledTimes(3)
    window.dispatchEvent(
      new KeyboardEvent('keydown', { key: 'ƒ', code: 'KeyF', metaKey: true, altKey: true }),
    )
    expect(openEditorFind).toHaveBeenCalledTimes(4)
    expect(openEditorFind).toHaveBeenLastCalledWith(true, undefined)

    // 编辑模式按 Mod+Shift+F / Mod+Shift+H 仍可随时唤起全书搜索与替换。
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'f', metaKey: true, shiftKey: true }))
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'h', metaKey: true, shiftKey: true }))
    expect(openBookSearch).toHaveBeenCalledTimes(2)
    expect(openBookReplace).toHaveBeenCalledTimes(2)

    // 捕获阶段优先于聚焦编辑区冒泡拦截（模拟 CodeMirror macOS Ctrl-f/Shift-Ctrl-f 与缓存态防吞键）。
    const editorEl = document.createElement('div')
    editorEl.setAttribute('contenteditable', 'true')
    const bubbleSeenDefaultPrevented: boolean[] = []
    editorEl.addEventListener('keydown', (ev) => {
      bubbleSeenDefaultPrevented.push(ev.defaultPrevented)
      ev.preventDefault()
    })
    document.body.appendChild(editorEl)
    try {
      editorEl.dispatchEvent(
        new KeyboardEvent('keydown', {
          key: 'f',
          code: 'KeyF',
          ctrlKey: true,
          bubbles: true,
          cancelable: true,
        }),
      )
      editorEl.dispatchEvent(
        new KeyboardEvent('keydown', {
          key: 'F',
          code: 'KeyF',
          ctrlKey: true,
          shiftKey: true,
          bubbles: true,
          cancelable: true,
        }),
      )
      expect(bubbleSeenDefaultPrevented).toEqual([true, true])
      expect(openEditorFind).toHaveBeenCalledTimes(5)
      expect(openBookSearch).toHaveBeenCalledTimes(3)
    } finally {
      editorEl.remove()
    }

    wrapper.unmount()
  })

  it('keeps headless CodeMirror search panel off-DOM so coveredMargins never clips drag-selection scroll to bottom=0', () => {
    const host = document.createElement('div')
    document.body.appendChild(host)
    const engine = createChapterEditorEngine({
      parent: host,
      chapterKey: 'editor:margin-check:ch-1',
      initialDoc: '第一行星海\n第二行测试\n第三行星海',
      onDocChange: () => {},
      onSave: () => {},
      onBlur: () => {},
    })

    try {
      const metrics = engine.setSearchState(
        { open: true, query: '星海', replace: '', matchCase: false, regex: false },
        false,
      )
      expect(metrics.totalCount).toBe(2)

      const cmRoot = host.querySelector<HTMLElement>('.cm-editor')
      expect(cmRoot).not.toBeNull()
      const cmView = EditorView.findFromDOM(cmRoot!)
      expect(cmView).not.toBeNull()

      // 不得在 .cm-editor 内注入 display:none 的 .cm-panels，否则 coveredMargins 返回 bottom=0 触发拖选自动向下滚。
      expect(cmView!.dom.querySelector('.cm-panels')).toBeNull()
      const margins = cmView!.state
        .facet(EditorView.coveredMargins)
        .map((fn) => fn(cmView!))
        .filter((m): m is NonNullable<typeof m> => m != null)
      expect(margins).toEqual([])
    } finally {
      engine.destroy()
      host.remove()
    }
  })

  it('evicts cached chapter undo history when unidirectional cacheEpoch advances', () => {
    clearChapterEditorCache()
    const host = document.createElement('div')
    document.body.appendChild(host)
    const engine = createChapterEditorEngine({
      parent: host,
      chapterKey: 'editor:epoch-book:ch-1',
      initialDoc: '第一章原文',
      cacheEpoch: 1,
      onDocChange: () => {},
      onSave: () => {},
      onBlur: () => {},
    })

    try {
      const view = EditorView.findFromDOM(host.querySelector<HTMLElement>('.cm-editor')!)!
      view.dispatch({ changes: { from: 0, to: 5, insert: '第一章改稿' } })
      expect(undoDepth(view.state)).toBeGreaterThan(0)

      // 切到第二章写入 epoch=1 缓存；切回第一章（同 epoch）保留撤销历史。
      engine.switchChapter('editor:epoch-book:ch-2', '第二章原文')
      engine.switchChapter('editor:epoch-book:ch-1', '第一章改稿')
      expect(undoDepth(view.state)).toBeGreaterThan(0)

      // 再次切到第二章后推进外部 cacheEpoch=2（模拟全书替换/清洗/还原），切回第一章即使文本一致也不应复用过期撤销栈。
      engine.switchChapter('editor:epoch-book:ch-2', '第二章原文')
      engine.setCacheEpoch(2)
      engine.switchChapter('editor:epoch-book:ch-1', '第一章改稿')
      expect(undoDepth(view.state)).toBe(0)
    } finally {
      engine.destroy()
      clearChapterEditorCache()
      host.remove()
    }
  })

  it('shows oversize diff banner and revert button when large chapter diff omits line hunks', () => {
    const wrapper = mount(ChapterDiffView, {
      props: {
        chapter: { ...sampleChapters[0]!, edited: true },
        diff: {
          bookId: 'book-1',
          bookRevision: 3,
          chapterId: 'ch-1',
          canRevert: true,
          titleChanged: false,
          bodyChanged: true,
          addedLines: 0,
          deletedLines: 0,
          truncated: true,
          hunks: [],
        },
        loading: false,
        reverting: false,
      },
    })

    expect(wrapper.find('[data-testid="chapter-diff-oversize-banner"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="chapter-diff-revert-all-btn"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="chapter-diff-missing-baseline-banner"]').exists()).toBe(
      false,
    )
    wrapper.unmount()
  })
})
