import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { nextTick } from 'vue'
import { EditorSelection, EditorState } from '@codemirror/state'
import { EditorView } from '@codemirror/view'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { systemApi } from '@/api/system'
import { AppContextMenuHost } from '@/components/base/context-menu'
import ChapterEditor from '@/components/workbench/ChapterEditor.vue'
import {
  insertEditorPastedText,
  prepareEditorContextAtCoords,
} from '@/components/workbench/chapterEditorActions'
import { clearChapterEditorCache } from '@/components/workbench/chapterEditorEngine'
import SourcePreview from '@/components/workbench/SourcePreview.vue'
import { useNoticeStore } from '@/stores/useNoticeStore'
import type { ChapterEntry, SourceWindowViewState } from '@/types/workbench'

const headedChapter: ChapterEntry = {
  id: 'ch-1',
  kind: 'heading',
  level: 3,
  title: '第一章 开端',
  hasTitleLine: true,
  runes: 32,
  lines: 3,
  bytes: 96,
  contentSha256: 'sha-ch-1',
  confidence: 1,
  updatedAt: '2026-12-14T00:00:00Z',
}

const unheadedChapter: ChapterEntry = {
  id: 'ch-front',
  kind: 'front_matter',
  level: 3,
  title: '前言',
  hasTitleLine: false,
  runes: 16,
  lines: 2,
  bytes: 48,
  contentSha256: 'sha-ch-front',
  confidence: 1,
  updatedAt: '2026-12-14T00:00:00Z',
}

const emptySourceWindow: SourceWindowViewState = {
  lines: [],
  startLine: 0,
  truncated: false,
  loading: false,
  highlightLine: null,
}

let menuHost: VueWrapper | null = null

beforeEach(() => {
  menuHost = mount(AppContextMenuHost, { attachTo: document.body })
})

afterEach(() => {
  menuHost?.unmount()
  menuHost = null
  clearChapterEditorCache()
  useNoticeStore().dismiss()
  vi.restoreAllMocks()
})

