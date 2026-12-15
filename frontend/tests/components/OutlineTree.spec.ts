import { nextTick } from 'vue'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vite-plus/test'
import { AppContextMenuHost } from '@/components/base/context-menu'
import OutlineTree from '@/components/workbench/OutlineTree.vue'
import { OUTLINE_SELECT_ATTR } from '@/components/workbench/outlineFocus'
import type {
  ChapterEntry,
  Diagnostic,
  OutlineRevealRequest,
  TrashedChapter,
} from '@/types/workbench'

function makeChapter(index: number): ChapterEntry {
  return {
    id: `ch-${index}`,
    kind: 'heading',
    level: 3,
    title: `Chapter ${index}`,
    hasTitleLine: true,
    runes: 200,
    lines: 8,
    bytes: 512,
    contentSha256: `sha-${index}`,
    confidence: 1,
    updatedAt: '2026-11-30T00:00:00Z',
  }
}

const sampleChapters: readonly ChapterEntry[] = [
  makeChapter(1),
  makeChapter(2),
  makeChapter(3),
  makeChapter(4),
]

interface OutlineTreeMountProps {
  chapters?: readonly ChapterEntry[]
  trashedChapters?: readonly TrashedChapter[]
  diagnostics?: readonly Diagnostic[]
  selectedChapterId?: string | null
  selectedChapterIds?: readonly string[]
  revealRequest?: OutlineRevealRequest | null
  batchSelectMode?: boolean
  deleteChapters?: (chapterIds: string[]) => Promise<boolean> | void
  revertChapter?: (chapterId: string) => Promise<boolean> | void
  restoreChapters?: (chapterIds: string[]) => Promise<boolean> | void
  emptyTrash?: () => Promise<boolean> | void
}

