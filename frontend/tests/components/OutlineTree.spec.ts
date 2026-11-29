import { nextTick } from 'vue'
import { mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vite-plus/test'
import OutlineTree from '@/components/workbench/OutlineTree.vue'
import { OUTLINE_SELECT_ATTR } from '@/components/workbench/outlineFocus'
import type { Diagnostic, Dispositions, OutlineNode } from '@/types/workbench'

function makeNode(index: number): OutlineNode {
  const startLine = index * 10
  return {
    id: `ch-${index}`,
    kind: 'heading',
    level: 1,
    title: { raw: `Chapter ${index}`, display: `Chapter ${index}`, line: startLine },
    range: { startLine, endLine: startLine + 8, start: index * 200, end: (index + 1) * 200 },
    runes: 200,
    confidence: 1,
    disposition: 'include',
  }
}

const sampleNodes: readonly OutlineNode[] = [makeNode(1), makeNode(2), makeNode(3), makeNode(4)]

interface OutlineTreeMountProps {
  nodes?: readonly OutlineNode[]
  edits?: Dispositions
  diagnostics?: readonly Diagnostic[]
  selectedNodeId?: string | null
  selectedNodeIds?: readonly string[]
  batchSelectMode?: boolean
}

describe('OutlineTree virtualization & keyboard interactions', () => {
  const mountedWrappers: Array<VueWrapper<InstanceType<typeof OutlineTree>>> = []

  const mountTree = async (overrides: OutlineTreeMountProps = {}) => {
    vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(320)
    vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(400)

    const wrapper = mount(OutlineTree, {
      attachTo: document.body,
      props: {
        nodes: sampleNodes,
        edits: {},
        diagnostics: [],
        selectedNodeId: 'ch-1',
        selectedNodeIds: ['ch-1'],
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
      const classes = item.classes()
      expect(classes).toContain('absolute')
      expect(classes).not.toContain('relative')
      expect(classes).not.toContain('static')
      expect(item.attributes('style')).toContain(`translateY(${idx * 38}px)`)

      const row = item.find(`[data-testid="outline-row-ch-${idx + 1}"]`)
      expect(row.exists()).toBe(true)
      expect(row.element.tagName).toBe('DIV')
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

  it('toggles multi-select with Space on focused row buttons and preserves checks during batch navigation', async () => {
    const wrapper = await mountTree({ batchSelectMode: false })

    const secondBtn = wrapper.find<HTMLButtonElement>(`[${OUTLINE_SELECT_ATTR}="ch-2"]`)
    secondBtn.element.focus()
    await secondBtn.trigger('keydown', { key: ' ' })
    await secondBtn.trigger('keydown', { key: ' ', repeat: true })
    await secondBtn.trigger('keydown', { key: ' ', shiftKey: true })
    expect(wrapper.emitted('toggle-multi')).toEqual([['ch-2']])

    // In batchSelectMode, ArrowDown moves focus without wiping checked selections via `select`.
    await wrapper.setProps({ batchSelectMode: true, selectedNodeIds: ['ch-1', 'ch-2'] })
    await secondBtn.trigger('keydown', { key: 'ArrowDown' })
    await nextTick()
    expect(wrapper.emitted('select')).toBeUndefined()
    expect(document.activeElement?.getAttribute(OUTLINE_SELECT_ATTR)).toBe('ch-3')

    await wrapper.find(`[${OUTLINE_SELECT_ATTR}="ch-3"]`).trigger('keydown', { key: ' ' })
    expect(wrapper.emitted('toggle-multi')).toEqual([['ch-2'], ['ch-3']])
  })

  it('excludes single vs multi-selected rows properly on Delete/Backspace and clears multi-select on Escape', async () => {
    const wrapper = await mountTree({ batchSelectMode: false })

    const secondBtn = wrapper.find(`[${OUTLINE_SELECT_ATTR}="ch-2"]`)
    await secondBtn.trigger('keydown', { key: 'Escape' })
    expect(wrapper.emitted('clear-multi')).toBeUndefined()

    // Single selection: excludes the focused row button; Shift+Delete is ignored.
    await secondBtn.trigger('keydown', { key: 'Delete', shiftKey: true })
    expect(wrapper.emitted('set-dispositions')).toBeUndefined()
    await secondBtn.trigger('keydown', { key: 'Delete' })
    expect(wrapper.emitted('set-dispositions')?.[0]).toEqual([{ 'ch-2': 'exclude' }])

    // Ctrl/Shift multi-selection outside batchSelectMode: excludes all selected nodes.
    await wrapper.setProps({ selectedNodeIds: ['ch-1', 'ch-2', 'ch-3'] })
    await secondBtn.trigger('keydown', { key: 'Backspace' })
    expect(wrapper.emitted('set-dispositions')?.[1]).toEqual([
      { 'ch-1': 'exclude', 'ch-2': 'exclude', 'ch-3': 'exclude' },
    ])

    // Escape exits multi-selection (Shift+Escape ignored).
    await secondBtn.trigger('keydown', { key: 'Escape', shiftKey: true })
    expect(wrapper.emitted('clear-multi')).toBeUndefined()
    await secondBtn.trigger('keydown', { key: 'Escape' })
    expect(wrapper.emitted('clear-multi')).toHaveLength(1)

    // Batch mode with checked rows and no active selectedNodeId still excludes checked rows on Delete.
    await wrapper.setProps({
      batchSelectMode: true,
      selectedNodeId: null,
      selectedNodeIds: ['ch-1', 'ch-2'],
    })
    await wrapper.find('[role="region"]').trigger('keydown', { key: 'Delete' })
    expect(wrapper.emitted('set-dispositions')?.[2]).toEqual([
      {
        'ch-1': 'exclude',
        'ch-2': 'exclude',
      },
    ])

    // Batch mode with zero checked rows: Delete is a no-op; Escape clears batch mode even when filtered empty.
    await wrapper.setProps({ batchSelectMode: true, selectedNodeIds: [] })
    await secondBtn.trigger('keydown', { key: 'Delete' })
    expect(wrapper.emitted('set-dispositions')).toHaveLength(3)

    await wrapper.find('[data-testid="outline-search-input"]').setValue('non-existent-title')
    await nextTick()
    await wrapper.find('[role="region"]').trigger('keydown', { key: 'Escape' })
    expect(wrapper.emitted('clear-multi')).toHaveLength(2)
  })

  it('jumps between diagnostics with j/k and guards F2 inline rename against IME composition Enter', async () => {
    const diagnostics: Diagnostic[] = [
      { code: 'outline.short', severity: 'warning', nodeId: 'ch-2', line: 20 },
      { code: 'outline.duplicate', severity: 'error', nodeId: 'ch-4', line: 40 },
    ]
    const wrapper = await mountTree({ diagnostics })

    const firstBtn = wrapper.find(`[${OUTLINE_SELECT_ATTR}="ch-1"]`)
    await firstBtn.trigger('keydown', { key: 'j' })
    await nextTick()
    expect(wrapper.emitted('select')?.[0]).toEqual(['ch-2'])

    await wrapper.find(`[${OUTLINE_SELECT_ATTR}="ch-2"]`).trigger('keydown', { key: 'k' })
    await nextTick()
    expect(wrapper.emitted('select')?.[1]).toEqual(['ch-4'])

    // Shift+F2 does not open inline rename; plain F2 does.
    await firstBtn.trigger('keydown', { key: 'F2', shiftKey: true })
    await nextTick()
    expect(wrapper.find('input[type="text"]').exists()).toBe(false)

    await firstBtn.trigger('keydown', { key: 'F2' })
    await nextTick()
    const input = wrapper.find('input[type="text"]')
    expect(input.exists()).toBe(true)
    await input.setValue('Renamed Chapter 1')

    // IME composition Enter must not commit or close the editor.
    await input.trigger('keydown', { key: 'Enter', isComposing: true })
    await nextTick()
    expect(wrapper.emitted('edit-node')).toBeUndefined()
    expect(wrapper.find('input[type="text"]').exists()).toBe(true)

    // Confirmed Enter commits edit and restores focus to the row button.
    await input.trigger('keydown', { key: 'Enter', isComposing: false })
    await nextTick()
    await nextTick()
    expect(wrapper.emitted('edit-node')).toEqual([['ch-1', 'Renamed Chapter 1', null]])
    expect(document.activeElement?.getAttribute(OUTLINE_SELECT_ATTR)).toBe('ch-1')
  })
})