describe('ChapterEditor custom context menu and edit-mode splitting', () => {
  it('replaces native menu synchronously, supports clipboard cut/copy/paste/undo/redo/selectAll, and opens split dialog in edit mode', async () => {
    const writeSpy = vi.spyOn(systemApi, 'writeClipboardText').mockResolvedValue(undefined)
    const readSpy = vi.spyOn(systemApi, 'readClipboardText').mockResolvedValue('粘贴段1\r\n粘贴段2')
    const splitAtLine = vi.fn().mockResolvedValue(true)

    const wrapper = mount(SourcePreview, {
      attachTo: document.body,
      props: {
        bookId: 'book-edit-ctx',
        chapter: headedChapter,
        sourceWindow: emptySourceWindow,
        previewMode: 'source',
        contentMode: 'edit',
        editor: {
          hasTitleLine: true,
          draftTitle: '第一章 开端',
          draftBody: '开头正文\n第100章 新起点\n后续内容',
          status: 'idle',
          loading: false,
          oversize: false,
          error: '',
        },
        splitAtLine,
      },
    })
    await flushPromises()
    await nextTick()

    const editorBody = wrapper.get('[data-testid="chapter-editor-body"]').element as HTMLElement

    const openContextMenu = async () => {
      const ev = new MouseEvent('contextmenu', {
        bubbles: true,
        cancelable: true,
        clientX: 120,
        clientY: 160,
      })
      editorBody.dispatchEvent(ev)
      expect(ev.defaultPrevented).toBe(true)
      await flushPromises()
      await nextTick()
      const menu = document.body.querySelector('[data-testid="chapter-editor-context-menu"]')
      expect(menu).not.toBeNull()
      return menu as HTMLElement
    }

    // Initially no selection and no undo history: cut/copy/undo/redo disabled; split/paste/selectAll enabled.
    let menu = await openContextMenu()
    expect(
      menu.querySelector('[data-testid="editor-context-cut-btn"]')?.hasAttribute('data-disabled'),
    ).toBe(true)
    expect(
      menu.querySelector('[data-testid="editor-context-copy-btn"]')?.hasAttribute('data-disabled'),
    ).toBe(true)
    expect(
      menu.querySelector('[data-testid="editor-context-undo-btn"]')?.hasAttribute('data-disabled'),
    ).toBe(true)
    expect(
      menu.querySelector('[data-testid="editor-context-split-btn"]')?.hasAttribute('data-disabled'),
    ).toBe(false)

    // Select All enables Copy and Cut.
    ;(menu.querySelector('[data-testid="editor-context-select-all-btn"]') as HTMLElement).click()
    await flushPromises()

    menu = await openContextMenu()
    expect(
      menu.querySelector('[data-testid="editor-context-copy-btn"]')?.hasAttribute('data-disabled'),
    ).toBe(false)
    ;(menu.querySelector('[data-testid="editor-context-copy-btn"]') as HTMLElement).click()
    await flushPromises()
    expect(writeSpy).toHaveBeenCalledWith('开头正文\n第100章 新起点\n后续内容')

    // When clipboard write fails during Cut, text must NOT be deleted and a warning notice is emitted.
    writeSpy.mockRejectedValueOnce(new Error('denied'))
    menu = await openContextMenu()
    ;(menu.querySelector('[data-testid="editor-context-cut-btn"]') as HTMLElement).click()
    await flushPromises()
    expect(wrapper.emitted('update:draftBody')).toBeUndefined()
    expect(useNoticeStore().notices.some((n) => n.tone === 'warn')).toBe(true)

    // When clipboard write succeeds during Cut, selected content is removed and undoable.
    menu = await openContextMenu()
    ;(menu.querySelector('[data-testid="editor-context-cut-btn"]') as HTMLElement).click()
    await flushPromises()
    expect(wrapper.emitted('update:draftBody')?.at(-1)).toEqual([''])

    // Paste normalizes Windows CRLF line endings into LF.
    menu = await openContextMenu()
    ;(menu.querySelector('[data-testid="editor-context-paste-btn"]') as HTMLElement).click()
    await flushPromises()
    expect(readSpy).toHaveBeenCalledOnce()
    expect(wrapper.emitted('update:draftBody')?.at(-1)).toEqual(['粘贴段1\n粘贴段2'])

    // Undo and Redo work cleanly through CodeMirror history.
    menu = await openContextMenu()
    expect(
      menu.querySelector('[data-testid="editor-context-undo-btn"]')?.hasAttribute('data-disabled'),
    ).toBe(false)
    ;(menu.querySelector('[data-testid="editor-context-undo-btn"]') as HTMLElement).click()
    await flushPromises()
    expect(wrapper.emitted('update:draftBody')?.at(-1)).toEqual([''])

    menu = await openContextMenu()
    expect(
      menu.querySelector('[data-testid="editor-context-redo-btn"]')?.hasAttribute('data-disabled'),
    ).toBe(false)
    ;(menu.querySelector('[data-testid="editor-context-redo-btn"]') as HTMLElement).click()
    await flushPromises()
    expect(wrapper.emitted('update:draftBody')?.at(-1)).toEqual(['粘贴段1\n粘贴段2'])

    // Split Here opens ChapterBreakDialog and submits splitAtLine cleanly.
    menu = await openContextMenu()
    ;(menu.querySelector('[data-testid="editor-context-split-btn"]') as HTMLElement).click()
    await flushPromises()
    await nextTick()
    expect(document.body.querySelector('[data-testid="chapter-break-dialog"]')).not.toBeNull()
    ;(
      document.body.querySelector('[data-testid="chapter-break-confirm-btn"]') as HTMLElement
    ).click()
    await flushPromises()
    expect(splitAtLine).toHaveBeenCalledOnce()

    wrapper.unmount()
  })

  it('enforces unheaded first-line, empty-body, and busy guards on both context menu and bottom split button', async () => {
    const wrapper = mount(ChapterEditor, {
      attachTo: document.body,
      props: {
        bookId: 'book-guards',
        chapter: unheadedChapter,
        hasTitleLine: false,
        title: '前言',
        body: '第一行\n第二行标题',
        status: 'idle',
        loading: false,
        oversize: false,
        error: '',
      },
    })
    await flushPromises()
    await nextTick()

    // Unheaded chapter starts with cursor on line 0 -> bottom split button disabled.
    const splitBtn = wrapper.get('[data-testid="chapter-editor-split-btn"]')
    expect(splitBtn.attributes('disabled')).toBeDefined()

    // Right-clicking at line 0 also disables the split menu item.
    const editorBody = wrapper.get('[data-testid="chapter-editor-body"]').element as HTMLElement
    editorBody.dispatchEvent(
      new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: 0, clientY: 0 }),
    )
    await flushPromises()
    expect(
      document.body
        .querySelector('[data-testid="editor-context-split-btn"]')
        ?.hasAttribute('data-disabled'),
    ).toBe(true)

    // Switch to a headed chapter with non-empty body -> bottom split button enabled and emits request-split.
    await wrapper.setProps({
      chapter: headedChapter,
      hasTitleLine: true,
      title: '第一章 开端',
      body: '第100章 补齐标题\n正文段落',
    })
    await flushPromises()
    await nextTick()
    expect(splitBtn.attributes('disabled')).toBeUndefined()
    await splitBtn.trigger('click')
    expect(wrapper.emitted('request-split')?.[0]).toEqual([{ line: 0, text: '第100章 补齐标题' }])

    // Busy or empty body disables bottom split button.
    await wrapper.setProps({ busy: true })
    await nextTick()
    expect(splitBtn.attributes('disabled')).toBeDefined()

    await wrapper.setProps({ busy: false, body: '' })
    await nextTick()
    expect(splitBtn.attributes('disabled')).toBeDefined()

    wrapper.unmount()
  })

  it('preserves existing selection on inside right-click, moves caret on outside right-click, and normalizes pasted CRLF', () => {
    const host = document.createElement('div')
    const view = new EditorView({
      state: EditorState.create({
        doc: 'alpha beta\ngamma delta',
        selection: EditorSelection.range(0, 5),
      }),
      parent: host,
    })

    try {
      // Clicking inside [0, 5] keeps selection intact.
      const posSpy = vi.spyOn(view, 'posAtCoords').mockReturnValue(3)
      const inside = prepareEditorContextAtCoords(view, 50, 20)
      expect(inside.hasSelection).toBe(true)
      expect(inside.line).toBe(0)
      expect(view.state.selection.main.from).toBe(0)
      expect(view.state.selection.main.to).toBe(5)

      // Clicking outside selection moves caret to clicked line (line 1 = "gamma delta").
      posSpy.mockReturnValue(14)
      const outside = prepareEditorContextAtCoords(view, 50, 48)
      expect(outside.hasSelection).toBe(false)
      expect(outside.line).toBe(1)
      expect(outside.lineText).toBe('gamma delta')
      expect(view.state.selection.main.head).toBe(14)

      // Empty paste is a safe no-op; CRLF paste normalizes cleanly to LF.
      expect(insertEditorPastedText(view, '')).toBe(false)
      expect(insertEditorPastedText(view, 'X\r\nY')).toBe(true)
      expect(view.state.doc.toString()).toBe('alpha beta\ngamX\nYma delta')
    } finally {
      view.destroy()
    }
  })

  it('closes menu cleanly on chapter switch and ignores late async paste after unmount', async () => {
    let resolvePaste!: (text: string) => void
    vi.spyOn(systemApi, 'readClipboardText').mockImplementationOnce(
      () =>
        new Promise<string>((resolve) => {
          resolvePaste = resolve
        }),
    )

    const wrapper = mount(ChapterEditor, {
      attachTo: document.body,
      props: {
        bookId: 'book-race',
        chapter: headedChapter,
        hasTitleLine: true,
        title: '第一章 开端',
        body: '第一行内容',
        status: 'idle',
        loading: false,
        oversize: false,
        error: '',
      },
    })
    await flushPromises()
    await nextTick()

    const editorBody = wrapper.get('[data-testid="chapter-editor-body"]').element as HTMLElement
    editorBody.dispatchEvent(
      new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: 80, clientY: 80 }),
    )
    await flushPromises()
    expect(
      document.body.querySelector('[data-testid="chapter-editor-context-menu"]'),
    ).not.toBeNull()

    // Switching chapter programmatically closes the controlled AppContextMenu root too.
    await wrapper.setProps({
      chapter: { ...headedChapter, id: 'ch-2', title: '第二章' },
      title: '第二章',
      body: '第二章内容',
    })
    await flushPromises()
    expect(document.body.querySelector('[data-testid="chapter-editor-context-menu"]')).toBeNull()

    // Start async paste then unmount before clipboard resolves -> must be a safe no-op.
    editorBody.dispatchEvent(
      new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: 80, clientY: 80 }),
    )
    await flushPromises()
    ;(
      document.body.querySelector('[data-testid="editor-context-paste-btn"]') as HTMLElement
    ).click()
    wrapper.unmount()
    resolvePaste('late text')
    await flushPromises()
    expect(wrapper.emitted('update:body')).toBeUndefined()
  })
})