describe('OutlineTree virtualization, right-click delete, trash, and keyboard interactions', () => {
  const mountedWrappers: Array<VueWrapper<InstanceType<typeof OutlineTree>>> = []
  let menuHost: VueWrapper | null = null

  const mountTree = async (overrides: OutlineTreeMountProps = {}) => {
    vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(320)
    vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(400)

    if (!menuHost) {
      menuHost = mount(AppContextMenuHost, { attachTo: document.body })
    }

    const wrapper = mount(OutlineTree, {
      attachTo: document.body,
      props: {
        chapters: sampleChapters,
        trashedChapters: [],
        diagnostics: [],
        selectedChapterId: 'ch-1',
        selectedChapterIds: ['ch-1'],
        ...overrides,
      },
    })
    mountedWrappers.push(wrapper)
    await nextTick()
    await nextTick()
    return wrapper
  }

  afterEach(() => {
    while (mountedWrappers.length > 0) {
      mountedWrappers.pop()?.unmount()
    }
    menuHost?.unmount()
    menuHost = null
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('isolates virtualized absolute positioning on <li> shells from relative row layout', async () => {
    const wrapper = await mountTree()

    const list = wrapper.find('ul[role="list"]')
    expect(list.exists()).toBe(true)
    expect(list.attributes('style')).toContain('height: 152px')

    const items = list.findAll(':scope > li')
    expect(items).toHaveLength(4)

    for (const [idx, item] of items.entries()) {
      expect(item.classes()).toContain('absolute')
      expect(item.attributes('style')).toContain(`translateY(${idx * 38}px)`)

      const row = item.find(`[data-testid="outline-row-ch-${idx + 1}"]`)
      expect(row.exists()).toBe(true)
      expect(row.classes()).toContain('relative')
      expect(row.classes()).not.toContain('absolute')
    }
  })

  it('navigates with Arrow/Home/End keys and extends selection with Shift+Arrow', async () => {
    const wrapper = await mountTree()

    const region = wrapper.find('[role="region"]')
    await region.trigger('keydown', { key: 'ArrowDown' })
    await nextTick()
    expect(wrapper.emitted('select')).toEqual([['ch-2']])
    expect(document.activeElement?.getAttribute(OUTLINE_SELECT_ATTR)).toBe('ch-2')

    const secondBtn = wrapper.find(`[${OUTLINE_SELECT_ATTR}="ch-2"]`)
    await secondBtn.trigger('keydown', { key: 'ArrowDown', shiftKey: true })
    await nextTick()
    expect(wrapper.emitted('range-select')).toEqual([['ch-3']])
    expect(document.activeElement?.getAttribute(OUTLINE_SELECT_ATTR)).toBe('ch-3')

    await wrapper.find(`[${OUTLINE_SELECT_ATTR}="ch-3"]`).trigger('keydown', { key: 'End' })
    await nextTick()
    await wrapper.find(`[${OUTLINE_SELECT_ATTR}="ch-4"]`).trigger('keydown', { key: 'Home' })
    await nextTick()
    expect(wrapper.emitted('select')).toEqual([['ch-2'], ['ch-4'], ['ch-1']])
  })

  it('toggles multi-select with Space and preserves checks during batch navigation', async () => {
    const wrapper = await mountTree({ batchSelectMode: false })

    const secondBtn = wrapper.find<HTMLButtonElement>(`[${OUTLINE_SELECT_ATTR}="ch-2"]`)
    secondBtn.element.focus()
    await secondBtn.trigger('keydown', { key: ' ' })
    await secondBtn.trigger('keydown', { key: ' ', repeat: true })
    await secondBtn.trigger('keydown', { key: ' ', shiftKey: true })
    expect(wrapper.emitted('toggle-multi')).toEqual([['ch-2']])

    await wrapper.setProps({ batchSelectMode: true, selectedChapterIds: ['ch-1', 'ch-2'] })
    await secondBtn.trigger('keydown', { key: 'ArrowDown' })
    await nextTick()
    expect(wrapper.emitted('select')).toBeUndefined()
    expect(document.activeElement?.getAttribute(OUTLINE_SELECT_ATTR)).toBe('ch-3')
  })

  it('deletes single chapter immediately, confirms batch delete, enforces last-chapter guard, and clears multi-select on Escape', async () => {
    const deleteChapters = vi.fn(async () => true)
    const wrapper = await mountTree({ batchSelectMode: false, deleteChapters })
    const secondBtn = wrapper.find(`[${OUTLINE_SELECT_ATTR}="ch-2"]`)

    // Shift+Delete is ignored; plain Delete triggers immediate single-chapter delete.
    await secondBtn.trigger('keydown', { key: 'Delete', shiftKey: true })
    expect(deleteChapters).not.toHaveBeenCalled()
    await secondBtn.trigger('keydown', { key: 'Delete' })
    expect(deleteChapters).toHaveBeenNthCalledWith(1, ['ch-2'])

    // Multi-selection Delete opens destructive ConfirmDialog before calling deleteChapters.
    await wrapper.setProps({ selectedChapterIds: ['ch-1', 'ch-2', 'ch-3'] })
    await secondBtn.trigger('keydown', { key: 'Backspace' })
    await flushPromises()
    expect(deleteChapters).toHaveBeenCalledTimes(1)
    const confirmBtn = document.body.querySelector<HTMLButtonElement>(
      '[data-testid="outline-delete-batch-confirm-btn"]',
    )
    expect(confirmBtn).not.toBeNull()
    confirmBtn!.click()
    await flushPromises()
    expect(deleteChapters).toHaveBeenNthCalledWith(2, ['ch-1', 'ch-2', 'ch-3'])

    // Escape clears multi-selection.
    await secondBtn.trigger('keydown', { key: 'Escape' })
    expect(wrapper.emitted('clear-multi')).toHaveLength(1)

    // Last-chapter guard: selecting ALL chapters disables batch delete, renders inline hint, & ignores Delete key.
    await wrapper.setProps({ selectedChapterIds: ['ch-1', 'ch-2', 'ch-3', 'ch-4'] })
    await nextTick()
    const batchDeleteBtn = wrapper.find<HTMLButtonElement>(
      '[data-testid="outline-delete-selected-btn"]',
    )
    expect(batchDeleteBtn.element.disabled).toBe(true)
    expect(wrapper.find('[data-testid="outline-delete-last-hint"]').exists()).toBe(true)
    await secondBtn.trigger('keydown', { key: 'Delete' })
    await flushPromises()
    expect(deleteChapters).toHaveBeenCalledTimes(2)
  })

  it('opens right-click context menu for single and multi-selected chapters and manages trash dialog', async () => {
    const deleteChapters = vi.fn(async () => true)
    const restoreChapters = vi.fn(async () => true)
    const emptyTrash = vi.fn(async () => true)
    const trashed: TrashedChapter[] = [
      {
        ...makeChapter(9),
        deletedAt: new Date(Date.now() - 60_000).toISOString(),
        originalIndex: 1,
      },
    ]
    const wrapper = await mountTree({
      trashedChapters: trashed,
      deleteChapters,
      restoreChapters,
      emptyTrash,
    })

    // Right-click a single row -> context menu shows Rename, Attach Prev/Next, and Delete Chapter.
    await wrapper
      .find('[data-testid="outline-row-ch-2"]')
      .trigger('contextmenu', { clientX: 80, clientY: 120 })
    await flushPromises()
    const menu = document.body.querySelector('[data-testid="outline-context-menu"]')
    expect(menu).not.toBeNull()
    const deleteItem = menu!.querySelector<HTMLElement>('[data-testid="outline-ctx-delete"]')
    expect(deleteItem).not.toBeNull()
    deleteItem!.click()
    await flushPromises()
    expect(deleteChapters).toHaveBeenCalledWith(['ch-2'])

    // Right-click while multi-selected -> context menu switches to multi-select actions.
    await wrapper.setProps({ selectedChapterIds: ['ch-1', 'ch-2'] })
    await wrapper
      .find('[data-testid="outline-row-ch-2"]')
      .trigger('contextmenu', { clientX: 80, clientY: 120 })
    await flushPromises()
    const multiMenu = document.body.querySelector('[data-testid="outline-context-menu"]')
    expect(multiMenu?.querySelector('[data-testid="outline-ctx-merge"]')).not.toBeNull()
    expect(multiMenu?.querySelector('[data-testid="outline-ctx-delete-multi"]')).not.toBeNull()
    multiMenu!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await flushPromises()

    // Book-local Trash dialog shows count badge, restores chapter, and confirms Empty Trash.
    expect(wrapper.find('[data-testid="outline-trash-count"]').text()).toBe('1')
    await wrapper.find('[data-testid="outline-trash-btn"]').trigger('click')
    await flushPromises()
    expect(document.body.querySelector('[data-testid="outline-trash-dialog"]')).not.toBeNull()
    document.body.querySelector<HTMLButtonElement>('[data-testid="trash-restore-ch-9"]')!.click()
    await flushPromises()
    expect(restoreChapters).toHaveBeenCalledWith(['ch-9'])

    document.body.querySelector<HTMLButtonElement>('[data-testid="trash-empty-btn"]')!.click()
    await flushPromises()
    document.body
      .querySelector<HTMLButtonElement>('[data-testid="trash-empty-confirm-btn"]')!
      .click()
    await flushPromises()
    expect(emptyTrash).toHaveBeenCalledTimes(1)
  })

  it('jumps between diagnostics with j/k and guards F2 inline rename against IME composition Enter', async () => {
    const diagnostics: Diagnostic[] = [
      { code: 'outline.short', severity: 'warning', nodeId: 'ch-2', line: 0 },
      { code: 'outline.duplicate', severity: 'error', nodeId: 'ch-4', line: 0 },
    ]
    const wrapper = await mountTree({ diagnostics })

    const firstBtn = wrapper.find(`[${OUTLINE_SELECT_ATTR}="ch-1"]`)
    await firstBtn.trigger('keydown', { key: 'j' })
    await nextTick()
    expect(wrapper.emitted('select')?.[0]).toEqual(['ch-2'])

    await wrapper.find(`[${OUTLINE_SELECT_ATTR}="ch-2"]`).trigger('keydown', { key: 'k' })
    await nextTick()
    expect(wrapper.emitted('select')?.[1]).toEqual(['ch-4'])

    await firstBtn.trigger('keydown', { key: 'F2', shiftKey: true })
    await nextTick()
    expect(wrapper.find('input[type="text"]').exists()).toBe(false)

    await firstBtn.trigger('keydown', { key: 'F2' })
    await nextTick()
    const input = wrapper.find('input[type="text"]')
    expect(input.exists()).toBe(true)
    await input.setValue('Renamed Chapter 1')

    await input.trigger('keydown', { key: 'Enter', isComposing: true })
    await nextTick()
    expect(wrapper.emitted('edit-chapter')).toBeUndefined()

    await input.trigger('keydown', { key: 'Enter', isComposing: false })
    await nextTick()
    await nextTick()
    expect(wrapper.emitted('edit-chapter')).toEqual([['ch-1', 'Renamed Chapter 1', null]])
    expect(document.activeElement?.getAttribute(OUTLINE_SELECT_ATTR)).toBe('ch-1')
  })

  it('hides inline F2 shortcut text in header and offers diff/revert actions on edited chapters', async () => {
    const revertChapter = vi.fn(async () => true)
    const chapters: ChapterEntry[] = [{ ...makeChapter(1), edited: true }, makeChapter(2)]
    const wrapper = await mountTree({ chapters, revertChapter })

    expect(wrapper.text()).not.toContain('F2')

    // Unedited row context menu hides view-diff and revert.
    await wrapper
      .find('[data-testid="outline-row-ch-2"]')
      .trigger('contextmenu', { clientX: 80, clientY: 120 })
    await flushPromises()
    let menu = document.body.querySelector('[data-testid="outline-context-menu"]')
    expect(menu?.querySelector('[data-testid="outline-ctx-view-diff"]')).toBeNull()
    expect(menu?.querySelector('[data-testid="outline-ctx-revert"]')).toBeNull()
    menu!.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }))
    await flushPromises()

    // Edited row context menu offers view-diff and confirmed revert.
    await wrapper
      .find('[data-testid="outline-row-ch-1"]')
      .trigger('contextmenu', { clientX: 80, clientY: 80 })
    await flushPromises()
    menu = document.body.querySelector('[data-testid="outline-context-menu"]')
    const viewDiffItem = menu!.querySelector<HTMLElement>('[data-testid="outline-ctx-view-diff"]')
    expect(viewDiffItem).not.toBeNull()
    viewDiffItem!.click()
    await flushPromises()
    expect(wrapper.emitted('view-diff')).toEqual([['ch-1']])

    await wrapper
      .find('[data-testid="outline-row-ch-1"]')
      .trigger('contextmenu', { clientX: 80, clientY: 80 })
    await flushPromises()
    menu = document.body.querySelector('[data-testid="outline-context-menu"]')
    menu!.querySelector<HTMLElement>('[data-testid="outline-ctx-revert"]')!.click()
    await flushPromises()

    const confirmBtn = document.body.querySelector<HTMLButtonElement>(
      '[data-testid="outline-revert-confirm-btn"]',
    )
    expect(confirmBtn).not.toBeNull()
    confirmBtn!.click()
    await flushPromises()
    expect(revertChapter).toHaveBeenCalledWith('ch-1')
  })

  it('never leaks raw chapter UUIDs for untitled front_matter in context menu, revert dialog, trash, or search', async () => {
    const rawId = '01a22cc5-d85e-7306-9339-c158538c4570'
    const trashedRawId = '01a22cc5-d85e-7306-9339-ffffffffffff'
    const frontChapter: ChapterEntry = {
      ...makeChapter(1),
      id: rawId,
      kind: 'front_matter',
      title: '',
      hasTitleLine: false,
      edited: true,
    }
    const trashedFront: TrashedChapter = {
      ...makeChapter(2),
      id: trashedRawId,
      kind: 'full_text',
      title: '',
      hasTitleLine: false,
      deletedAt: new Date(Date.now() - 30_000).toISOString(),
      originalIndex: 0,
    }
    const wrapper = await mountTree({
      chapters: [frontChapter, makeChapter(3)],
      trashedChapters: [trashedFront],
      selectedChapterId: rawId,
      selectedChapterIds: [rawId],
    })

    // Right-click menu header and revert confirm dialog display localized "前言", never the raw UUID.
    await wrapper
      .find(`[data-testid="outline-row-${rawId}"]`)
      .trigger('contextmenu', { clientX: 80, clientY: 80 })
    await flushPromises()
    const menu = document.body.querySelector('[data-testid="outline-context-menu"]')
    expect(menu?.textContent).not.toContain(rawId)
    expect(menu?.textContent).toContain('前言')

    menu!.querySelector<HTMLElement>('[data-testid="outline-ctx-revert"]')!.click()
    await flushPromises()
    const dialog = document.body.querySelector('[role="alertdialog"]')
    expect(dialog?.textContent).not.toContain(rawId)
    expect(dialog?.textContent).toContain('前言')
    document.body
      .querySelector<HTMLButtonElement>('[data-testid="outline-revert-confirm-btn"]')!
      .click()
    await flushPromises()

    // Trash dialog displays localized "全文", never the raw UUID.
    await wrapper.find('[data-testid="outline-trash-btn"]').trigger('click')
    await flushPromises()
    const trashDialog = document.body.querySelector('[data-testid="outline-trash-dialog"]')
    expect(trashDialog?.textContent).not.toContain(trashedRawId)
    expect(trashDialog?.textContent).toContain('全文')
  })

  it('locks batch delete and empty trash dialogs during async mutations and keeps them open on failure', async () => {
    let resolveDelete!: (ok: boolean) => void
    const confirmDeleteChapters = vi.fn(
      () =>
        new Promise<boolean>((resolve) => {
          resolveDelete = resolve
        }),
    )
    let resolveEmpty!: (ok: boolean) => void
    const confirmEmptyTrash = vi.fn(
      () =>
        new Promise<boolean>((resolve) => {
          resolveEmpty = resolve
        }),
    )
    const trashed: TrashedChapter[] = [
      {
        ...makeChapter(9),
        deletedAt: new Date(Date.now() - 60_000).toISOString(),
        originalIndex: 1,
      },
    ]
    const wrapper = await mountTree({
      selectedChapterIds: ['ch-1', 'ch-2'],
      trashedChapters: trashed,
      deleteChapters: confirmDeleteChapters,
      emptyTrash: confirmEmptyTrash,
    })

    await wrapper.find('[data-testid="outline-delete-selected-btn"]').trigger('click')
    await flushPromises()
    const deleteConfirmBtn = document.body.querySelector<HTMLButtonElement>(
      '[data-testid="outline-delete-batch-confirm-btn"]',
    )!
    deleteConfirmBtn.click()
    await nextTick()
    expect(confirmDeleteChapters).toHaveBeenCalledWith(['ch-1', 'ch-2'])
    expect(deleteConfirmBtn.disabled).toBe(true)

    resolveDelete(false)
    await flushPromises()
    expect(
      document.body.querySelector('[data-testid="outline-delete-batch-confirm-btn"]'),
    ).not.toBeNull()

    deleteConfirmBtn.click()
    await nextTick()
    resolveDelete(true)
    await flushPromises()
    expect(
      document.body.querySelector('[data-testid="outline-delete-batch-confirm-btn"]'),
    ).toBeNull()

    // Empty trash inner confirm dialog stays locked during async work and stays open on failure.
    await wrapper.find('[data-testid="outline-trash-btn"]').trigger('click')
    await flushPromises()
    document.body.querySelector<HTMLButtonElement>('[data-testid="trash-empty-btn"]')!.click()
    await flushPromises()
    const emptyConfirmBtn = document.body.querySelector<HTMLButtonElement>(
      '[data-testid="trash-empty-confirm-btn"]',
    )!
    emptyConfirmBtn.click()
    await nextTick()
    expect(confirmEmptyTrash).toHaveBeenCalledTimes(1)
    expect(emptyConfirmBtn.disabled).toBe(true)

    resolveEmpty(false)
    await flushPromises()
    expect(document.body.querySelector('[data-testid="trash-empty-confirm-btn"]')).not.toBeNull()

    emptyConfirmBtn.click()
    await nextTick()
    resolveEmpty(true)
    await flushPromises()
    expect(document.body.querySelector('[data-testid="trash-empty-confirm-btn"]')).toBeNull()
  })

  it('auto-scrolls virtualized outline on external reveal requests, repeats same-chapter reveal, clears blocking search, and keeps external focus', async () => {
    const longChapters = Array.from({ length: 200 }, (_, idx) => makeChapter(idx + 1))
    const externalButton = document.createElement('button')
    externalButton.type = 'button'
    document.body.appendChild(externalButton)
    externalButton.focus()

    const wrapper = await mountTree({
      chapters: longChapters,
      selectedChapterId: 'ch-1',
      selectedChapterIds: ['ch-1'],
      revealRequest: null,
    })

    const region = wrapper.find<HTMLElement>('[role="region"]').element
    vi.spyOn(region, 'scrollHeight', 'get').mockImplementation(() => {
      const listEl = region.querySelector<HTMLElement>('ul[role="list"]')
      const rawHeight = listEl ? Number.parseInt(listEl.style.height, 10) : 0
      return Number.isFinite(rawHeight) && rawHeight > 0 ? rawHeight : 0
    })
    const scrollOffsets: number[] = []
    vi.spyOn(region, 'scrollTo').mockImplementation((arg: ScrollToOptions | number, y?: number) => {
      const top = typeof arg === 'number' ? (y ?? 0) : (arg.top ?? 0)
      scrollOffsets.push(top)
      region.scrollTop = top
    })
    expect(region.scrollTop).toBe(0)

    // Explicit jump to distant chapter ch-150 centers it in view without stealing focus.
    await wrapper.setProps({
      selectedChapterId: 'ch-150',
      selectedChapterIds: ['ch-150'],
      revealRequest: { seq: 1, chapterId: 'ch-150', align: 'center', clearSearch: true },
    })
    await flushPromises()
    const firstScrollTop = scrollOffsets.at(-1) ?? 0
    expect(firstScrollTop).toBeGreaterThan(4000)
    expect(document.activeElement).toBe(externalButton)

    // User manually scrolls away, then clicks diagnostic for same ch-150 again (new seq) -> scrolls back.
    region.scrollTop = 0
    const countBeforeRepeat = scrollOffsets.length
    await wrapper.setProps({
      revealRequest: { seq: 2, chapterId: 'ch-150', align: 'center', clearSearch: true },
    })
    await flushPromises()
    expect(scrollOffsets.length).toBeGreaterThan(countBeforeRepeat)
    expect(scrollOffsets.at(-1) ?? 0).toBeGreaterThan(4000)

    // Search filter hides ch-180; explicit reveal with clearSearch clears the search input and scrolls to ch-180.
    const searchInput = wrapper.find<HTMLInputElement>('[data-testid="outline-search-input"]')
    await searchInput.setValue('Chapter 10')
    await nextTick()
    expect(searchInput.element.value).toBe('Chapter 10')

    await wrapper.setProps({
      selectedChapterId: 'ch-180',
      selectedChapterIds: ['ch-180'],
      revealRequest: { seq: 3, chapterId: 'ch-180', align: 'center', clearSearch: true },
    })
    await flushPromises()
    expect(searchInput.element.value).toBe('')
    expect(scrollOffsets.at(-1) ?? 0).toBeGreaterThan(firstScrollTop)

    externalButton.remove()
  })
})
