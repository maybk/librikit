import { defineComponent, h, nextTick, ref } from 'vue'
import { mount } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'

interface MockSortableOptions {
  animation?: number
  disabled?: boolean
  handle?: string
  forceFallback?: boolean
  fallbackOnBody?: boolean
  fallbackTolerance?: number
  ghostClass?: string
  dragClass?: string
  fallbackClass?: string
  onStart?: () => void
  onEnd?: (evt: {
    from: HTMLElement
    item: HTMLElement
    oldIndex?: number
    newIndex?: number
  }) => void
}

const captured = {
  options: null as MockSortableOptions | null,
  optionSpy: vi.fn(),
}

vi.mock('vue-draggable-plus', () => ({
  useDraggable: (_target: unknown, opts: MockSortableOptions) => {
    captured.options = opts
    return {
      option: captured.optionSpy,
      destroy: vi.fn(),
      start: vi.fn(),
      pause: vi.fn(),
      resume: vi.fn(),
    }
  },
}))

import { useSortableList } from '@/composables/useSortableList'

describe('useSortableList', () => {
  let rafQueue: FrameRequestCallback[] = []
  let rafId = 1

  beforeEach(() => {
    captured.options = null
    captured.optionSpy.mockReset()
    rafQueue = []
    rafId = 1
    vi.stubGlobal('requestAnimationFrame', (cb: FrameRequestCallback) => {
      rafQueue.push(cb)
      return rafId++
    })
    vi.stubGlobal('cancelAnimationFrame', vi.fn())
  })

  afterEach(() => {
    vi.unstubAllGlobals()
  })

  const flushRaf = () => {
    const current = rafQueue.splice(0, rafQueue.length)
    for (const cb of current) cb(performance.now())
  }

  it('configures zero-flicker fallback options, restores DOM before onReorder, and holds settling for two frames', async () => {
    const enabled = ref(true)
    const events: string[] = []
    const orderOnCallback: string[] = []

    const Harness = defineComponent({
      setup() {
        const listRef = ref<HTMLElement | null>(null)
        const { containerAttrs } = useSortableList(listRef, {
          enabled,
          onReorder: (oldIndex, newIndex) => {
            events.push(`reorder:${oldIndex}->${newIndex}`)
            if (listRef.value) {
              orderOnCallback.push(
                ...[...listRef.value.children].map((el) => el.getAttribute('data-id') ?? ''),
              )
            }
          },
        })
        return () =>
          h('div', { ref: listRef, ...containerAttrs.value }, [
            h('div', { 'data-id': 'a' }, 'A'),
            h('div', { 'data-id': 'b' }, 'B'),
            h('div', { 'data-id': 'c' }, 'C'),
          ])
      },
    })

    const wrapper = mount(Harness)
    const listEl = wrapper.element as HTMLElement

    expect(captured.options).toMatchObject({
      forceFallback: true,
      fallbackOnBody: true,
      fallbackTolerance: 3,
      handle: '[data-drag-handle]',
      ghostClass: 'sortable-ghost-item',
      dragClass: 'sortable-drag-item',
      fallbackClass: 'sortable-drag-item',
    })
    expect(captured.optionSpy).toHaveBeenCalledWith('disabled', false)

    // 拖拽开始：容器挂 data-sortable-dragging。
    captured.options?.onStart?.()
    await nextTick()
    expect(listEl.hasAttribute('data-sortable-dragging')).toBe(true)
    expect(listEl.hasAttribute('data-sortable-settling')).toBe(false)

    // 模拟 SortableJS 在 onEnd 前先移动了 DOM（将第 0 项移至第 2 位）。
    const itemA = listEl.children[0] as HTMLElement
    listEl.appendChild(itemA)
    expect([...listEl.children].map((el) => el.getAttribute('data-id'))).toEqual(['b', 'c', 'a'])

    captured.options?.onEnd?.({ from: listEl, item: itemA, oldIndex: 0, newIndex: 2 })
    await nextTick()

    // onReorder 回调触发前，DOM 必须已被同步还原为 Vue 原始顺序。
    expect(events).toEqual(['reorder:0->2'])
    expect(orderOnCallback).toEqual(['a', 'b', 'c'])
    expect(listEl.hasAttribute('data-sortable-dragging')).toBe(false)
    expect(listEl.hasAttribute('data-sortable-settling')).toBe(true)

    // 第一帧 rAF 后仍保持 settling，第二帧 rAF 后才释放。
    flushRaf()
    await nextTick()
    expect(listEl.hasAttribute('data-sortable-settling')).toBe(true)

    flushRaf()
    await nextTick()
    expect(listEl.hasAttribute('data-sortable-settling')).toBe(false)

    // 动态禁用时同步 disabled 选项且忽略 onEnd 回调。
    enabled.value = false
    await nextTick()
    expect(captured.optionSpy).toHaveBeenLastCalledWith('disabled', true)

    captured.options?.onEnd?.({ from: listEl, item: itemA, oldIndex: 0, newIndex: 1 })
    expect(events).toEqual(['reorder:0->2'])

    wrapper.unmount()
  })
})
