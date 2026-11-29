import { defineComponent, h } from 'vue'
import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vite-plus/test'
import DragHandle from '@/components/common/DragHandle.vue'

describe('DragHandle', () => {
  it('exposes data-drag-handle when enabled and supports ArrowUp/ArrowDown keyboard reordering', async () => {
    const onMoveUp = vi.fn()
    const onMoveDown = vi.fn()
    const onParentClick = vi.fn()

    const Host = defineComponent({
      setup() {
        return () =>
          h('div', { onClick: onParentClick }, [
            h(DragHandle, {
              label: 'Drag to reorder',
              canMoveUp: true,
              canMoveDown: true,
              testId: 'test-handle',
              onMoveUp,
              onMoveDown,
            }),
          ])
      },
    })

    const wrapper = mount(Host)
    const button = wrapper.find('[data-testid="test-handle"]')

    expect(button.attributes('data-drag-handle')).toBe('')
    expect(button.attributes('tabindex')).toBe('0')

    await button.trigger('click')
    expect(onParentClick).not.toHaveBeenCalled()

    await button.trigger('keydown', { key: 'ArrowUp' })
    await button.trigger('keydown', { key: 'ArrowDown' })
    expect(onMoveUp).toHaveBeenCalledTimes(1)
    expect(onMoveDown).toHaveBeenCalledTimes(1)

    wrapper.unmount()
  })

  it('omits data-drag-handle and blocks keyboard events when disabled or at boundary', async () => {
    const wrapper = mount(DragHandle, {
      props: {
        label: 'Drag to reorder',
        disabled: true,
        canMoveUp: true,
        canMoveDown: true,
      },
    })

    const button = wrapper.find('[data-testid="drag-handle"]')
    expect(button.attributes('data-drag-handle')).toBeUndefined()
    expect(button.attributes('tabindex')).toBe('-1')
    expect(button.attributes('disabled')).toBeDefined()

    await button.trigger('keydown', { key: 'ArrowUp' })
    await button.trigger('keydown', { key: 'ArrowDown' })
    expect(wrapper.emitted('moveUp')).toBeUndefined()
    expect(wrapper.emitted('moveDown')).toBeUndefined()

    await wrapper.setProps({ disabled: false, canMoveUp: false, canMoveDown: false })
    await button.trigger('keydown', { key: 'ArrowUp' })
    await button.trigger('keydown', { key: 'ArrowDown' })
    expect(wrapper.emitted('moveUp')).toBeUndefined()
    expect(wrapper.emitted('moveDown')).toBeUndefined()

    wrapper.unmount()
  })
})
