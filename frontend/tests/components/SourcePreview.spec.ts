import { nextTick } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vite-plus/test'
import SourcePreview from '@/components/workbench/SourcePreview.vue'
import {
  estimateSourceLineHeight,
  getLineGutterWidthClass,
} from '@/components/workbench/lineGutter'
import type { OutlineNode } from '@/types/workbench'

const chapterOne: OutlineNode = {
  id: 'ch-1',
  kind: 'heading',
  level: 1,
  title: { raw: 'Chapter 1', display: 'Chapter 1', line: 11 },
  range: { startLine: 11, endLine: 14, start: 0, end: 240 },
  runes: 240,
  confidence: 1,
  disposition: 'include',
}

const chapterTwo: OutlineNode = {
  id: 'ch-2',
  kind: 'heading',
  level: 1,
  title: { raw: 'Chapter 2', display: 'Chapter 2', line: 15 },
  range: { startLine: 15, endLine: 17, start: 240, end: 360 },
  runes: 120,
  confidence: 1,
  disposition: 'include',
}

describe('SourcePreview dynamic virtualization', () => {
  const originalResizeObserver = globalThis.ResizeObserver

  const stubViewport = (width = 480, height = 400) => {
    vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(width)
    vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(height)
  }

  afterEach(() => {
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
        node: chapterOne,
        lines: ['Short heading', 'Long wrapped paragraph line', 'Second wrapped paragraph'],
        startLine: 11,
        truncated: false,
        loading: false,
        previewMode: 'source',
        highlightLine: null,
      },
    })
    await nextTick()
    await nextTick()

    const rows = wrapper.findAll('[data-index]')
    expect(rows).toHaveLength(3)
    expect(rows[0]!.attributes('style')).toContain('translateY(0px)')
    expect(rows[1]!.attributes('style')).toContain('translateY(28px)')
    // 76.2 rounds up to 77px via Math.ceil -> 28 + 77 = 105px (no sub-pixel overlap)
    expect(rows[2]!.attributes('style')).toContain('translateY(105px)')

    const totalContainer = wrapper.find('.relative.w-full')
    expect(totalContainer.attributes('style')).toContain('height: 157px')

    wrapper.unmount()
  })

  it('remeasures visible rows when scroll container width narrows', async () => {
    stubViewport(800, 400)
    let activeHeights = new Map<number, number>([
      [0, 28],
      [1, 28],
      [2, 28],
    ])
    const resizeCallbacks: Array<{ cb: ResizeObserverCallback; targets: Set<Element> }> = []

    class MockResizeObserver implements ResizeObserver {
      private entry: { cb: ResizeObserverCallback; targets: Set<Element> }

      constructor(cb: ResizeObserverCallback) {
        this.entry = { cb, targets: new Set() }
        resizeCallbacks.push(this.entry)
      }

      observe(target: Element) {
        this.entry.targets.add(target)
      }

      unobserve(target: Element) {
        this.entry.targets.delete(target)
      }

      disconnect() {
        this.entry.targets.clear()
      }
    }

    globalThis.ResizeObserver = MockResizeObserver

    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (
      this: HTMLElement,
    ) {
      const idxAttr = this.getAttribute('data-index')
      const height = idxAttr !== null ? (activeHeights.get(Number(idxAttr)) ?? 28) : 0
      return new DOMRect(0, 0, 480, height)
    })

    const wrapper = mount(SourcePreview, {
      attachTo: document.body,
      props: {
        node: chapterOne,
        lines: ['Line 1', 'Line 2 wraps when narrow', 'Line 3'],
        startLine: 11,
        truncated: false,
        loading: false,
        previewMode: 'source',
        highlightLine: null,
      },
    })
    await nextTick()
    await nextTick()

    const scrollEl = wrapper.find('.overflow-y-auto').element
    const triggerContainerResize = (width: number) => {
      for (const observer of resizeCallbacks) {
        if (!observer.targets.has(scrollEl)) continue
        observer.cb(
          [
            {
              target: scrollEl,
              contentRect: new DOMRectReadOnly(0, 0, width, 400),
              borderBoxSize: [],
              contentBoxSize: [],
              devicePixelContentBoxSize: [],
            },
          ],
          {} as ResizeObserver,
        )
      }
    }

    triggerContainerResize(800)
    await nextTick()
    expect(wrapper.findAll('[data-index]')[2]!.attributes('style')).toContain('translateY(56px)')

    // Narrow the preview pane so line 2 wraps into 4 visual lines (100px)
    activeHeights = new Map<number, number>([
      [0, 28],
      [1, 100],
      [2, 28],
    ])
    triggerContainerResize(360)
    await nextTick()
    await nextTick()

    const updatedRows = wrapper.findAll('[data-index]')
    expect(updatedRows[1]!.attributes('style')).toContain('translateY(28px)')
    expect(updatedRows[2]!.attributes('style')).toContain('translateY(128px)')

    wrapper.unmount()
  })

  it('isolates cached row measurements on chapter switch and falls back safely when height is 0', async () => {
    stubViewport(480, 400)
    const wrapper = mount(SourcePreview, {
      attachTo: document.body,
      props: {
        node: chapterOne,
        lines: ['Alpha', 'Beta'],
        startLine: 11,
        truncated: false,
        loading: false,
        previewMode: 'source',
        highlightLine: null,
      },
    })
    await nextTick()
    await nextTick()

    // In headless DOM (height = 0), reading-mode estimateSize (47px for title row) keeps rows non-overlapping
    const initialRows = wrapper.findAll('[data-index]')
    expect(initialRows[0]!.attributes('style')).toContain('translateY(0px)')
    expect(initialRows[1]!.attributes('style')).toContain('translateY(47px)')

    const scrollEl = wrapper.find('.overflow-y-auto').element
    scrollEl.scrollTop = 120

    await wrapper.setProps({
      node: chapterTwo,
      lines: ['Gamma', 'Delta'],
      startLine: 15,
    })
    await nextTick()

    expect(scrollEl.scrollTop).toBe(0)
    expect(wrapper.findAll('[data-index]')[0]!.text()).toContain('16')
    expect(wrapper.findAll('[data-index]')[0]!.text()).toContain('Gamma')

    wrapper.unmount()
  })

  it('remeasures rows when chapter lines are replaced in place (e.g. encoding switch)', async () => {
    stubViewport(480, 400)
    let activeHeights = new Map<number, number>([
      [0, 28],
      [1, 28],
    ])

    vi.spyOn(HTMLElement.prototype, 'getBoundingClientRect').mockImplementation(function (
      this: HTMLElement,
    ) {
      const idxAttr = this.getAttribute('data-index')
      const height = idxAttr !== null ? (activeHeights.get(Number(idxAttr)) ?? 28) : 0
      return new DOMRect(0, 0, 480, height)
    })

    const wrapper = mount(SourcePreview, {
      attachTo: document.body,
      props: {
        node: chapterOne,
        lines: ['Garbled', 'Next line'],
        startLine: 11,
        truncated: false,
        loading: false,
        previewMode: 'source',
        highlightLine: null,
      },
    })
    await nextTick()
    await nextTick()
    expect(wrapper.findAll('[data-index]')[1]!.attributes('style')).toContain('translateY(28px)')

    activeHeights = new Map<number, number>([
      [0, 84],
      [1, 28],
    ])
    await wrapper.setProps({
      lines: ['Decoded multi-line paragraph after encoding switch', 'Next line'],
    })
    await nextTick()
    await nextTick()

    expect(wrapper.findAll('[data-index]')[1]!.attributes('style')).toContain('translateY(84px)')

    wrapper.unmount()
  })

  it('exposes per-line split button for inner lines and switches cleanly to output preview mode', async () => {
    stubViewport(480, 400)
    const wrapper = mount(SourcePreview, {
      attachTo: document.body,
      props: {
        node: chapterOne,
        lines: ['Chapter 1', 'First body line', 'Hidden Heading'],
        startLine: 11,
        truncated: false,
        loading: false,
        previewMode: 'source',
        highlightLine: null,
        plannedFiles: [
          {
            index: 1,
            fileName: '001_Chapter 1.txt',
            estimatedLen: 512,
            chapters: 1,
            firstTitle: 'Chapter 1',
          },
        ],
        outputPreview: {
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
      },
    })
    await nextTick()
    await nextTick()

    // First line of chapter (1-based line 12) cannot be split; inner lines (13, 14) expose gutter split button.
    expect(wrapper.find('[data-testid="source-split-line-12"]').exists()).toBe(false)
    const gutterBtn = wrapper.find('[data-testid="source-split-line-14"]')
    expect(gutterBtn.exists()).toBe(true)
    // Gutter width adapts cleanly to 2-digit line numbers (w-6) with zero right-side inline button.
    expect(gutterBtn.classes()).toContain('w-6')
    expect(wrapper.find('[data-source-line="14"]').element.children).toHaveLength(2)

    // Right-clicking an inner line opens the shared floating context menu with split & copy actions.
    await wrapper
      .find('[data-source-line="14"]')
      .trigger('contextmenu', { clientX: 120, clientY: 160 })
    await nextTick()
    const menu = document.body.querySelector('[data-testid="source-line-context-menu"]')
    expect(menu).not.toBeNull()
    expect(menu?.hasAttribute('data-dismissable-layer')).toBe(true)
    expect(menu?.querySelector('[data-testid="source-context-split-btn"]')).not.toBeNull()
    expect(menu?.querySelector('[data-testid="source-context-copy-btn"]')).not.toBeNull()

    // Pressing Escape on the menu bubbles through document/window and dismisses Reka UI ContextMenu.
    menu!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await flushPromises()
    await nextTick()
    expect(document.body.querySelector('[data-testid="source-line-context-menu"]')).toBeNull()

    // Entering loading state closes an open context menu so no ghost menu reappears after reload.
    await wrapper
      .find('[data-source-line="14"]')
      .trigger('contextmenu', { clientX: 120, clientY: 160 })
    await nextTick()
    expect(document.body.querySelector('[data-testid="source-line-context-menu"]')).not.toBeNull()
    await wrapper.setProps({ loading: true })
    await nextTick()
    await wrapper.setProps({ loading: false })
    await nextTick()
    expect(document.body.querySelector('[data-testid="source-line-context-menu"]')).toBeNull()

    // Switching chapters synchronously (without loading) also dismisses the context menu and allows reopening cleanly.
    await wrapper
      .find('[data-source-line="14"]')
      .trigger('contextmenu', { clientX: 120, clientY: 160 })
    await nextTick()
    expect(document.body.querySelector('[data-testid="source-line-context-menu"]')).not.toBeNull()
    await wrapper.setProps({
      node: chapterTwo,
      lines: ['Chapter 2', 'Second chapter body', 'Another inner line'],
      startLine: 15,
    })
    await nextTick()
    expect(document.body.querySelector('[data-testid="source-line-context-menu"]')).toBeNull()
    await wrapper
      .find('[data-source-line="17"]')
      .trigger('contextmenu', { clientX: 120, clientY: 160 })
    await nextTick()
    const reopened = document.body.querySelector('[data-testid="source-line-context-menu"]')
    expect(reopened).not.toBeNull()
    expect(reopened?.textContent).toContain('17')
    reopened!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await flushPromises()
    await nextTick()
    expect(document.body.querySelector('[data-testid="source-line-context-menu"]')).toBeNull()

    // Larger line numbers automatically widen the gutter so digits never clip.
    await wrapper.setProps({
      node: {
        ...chapterOne,
        range: { startLine: 1200, endLine: 1205, start: 0, end: 240 },
      },
      startLine: 1200,
    })
    await nextTick()
    expect(wrapper.find('[data-testid="source-split-line-1203"]').classes()).toContain('w-9')

    await wrapper.setProps({ previewMode: 'output' })
    await nextTick()
    expect(wrapper.find('[data-testid="output-file-preview"]').exists()).toBe(true)

    wrapper.unmount()
  })

  it('normalizes leading spaces and justifies prose in reading mode while preserving raw whitespace in mono view', async () => {
    stubViewport(520, 400)
    const wrapper = mount(SourcePreview, {
      attachTo: document.body,
      props: {
        node: chapterOne,
        lines: ['第一章 标题', '　　第一段正文内容。', '   ', '    第二段带半角空格。'],
        startLine: 11,
        truncated: false,
        loading: false,
        previewMode: 'source',
        highlightLine: null,
      },
    })
    await nextTick()
    await nextTick()

    // Reading mode (default): title line gets heading typography; body strips leading spaces, justifies, and fills pane width;
    // blank spacer row omits the clipped gutter split button.
    const titleSpan = wrapper.find('[data-source-line="12"] > span:last-child')
    const bodySpan = wrapper.find('[data-source-line="13"] > span:last-child')
    expect(titleSpan.classes()).toContain('font-semibold')
    expect(bodySpan.element.textContent).toBe('第一段正文内容。')
    expect(bodySpan.classes()).toContain('text-justify')
    expect(wrapper.find('[data-testid="source-split-line-14"]').exists()).toBe(false)
    expect(wrapper.find('.relative.w-full').classes()).not.toContain('max-w-3xl')

    // Toggling to Plain Text mode preserves exact full-width and half-width indentation verbatim and enables blank-line gutter split.
    await wrapper.find('[data-testid="preview-font-toggle"]').trigger('click')
    await nextTick()
    const rawBodySpan = wrapper.find('[data-source-line="13"] > span:last-child')
    expect(rawBodySpan.element.textContent).toBe('　　第一段正文内容。')
    expect(rawBodySpan.classes()).toContain('whitespace-pre-wrap')
    expect(wrapper.find('[data-testid="source-split-line-14"]').exists()).toBe(true)
    expect(wrapper.find('.relative.w-full').classes()).not.toContain('max-w-3xl')

    wrapper.unmount()
  })

  it('maps line-number counts cleanly across all five adaptive gutter width tiers and estimates wrapped row heights', () => {
    expect(getLineGutterWidthClass(1)).toBe('w-6')
    expect(getLineGutterWidthClass(99)).toBe('w-6')
    expect(getLineGutterWidthClass(100)).toBe('w-7')
    expect(getLineGutterWidthClass(999)).toBe('w-7')
    expect(getLineGutterWidthClass(1000)).toBe('w-9')
    expect(getLineGutterWidthClass(9999)).toBe('w-9')
    expect(getLineGutterWidthClass(10000)).toBe('w-11')
    expect(getLineGutterWidthClass(99999)).toBe('w-11')
    expect(getLineGutterWidthClass(100000)).toBe('w-14')

    expect(estimateSourceLineHeight('   ', { monoFont: false, containerWidth: 520 })).toBe(10)
    expect(
      estimateSourceLineHeight('第一章 初见', {
        monoFont: false,
        isTitle: true,
        containerWidth: 520,
      }),
    ).toBe(47)
    const shortBody = estimateSourceLineHeight('短段落。', {
      monoFont: false,
      containerWidth: 520,
    })
    const longBody = estimateSourceLineHeight('这是一段需要折行显示的长正文内容。'.repeat(8), {
      monoFont: false,
      containerWidth: 520,
    })
    expect(shortBody).toBe(38)
    expect(longBody).toBeGreaterThan(shortBody * 2)
    expect(estimateSourceLineHeight('', { monoFont: true, containerWidth: 520 })).toBe(28)
  })

  it('keeps scroll containers mounted during chapter and output reloads and delays spinner overlays', async () => {
    vi.useFakeTimers()
    try {
      stubViewport(520, 400)
      const wrapper = mount(SourcePreview, {
        attachTo: document.body,
        props: {
          node: chapterOne,
          contentNode: chapterOne,
          lines: ['Chapter 1', 'Body line'],
          startLine: 11,
          truncated: false,
          loading: false,
          previewMode: 'source',
          highlightLine: null,
          plannedFiles: [
            {
              index: 1,
              fileName: '001_Chapter 1.txt',
              estimatedLen: 512,
              chapters: 1,
              firstTitle: 'Chapter 1',
            },
          ],
          outputPreview: {
            fileIndex: 1,
            fileName: '001_Chapter 1.txt',
            format: 'txt',
            encoding: 'UTF-8',
            lineEnding: 'LF',
            text: 'Chapter 1\nBody line',
            truncated: false,
            estimatedLen: 512,
            chapters: 1,
            firstTitle: 'Chapter 1',
          },
          outputPreviewLoading: false,
        },
      })
      await nextTick()
      await nextTick()

      const scrollElBefore = wrapper.find('.overflow-y-auto').element

      // Fast chapter switch (<150ms): preserves scrollRef DOM and never flashes spinner overlay.
      await wrapper.setProps({ node: chapterTwo, loading: true })
      await nextTick()
      expect(wrapper.find('.overflow-y-auto').element).toBe(scrollElBefore)
      expect(wrapper.findAll('[data-index]')).toHaveLength(2)
      expect(wrapper.find('[data-testid="source-preview-loading-overlay"]').exists()).toBe(false)

      vi.advanceTimersByTime(100)
      await nextTick()
      expect(wrapper.find('[data-testid="source-preview-loading-overlay"]').exists()).toBe(false)

      // Slow reload (>=150ms): shows non-destructive overlay while keeping rows mounted.
      vi.advanceTimersByTime(60)
      await nextTick()
      expect(wrapper.find('[data-testid="source-preview-loading-overlay"]').exists()).toBe(true)
      expect(wrapper.find('.overflow-y-auto').element).toBe(scrollElBefore)

      await wrapper.setProps({
        contentNode: chapterTwo,
        lines: ['Chapter 2', 'Second body'],
        startLine: 15,
        loading: false,
      })
      await nextTick()
      expect(wrapper.find('[data-testid="source-preview-loading-overlay"]').exists()).toBe(false)
      expect(wrapper.find('.overflow-y-auto').element).toBe(scrollElBefore)

      // Output preview mode applies the same zero-unmount + delayed overlay contract.
      await wrapper.setProps({ previewMode: 'output' })
      await nextTick()
      await nextTick()
      const outputScrollBefore = wrapper.find('.overflow-y-auto').element
      await wrapper.setProps({ outputPreviewLoading: true })
      await nextTick()
      expect(wrapper.find('.overflow-y-auto').element).toBe(outputScrollBefore)
      expect(wrapper.find('[data-testid="output-preview-loading-overlay"]').exists()).toBe(false)

      vi.advanceTimersByTime(160)
      await nextTick()
      expect(wrapper.find('[data-testid="output-preview-loading-overlay"]').exists()).toBe(true)

      await wrapper.setProps({ outputPreviewLoading: false })
      await nextTick()
      expect(wrapper.find('[data-testid="output-preview-loading-overlay"]').exists()).toBe(false)

      wrapper.unmount()
    } finally {
      vi.useRealTimers()
    }
  })
})
