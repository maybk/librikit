import { afterEach, describe, expect, it, vi } from 'vite-plus/test'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { defineComponent, h, ref } from 'vue'
import SegmentedControl from '@/components/common/SegmentedControl.vue'

let wrapper: VueWrapper | undefined
afterEach(() => wrapper?.unmount())

const options = [
  { value: 'merge', label: 'Merge' },
  { value: 'replace', label: 'Replace' },
]

describe('segmented single selection', () => {
  it('renders customizable option content with radio semantics and retains the selected value', async () => {
    wrapper = mount(SegmentedControl, {
      props: { modelValue: 'merge', options, ariaLabel: 'Import mode' },
      slots: {
        option: ({ option }: { option: { label: string } }) => [
          h('span', { 'data-testid': 'icon', 'aria-hidden': 'true' }, '+'),
          option.label,
        ],
      },
    })
    expect(wrapper.get('[role="radiogroup"]').attributes('aria-label')).toBe('Import mode')
    expect(wrapper.findAll('[role="radio"]')).toHaveLength(2)
    expect(wrapper.findAll('[data-testid="icon"]')).toHaveLength(2)
    await wrapper.get('[value="merge"]').trigger('click')
    expect(wrapper.get('[value="merge"]').attributes('aria-checked')).toBe('true')
    await wrapper.get('[value="replace"]').trigger('click')
    expect(wrapper.emitted('update:modelValue')?.at(-1)).toEqual(['replace'])
    await wrapper.setProps({ modelValue: 'replace' })
    expect(wrapper.get('[value="replace"]').attributes('data-state')).toBe('checked')
  })

  it('prevents changes while disabled', async () => {
    wrapper = mount(SegmentedControl, { props: { modelValue: 'merge', options, disabled: true } })
    for (const option of wrapper.findAll('[role="radio"]'))
      expect(option.attributes('disabled')).toBeDefined()
    await wrapper.get('[value="replace"]').trigger('click')
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
  })

  it('moves and selects with arrow keys while skipping disabled options', async () => {
    wrapper = mount(
      defineComponent({
        components: { SegmentedControl },
        setup: () => ({
          value: ref('first'),
          options: [
            { value: 'first', label: 'First' },
            { value: 'disabled', label: 'Disabled', disabled: true },
            { value: 'last', label: 'Last' },
          ],
        }),
        template: '<SegmentedControl v-model="value" :options="options" aria-label="Choice" />',
      }),
      { attachTo: document.body },
    )
    await flushPromises()
    const first = wrapper.get('[value="first"]')
    ;(first.element as HTMLElement).focus()
    await first.trigger('keydown', { key: 'ArrowRight' })
    await vi.waitFor(() =>
      expect(wrapper!.get('[value="last"]').attributes('aria-checked')).toBe('true'),
    )
    expect(document.activeElement).toBe(wrapper.get('[value="last"]').element)
    await wrapper.get('[value="last"]').trigger('keydown', { key: 'ArrowRight' })
    await vi.waitFor(() =>
      expect(wrapper!.get('[value="first"]').attributes('aria-checked')).toBe('true'),
    )
  })
})
