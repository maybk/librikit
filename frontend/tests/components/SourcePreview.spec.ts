import { defineComponent, h, nextTick, ref } from 'vue'
import { undo } from '@codemirror/commands'
import { EditorSelection } from '@codemirror/state'
import { EditorView } from '@codemirror/view'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vite-plus/test'
import { AppContextMenuHost } from '@/components/base/context-menu'
import { clearChapterEditorCache } from '@/components/workbench/chapterEditorEngine'
import SourcePreview from '@/components/workbench/SourcePreview.vue'
import {
  estimateSourceLineHeight,
  getLineGutterWidthClass,
} from '@/components/workbench/lineGutter'
import { useWorkbenchSearchShortcuts } from '@/composables/useWorkbenchSearchShortcuts'
import type { ChapterFindOpenRequest } from '@/types/search'
import type { ChapterDiff, ChapterEntry, SourceWindowViewState } from '@/types/workbench'

function makeSourceWindow(
  lines: readonly string[],
  overrides: Partial<SourceWindowViewState> = {},
): SourceWindowViewState {
  return {
    lines,
    startLine: 0,
    totalLines: lines.length,
    truncated: false,
    loading: false,
    highlightLine: null,
    ...overrides,
  }
}

const chapterOne: ChapterEntry = {
  id: 'ch-1',
  kind: 'heading',
  level: 3,
  title: 'Chapter 1',
  hasTitleLine: true,
  runes: 240,
  lines: 4,
  bytes: 512,
  contentSha256: 'sha-1',
  confidence: 1,
  updatedAt: '2026-11-30T00:00:00Z',
}

const chapterTwo: ChapterEntry = {
  id: 'ch-2',
  kind: 'front_matter',
  level: 3,
  title: 'Front Matter',
  hasTitleLine: false,
  runes: 120,
  lines: 3,
  bytes: 256,
  contentSha256: 'sha-2',
  confidence: 1,
  updatedAt: '2026-11-30T00:00:00Z',
}

