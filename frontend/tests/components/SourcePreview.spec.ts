import { nextTick } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vite-plus/test'
import SourcePreview from '@/components/workbench/SourcePreview.vue'
import {
  estimateSourceLineHeight,
  getLineGutterWidthClass,
} from '@/components/workbench/lineGutter'
import type { ChapterEntry } from '@/types/workbench'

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
        lines: ['First body paragraph', 'Long wrapped paragraph line', 'Second wrapped paragraph'],
        startLine: 0,
        totalLines: 3,
        truncated: false,
        loading: false,
        previewMode: 'source',
        contentMode: 'reading',
        highlightLine: null,
      },
    })
    await nextTick()
    await nextTick()

    expect(wrapper.find('[data-testid="source-chapter-heading"]').text()).toBe('Chapter 1')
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
    const wrapper = mount(SourcePreview, {
      attachTo: document.body,
      props: {
        chapter: chapterOne,
        lines: ['First body line', 'Second body line', 'Hidden Heading'],
        startLine: 0,
        totalLines: 3,
        truncated: false,
        loading: false,
        previewMode: 'source',
        contentMode: 'reading',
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

    // For a headed chapter (hasTitleLine = true), body line 0 (1-based line 1) can be split.
    expect(wrapper.find('[data-testid="source-split-line-1"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="source-split-line-3"]').exists()).toBe(true)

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

    // For an unheaded chapter (hasTitleLine = false), line 0 (1-based line 1) cannot be split.
    await wrapper.setProps({
      chapter: chapterTwo,
      lines: ['Front line 1', 'Front line 2', 'Front line 3'],
      totalLines: 3,
    })
    await nextTick()
    expect(wrapper.find('[data-testid="source-chapter-heading"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="source-split-line-1"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="source-split-line-2"]').exists()).toBe(true)

    await wrapper.setProps({ previewMode: 'output' })
    await nextTick()
    expect(wrapper.find('[data-testid="output-file-preview"]').exists()).toBe(true)

    wrapper.unmount()
  })

  it('switches across Reading, Raw Text, and Edit modes, handles Cmd+S save, and displays oversize guard', async () => {
    stubViewport(520, 400)
    const wrapper = mount(SourcePreview, {
      attachTo: document.body,
      props: {
        chapter: chapterOne,
        lines: ['　　第一段正文内容。', '   ', '    第二段带半角空格。'],
        startLine: 0,
        totalLines: 3,
        truncated: false,
        loading: false,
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
        highlightLine: null,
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

    // Switch to Edit mode -> renders ChapterEditor with title input, textarea, and status bar.
    await wrapper.find('[data-testid="content-mode-edit"]').trigger('click')
    expect(wrapper.emitted('update:contentMode')?.[1]).toEqual(['edit'])

    await wrapper.setProps({ contentMode: 'edit' })
    await nextTick()
    expect(wrapper.find('[data-testid="chapter-editor"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="toolbar-editor-status"]').exists()).toBe(true)

    const titleInput = wrapper.find<HTMLInputElement>('[data-testid="chapter-editor-title"]')
    await titleInput.setValue('Edited Chapter 1')
    expect(wrapper.emitted('update:draftTitle')).toEqual([['Edited Chapter 1']])

    const bodyArea = wrapper.find<HTMLTextAreaElement>('[data-testid="chapter-editor-body"]')
    await bodyArea.setValue('Updated body text')
    expect(wrapper.emitted('update:draftBody')).toEqual([['Updated body text']])

    await bodyArea.trigger('keydown', { key: 's', metaKey: true })
    expect(wrapper.emitted('save-edit')).toHaveLength(1)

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
})