describe('SourcePreview 3-mode viewer, virtualization, and ChapterEditor', () => {
  const originalResizeObserver = globalThis.ResizeObserver

  const stubViewport = (width = 480, height = 400) => {
    vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(width)
    vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(height)
  }

  afterEach(() => {
    clearChapterEditorCache()
    document.body.innerHTML = ''
    vi.restoreAllMocks()
    globalThis.ResizeObserver = originalResizeObserver
  })

  it('measures wrapped row heights dynamically so multi-line rows never overlap', async () => {
    stubViewport(480, 400)
    const heightsByIndex = new Map<number, number>([
      [0, 28],
      [1, 76.2],
      [2, 52],
    ])

    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (
      this: HTMLElement,
    ) {
      const idxAttr = this.getAttribute('data-index')
      const height = idxAttr !== null ? (heightsByIndex.get(Number(idxAttr)) ?? 28) : 0
      return new DOMRect(0, 0, 480, height)
    })

    const wrapper = mount(SourcePreview, {
      attachTo: document.body,
      props: {
        chapter: chapterOne,
        sourceWindow: makeSourceWindow([
          'First body paragraph',
          'Long wrapped paragraph line',
          'Second wrapped paragraph',
        ]),
        previewMode: 'source',
        contentMode: 'reading',
      },
    })
    await nextTick()
    await nextTick()

    expect(wrapper.find('[data-testid="source-chapter-heading"]').text()).toBe('Chapter 1')
    const lineCountMeta = wrapper.get('[data-testid="preview-line-count"]')
    expect(lineCountMeta.classes()).toContain('tabular-nums')
    expect(lineCountMeta.classes()).not.toContain('font-mono')
    const rows = wrapper.findAll('[data-index]')
    expect(rows).toHaveLength(3)
    expect(rows[0]!.attributes('style')).toContain('translateY(0px)')
    expect(rows[1]!.attributes('style')).toContain('translateY(28px)')
    expect(rows[2]!.attributes('style')).toContain('translateY(105px)')
    expect(wrapper.find('.relative.w-full').attributes('style')).toContain('height: 157px')

    wrapper.unmount()
  })

  it('supports split-line rules for headed vs unheaded chapters and line context menu', async () => {
    stubViewport(480, 400)
    const menuHost = mount(AppContextMenuHost, { attachTo: document.body })
    const wrapper = mount(SourcePreview, {
      attachTo: document.body,
      props: {
        chapter: chapterOne,
        sourceWindow: makeSourceWindow(['First body line', 'Second body line', 'Hidden Heading']),
        previewMode: 'source',
        contentMode: 'reading',
        outputPreview: {
          files: [
            {
              index: 1,
              fileName: '001_Chapter 1.txt',
              estimatedLen: 512,
              chapters: 1,
              firstTitle: 'Chapter 1',
            },
          ],
          activeTarget: null,
          preview: {
            fileIndex: 1,
            fileName: '001_Chapter 1.txt',
            format: 'txt',
            encoding: 'UTF-8',
            lineEnding: 'LF',
            text: 'Chapter 1\nFirst body line',
            truncated: false,
            estimatedLen: 512,
            chapters: 1,
            firstTitle: 'Chapter 1',
          },
          loading: false,
        },
      },
    })
    await nextTick()
    await nextTick()

    // Reading mode omits the permanent line-number gutter for a clean book-page layout,
    // while keeping right-click context menu splitting intact.
    expect(wrapper.find('[data-testid="source-split-line-1"]').exists()).toBe(false)

    // Right-clicking a line opens the floating context menu with split & copy actions.
    await wrapper
      .find('[data-source-line="3"]')
      .trigger('contextmenu', { clientX: 120, clientY: 160 })
    await nextTick()
    const menu = document.body.querySelector('[data-testid="source-line-context-menu"]')
    expect(menu).not.toBeNull()
    expect(menu?.querySelector('[data-testid="source-context-split-btn"]')).not.toBeNull()
    menu!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await flushPromises()
    await nextTick()
    expect(document.body.querySelector('[data-testid="source-line-context-menu"]')).toBeNull()

    // In Raw Text mode, permanent gutter split triggers follow headed vs unheaded rules.
    await wrapper.setProps({ contentMode: 'raw' })
    await nextTick()
    expect(wrapper.find('[data-testid="source-split-line-1"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="source-split-line-3"]').exists()).toBe(true)

    // For an unheaded chapter (hasTitleLine = false), line 0 (1-based line 1) cannot be split.
    await wrapper.setProps({
      chapter: chapterTwo,
      sourceWindow: makeSourceWindow(['Front line 1', 'Front line 2', 'Front line 3']),
    })
    await nextTick()
    expect(wrapper.find('[data-testid="source-chapter-heading"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="source-split-line-1"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="source-split-line-2"]').exists()).toBe(true)

    await wrapper.setProps({ previewMode: 'output' })
    await nextTick()
    expect(wrapper.find('[data-testid="output-file-preview"]').exists()).toBe(true)

    wrapper.unmount()
    menuHost.unmount()
  })

  it('switches across Reading, Raw Text, and Edit modes, handles Cmd+S save, and displays oversize guard', async () => {
    stubViewport(520, 400)
    const wrapper = mount(SourcePreview, {
      attachTo: document.body,
      props: {
        chapter: chapterOne,
        sourceWindow: makeSourceWindow(['　　第一段正文内容。', '   ', '    第二段带半角空格。']),
        previewMode: 'source',
        contentMode: 'reading',
        editor: {
          hasTitleLine: true,
          draftTitle: 'Chapter 1',
          draftBody: 'Body text here',
          status: 'dirty',
          loading: false,
          oversize: false,
          error: '',
        },
      },
    })
    await nextTick()
    await nextTick()

    // Reading mode strips leading indentation and justifies prose.
    const readingSpan = wrapper.find('[data-source-line="1"] > span:last-child')
    expect(readingSpan.element.textContent).toBe('第一段正文内容。')
    expect(readingSpan.classes()).toContain('text-justify')

    // Click Raw Text mode option in 3-state content SegmentedControl.
    await wrapper.find('[data-testid="content-mode-raw"]').trigger('click')
    expect(wrapper.emitted('update:contentMode')?.[0]).toEqual(['raw'])

    await wrapper.setProps({ contentMode: 'raw' })
    await nextTick()
    const rawSpan = wrapper.find('[data-source-line="1"] > span:last-child')
    expect(rawSpan.element.textContent).toBe('　　第一段正文内容。')
    expect(rawSpan.classes()).toContain('whitespace-pre-wrap')

    // Switch to Edit mode -> lazily mounts CodeMirror 6 ChapterEditor without cluttering labels/shortcut hints.
    await wrapper.find('[data-testid="content-mode-edit"]').trigger('click')
    expect(wrapper.emitted('update:contentMode')?.[1]).toEqual(['edit'])

    await wrapper.setProps({ contentMode: 'edit' })
    await flushPromises()
    await nextTick()
    expect(wrapper.find('[data-testid="chapter-editor"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="toolbar-editor-status"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="chapter-editor-save-btn"]').text()).not.toContain('⌘')
    expect(wrapper.find('[data-testid="chapter-editor-save-btn"]').text()).not.toContain('Ctrl')

    const titleInput = wrapper.find<HTMLInputElement>('[data-testid="chapter-editor-title"]')
    await titleInput.setValue('Edited Chapter 1')
    expect(wrapper.emitted('update:draftTitle')).toEqual([['Edited Chapter 1']])

    let cmView: EditorView | null = null
    await vi.waitFor(() => {
      const bodyWrapper = wrapper.find('[data-testid="chapter-editor-body"]')
      expect(bodyWrapper.exists()).toBe(true)
      cmView = EditorView.findFromDOM(bodyWrapper.element as HTMLElement)
      expect(cmView).not.toBeNull()
    })
    expect(cmView!.state.doc.toString()).toBe('Body text here')
    cmView!.dispatch({
      changes: { from: 0, to: cmView!.state.doc.length, insert: 'Updated body text' },
    })
    expect(wrapper.emitted('update:draftBody')).toEqual([['Updated body text']])

    // Save button and Cmd/Ctrl+S both trigger save-edit.
    await wrapper.find('[data-testid="chapter-editor-save-btn"]').trigger('click')
    expect(wrapper.emitted('save-edit')).toHaveLength(1)

    // In-chapter find & replace opens unified ChapterFindBar (no native .cm-search DOM panel).
    await wrapper.find('[data-testid="chapter-editor-find-btn"]').trigger('click')
    await nextTick()
    expect(wrapper.find('[data-testid="chapter-find-bar"]').exists()).toBe(true)
    expect(wrapper.find('.cm-search').exists()).toBe(false)

    // Type query into unified find bar, verify live match count, expand replace row, replace all, and undo in one step.
    cmView!.dispatch({
      changes: { from: 0, to: cmView!.state.doc.length, insert: 'alpha beta alpha' },
    })
    await wrapper.find('[data-testid="chapter-find-input"]').setValue('alpha')
    await nextTick()
    expect(wrapper.find('[data-testid="chapter-find-count"]').text()).toBe('1/2')

    await wrapper.find('[data-testid="chapter-find-toggle-replace"]').trigger('click')
    await nextTick()
    await wrapper.find('[data-testid="chapter-find-replace-input"]').setValue('omega')
    await wrapper.find('[data-testid="chapter-find-replace-all"]').trigger('click')
    await nextTick()
    expect(cmView!.state.doc.toString()).toBe('omega beta omega')
    expect(wrapper.find('[data-testid="chapter-find-count"]').text()).toBe('0/0')

    // Headless CM6 replaceAll stays on native undo history.
    undo(cmView!)
    expect(cmView!.state.doc.toString()).toBe('alpha beta alpha')

    // Named regex capture groups & CJK adjacency match Go/Preview semantics identically.
    cmView!.dispatch({
      changes: { from: 0, to: cmView!.state.doc.length, insert: '清溪宗与清溪宗' },
    })
    await wrapper.find('[data-testid="chapter-find-regex"]').trigger('click')
    await wrapper.find('[data-testid="chapter-find-input"]').setValue('(?<sect>清溪)宗')
    await wrapper.find('[data-testid="chapter-find-replace-input"]').setValue('${sect}门')
    await wrapper.find('[data-testid="chapter-find-replace-all"]').trigger('click')
    await nextTick()
    expect(cmView!.state.doc.toString()).toBe('清溪门与清溪门')

    await wrapper.find('[data-testid="chapter-find-close"]').trigger('click')
    await nextTick()
    expect(wrapper.find('[data-testid="chapter-find-bar"]').exists()).toBe(false)

    // Oversize chapter shows safety guard with switch-to-raw action.
    await wrapper.setProps({
      editor: {
        hasTitleLine: true,
        draftTitle: 'Chapter 1',
        draftBody: '',
        status: 'idle',
        loading: false,
        oversize: true,
        error: '',
      },
    })
    await nextTick()
    expect(wrapper.find('[data-testid="chapter-editor-oversize"]').exists()).toBe(true)
    await wrapper.find('[data-testid="editor-switch-to-raw"]').trigger('click')
    expect(wrapper.emitted('update:contentMode')?.[2]).toEqual(['raw'])

    wrapper.unmount()
  })

  it('preserves undo history and keeps shortcuts and editor callbacks live after remounting from serialized cache', async () => {
    stubViewport(520, 400)
    const chapter: ChapterEntry = { ...chapterOne, id: 'ch-remount', title: '第一章 星海初见' }
    const draftBodies: string[] = []
    let saveCount = 0

    const Host = defineComponent({
      setup() {
        const contentMode = ref<'reading' | 'edit'>('edit')
        const draftBody = ref('星海初见，星海归途')
        const findRequest = ref<ChapterFindOpenRequest | null>(null)
        useWorkbenchSearchShortcuts({
          isActiveBookOpen: () => true,
          canOpenChapterFind: () => contentMode.value !== 'edit',
          isEditingChapter: () => contentMode.value === 'edit',
          openBookSearch: () => {},
          openChapterFind: () => {},
          openEditorFind: (replaceMode, initialQuery) => {
            findRequest.value = {
              seq: (findRequest.value?.seq ?? 0) + 1,
              replaceMode,
              initialQuery,
            }
          },
          isApple: () => true,
        })
        return { contentMode, draftBody, findRequest }
      },
      render() {
        return h(SourcePreview, {
          bookId: 'book-cache',
          chapters: [chapter],
          chapter,
          previewMode: 'source',
          contentMode: this.contentMode,
          sourceWindow: makeSourceWindow([this.draftBody]),
          editorFindRequest: this.findRequest,
          editor: {
            hasTitleLine: true,
            draftTitle: '第一章 星海初见',
            draftBody: this.draftBody,
            status: 'saved' as const,
            loading: false,
            oversize: false,
            error: '',
          },
          'onUpdate:draftBody': (next: string) => {
            this.draftBody = next
            draftBodies.push(next)
          },
          onSaveEdit: () => {
            saveCount += 1
          },
        })
      },
    })

    const wrapper = mount(Host, { attachTo: document.body })

    try {
      const waitForView = async () => {
        let view: EditorView | null = null
        await vi.waitFor(() => {
          const body = wrapper.find('[data-testid="chapter-editor-body"]')
          expect(body.exists()).toBe(true)
          view = EditorView.findFromDOM(body.element as HTMLElement)
          expect(view).not.toBeNull()
        })
        return view!
      }

      const firstView = await waitForView()
      // 产生一条撤销记录并选中「星海」，再切去阅读又切回编辑以命中纯数据缓存。
      firstView.dispatch({
        changes: { from: firstView.state.doc.length, to: firstView.state.doc.length, insert: '。' },
        selection: EditorSelection.single(0, 2),
      })
      expect(draftBodies).toEqual(['星海初见，星海归途。'])

      wrapper.vm.contentMode = 'reading'
      await nextTick()
      wrapper.vm.contentMode = 'edit'
      await flushPromises()
      await nextTick()

      const cmView = await waitForView()
      // 选区与撤销栈均应从纯数据缓存完整恢复。
      expect(
        cmView.state.sliceDoc(cmView.state.selection.main.from, cmView.state.selection.main.to),
      ).toBe('星海')

      // 编辑区聚焦状态下按 Cmd+F（走统一捕获阶段路由），应打开查找条并自动回填编辑器选区。
      cmView.dom.tabIndex = -1
      cmView.dom.focus()
      cmView.contentDOM.dispatchEvent(
        new KeyboardEvent('keydown', {
          metaKey: true,
          key: 'f',
          code: 'KeyF',
          keyCode: 70,
          bubbles: true,
          cancelable: true,
        }),
      )
      await nextTick()
      expect(wrapper.find('[data-testid="chapter-find-bar"]').exists()).toBe(true)
      expect(
        (wrapper.find('[data-testid="chapter-find-input"]').element as HTMLInputElement).value,
      ).toBe('星海')

      // 等首次聚焦微任务落定后，在编辑区改选「归途」并按 macOS Ctrl+F，捕获阶段应先于 CM6 Emacs 键位触发并更新词条。
      await flushPromises()
      cmView.dispatch({ selection: EditorSelection.single(7, 9) })
      cmView.dom.focus()
      cmView.contentDOM.dispatchEvent(
        new KeyboardEvent('keydown', {
          ctrlKey: true,
          key: 'f',
          code: 'KeyF',
          keyCode: 70,
          bubbles: true,
          cancelable: true,
        }),
      )
      await nextTick()
      expect(
        (wrapper.find('[data-testid="chapter-find-input"]').element as HTMLInputElement).value,
      ).toBe('归途')

      // 撤销栈、正文改动回调、Mod+S 保存与 Escape 关查找条全部指向当前存活实例。
      expect(undo(cmView)).toBe(true)
      expect(cmView.state.doc.toString()).toBe('星海初见，星海归途')
      expect(draftBodies.at(-1)).toBe('星海初见，星海归途')

      const saveMod = /Mac|iPhone|iPad|iPod/i.test(navigator.platform)
        ? { metaKey: true }
        : { ctrlKey: true }
      cmView.contentDOM.dispatchEvent(
        new KeyboardEvent('keydown', {
          ...saveMod,
          key: 's',
          code: 'KeyS',
          keyCode: 83,
          bubbles: true,
          cancelable: true,
        }),
      )
      expect(saveCount).toBe(1)

      cmView.contentDOM.dispatchEvent(
        new KeyboardEvent('keydown', {
          key: 'Escape',
          code: 'Escape',
          keyCode: 27,
          bubbles: true,
          cancelable: true,
        }),
      )
      await nextTick()
      expect(wrapper.find('[data-testid="chapter-find-bar"]').exists()).toBe(false)
    } finally {
      wrapper.unmount()
    }
  })

  it('renders ChapterDiffView with inline spans, hunk revert, and confirmed full-chapter revert', async () => {
    stubViewport(520, 400)
    const sampleDiff: ChapterDiff = {
      bookId: 'book-1',
      bookRevision: 4,
      chapterId: 'ch-1',
      canRevert: true,
      titleChanged: true,
      originalTitle: 'Chapter 1',
      currentTitle: 'Chapter 1 Revised',
      bodyChanged: true,
      addedLines: 1,
      deletedLines: 1,
      hunks: [
        {
          index: 0,
          oldStart: 0,
          oldLines: 1,
          newStart: 0,
          newLines: 1,
          lines: [
            {
              op: 'delete',
              oldLine: 0,
              newLine: -1,
              text: '旧正文一段',
              spans: [
                { op: 'delete', text: '旧' },
                { op: 'equal', text: '正文一段' },
              ],
            },
            {
              op: 'insert',
              oldLine: -1,
              newLine: 0,
              text: '新正文一段',
              spans: [
                { op: 'insert', text: '新' },
                { op: 'equal', text: '正文一段' },
              ],
            },
          ],
        },
      ],
    }

    const revertChapter = vi.fn(async () => true)
    const wrapper = mount(SourcePreview, {
      attachTo: document.body,
      props: {
        bookId: 'book-1',
        chapter: { ...chapterOne, edited: true },
        sourceWindow: makeSourceWindow(['新正文一段']),
        previewMode: 'source',
        contentMode: 'reading',
        chapterDiff: {
          open: true,
          data: sampleDiff,
          loading: false,
          reverting: false,
        },
        revertChapter,
      },
    })
    await nextTick()

    expect(wrapper.find('[data-testid="preview-toggle-chapter-diff"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="chapter-diff-view"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="chapter-diff-title-card"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="chapter-diff-added-count"]').text()).toBe('+1')
    expect(wrapper.find('[data-testid="chapter-diff-deleted-count"]').text()).toBe('-1')
    // 0-based diff coordinates (oldStart=0, oldLine=0) must render as 1-based L1 and line number 1.
    const hunkCard = wrapper.find('[data-testid="chapter-diff-hunk-0"]')
    expect(hunkCard.text()).toContain('L1')
    expect(hunkCard.text()).not.toContain('L0')
    expect(hunkCard.findAll('span').some((el) => el.text().trim() === '1')).toBe(true)

    await wrapper.find('[data-testid="chapter-diff-revert-hunk-0"]').trigger('click')
    expect(wrapper.emitted('revert-hunk')).toEqual([[0]])

    await wrapper.find('[data-testid="chapter-diff-revert-all-btn"]').trigger('click')
    await flushPromises()
    const confirmBtn = document.body.querySelector<HTMLButtonElement>(
      '[data-testid="chapter-diff-revert-confirm-btn"]',
    )
    expect(confirmBtn).not.toBeNull()
    confirmBtn!.click()
    await flushPromises()
    expect(revertChapter).toHaveBeenCalledTimes(1)

    // Untitled front_matter chapter diff revert confirmation must display "前言", never the raw UUID.
    const rawId = '01a22cc5-d85e-7306-9339-c158538c4570'
    await wrapper.setProps({
      chapter: {
        ...chapterTwo,
        id: rawId,
        kind: 'front_matter',
        title: '',
        edited: true,
      },
      chapterDiff: {
        open: true,
        data: {
          ...sampleDiff,
          chapterId: rawId,
          titleChanged: false,
          originalTitle: '',
          currentTitle: '',
        },
        loading: false,
        reverting: false,
      },
    })
    await nextTick()
    await wrapper.find('[data-testid="chapter-diff-revert-all-btn"]').trigger('click')
    await flushPromises()
    const dialog = document.body.querySelector('[role="alertdialog"]')
    expect(dialog?.querySelector('h2')?.textContent?.trim()).toBe('还原章节？')
    expect(dialog?.textContent).not.toContain(rawId)
    expect(dialog?.textContent).toContain('前言')

    // Missing baseline (bodyChanged=true, canRevert=false, hunks=[]) renders unavailable empty state, never a blank pane.
    await wrapper.setProps({
      chapter: { ...chapterOne, edited: true },
      chapterDiff: {
        open: true,
        data: {
          bookId: 'book-1',
          bookRevision: 4,
          chapterId: 'ch-1',
          canRevert: false,
          titleChanged: false,
          bodyChanged: true,
          hunks: [],
        },
        loading: false,
        reverting: false,
      },
    })
    await nextTick()
    expect(wrapper.find('[data-testid="chapter-diff-view"]').text()).toContain('暂无修改前快照')

    wrapper.unmount()
  })

  it('maps adaptive gutter width tiers and estimates wrapped row heights cleanly', () => {
    expect(getLineGutterWidthClass(1)).toBe('w-6')
    expect(getLineGutterWidthClass(99)).toBe('w-6')
    expect(getLineGutterWidthClass(100)).toBe('w-7')
    expect(getLineGutterWidthClass(1000)).toBe('w-9')
    expect(getLineGutterWidthClass(10000)).toBe('w-11')
    expect(getLineGutterWidthClass(100000)).toBe('w-14')

    expect(estimateSourceLineHeight('   ', { monoFont: false, containerWidth: 520 })).toBe(10)
    expect(estimateSourceLineHeight('', { monoFont: true, containerWidth: 520 })).toBe(28)
    const shortBody = estimateSourceLineHeight('短段落。', {
      monoFont: false,
      containerWidth: 520,
    })
    const longBody = estimateSourceLineHeight('这是一段需要折行显示的长正文内容。'.repeat(8), {
      monoFont: false,
      containerWidth: 520,
    })
    expect(longBody).toBeGreaterThan(shortBody * 2)
  })

  it('locks ChapterDiffView revert confirm and ChapterBreakDialog during async confirmation and keeps open on failure', async () => {
    stubViewport(520, 400)
    let resolveRevert!: (ok: boolean) => void
    const confirmRevertChapter = vi.fn(
      () =>
        new Promise<boolean>((resolve) => {
          resolveRevert = resolve
        }),
    )
    let resolveSplit!: (ok: boolean) => void
    const confirmSplitAtLine = vi.fn(
      () =>
        new Promise<boolean>((resolve) => {
          resolveSplit = resolve
        }),
    )

    const wrapper = mount(SourcePreview, {
      attachTo: document.body,
      props: {
        chapter: { ...chapterOne, edited: true },
        sourceWindow: makeSourceWindow(['First body line', 'Second body line', 'New Heading Line']),
        previewMode: 'source',
        contentMode: 'reading',
        chapterDiff: {
          open: true,
          data: {
            bookId: 'book-1',
            bookRevision: 2,
            chapterId: 'ch-1',
            canRevert: true,
            titleChanged: false,
            bodyChanged: true,
            hunks: [
              {
                index: 0,
                oldStart: 0,
                oldLines: 1,
                newStart: 0,
                newLines: 1,
                lines: [{ op: 'insert', oldLine: 0, newLine: 1, text: 'Edited' }],
              },
            ],
          },
          loading: false,
          reverting: false,
        },
        revertChapter: confirmRevertChapter,
        splitAtLine: confirmSplitAtLine,
      },
    })
    await nextTick()

    await wrapper.get('[data-testid="chapter-diff-revert-all-btn"]').trigger('click')
    await flushPromises()
    const revertConfirmBtn = document.body.querySelector<HTMLButtonElement>(
      '[data-testid="chapter-diff-revert-confirm-btn"]',
    )!
    revertConfirmBtn.click()
    await nextTick()
    expect(confirmRevertChapter).toHaveBeenCalledTimes(1)
    expect(revertConfirmBtn.disabled).toBe(true)

    resolveRevert(false)
    await flushPromises()
    expect(
      document.body.querySelector('[data-testid="chapter-diff-revert-confirm-btn"]'),
    ).not.toBeNull()

    revertConfirmBtn.click()
    await nextTick()
    resolveRevert(true)
    await flushPromises()
    expect(
      document.body.querySelector('[data-testid="chapter-diff-revert-confirm-btn"]'),
    ).toBeNull()

    // Switch to raw text viewer and test ChapterBreakDialog async lock & failure preservation.
    await wrapper.setProps({
      contentMode: 'raw',
      chapterDiff: { open: false, data: null, loading: false, reverting: false },
    })
    await nextTick()
    await nextTick()
    await wrapper.get('[data-testid="source-split-line-3"]').trigger('click')
    await flushPromises()

    const splitBtn = document.body.querySelector<HTMLButtonElement>(
      '[data-testid="chapter-break-confirm-btn"]',
    )!
    const splitInput = document.body.querySelector<HTMLInputElement>(
      '[data-testid="chapter-break-title-input"]',
    )!
    splitBtn.click()
    await nextTick()
    expect(confirmSplitAtLine).toHaveBeenCalledTimes(1)
    expect(splitBtn.disabled).toBe(true)
    expect(splitInput.disabled).toBe(true)

    resolveSplit(false)
    await flushPromises()
    expect(document.body.querySelector('[data-testid="chapter-break-dialog"]')).not.toBeNull()
    expect(splitBtn.disabled).toBe(false)

    splitBtn.click()
    await nextTick()
    resolveSplit(true)
    await flushPromises()
    expect(document.body.querySelector('[data-testid="chapter-break-dialog"]')).toBeNull()

    wrapper.unmount()
  })
})
