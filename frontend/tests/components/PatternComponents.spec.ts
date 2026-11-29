import { afterEach, describe, expect, it, vi } from 'vite-plus/test'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { defineComponent, ref } from 'vue'
import AppNumberField from '@/components/base/AppNumberField.vue'
import AppTabs from '@/components/base/AppTabs.vue'
import AppTabsContent from '@/components/base/AppTabsContent.vue'
import ListItem from '@/components/common/ListItem.vue'
import OptionGroup from '@/components/common/OptionGroup.vue'
import OptionRow from '@/components/common/OptionRow.vue'
import PanelSection from '@/components/common/PanelSection.vue'
import SegmentedControl from '@/components/common/SegmentedControl.vue'
import StatusBadge from '@/components/common/StatusBadge.vue'
import StepTabs from '@/components/common/StepTabs.vue'
import ToggleChip from '@/components/common/ToggleChip.vue'

let mounted: VueWrapper | undefined
afterEach(() => {
  mounted?.unmount()
  mounted = undefined
})

describe('Kit Instrument base & pattern components', () => {
  it('AppNumberField increments, decrements, clamps bounds, and exposes testId on input', async () => {
    const value = ref<number | undefined>(1)
    const Host = defineComponent({
      components: { AppNumberField },
      setup: () => ({ value }),
      template: `
        <AppNumberField
          v-model="value"
          :min="0"
          :max="2"
          :step="1"
          size="xs"
          test-id="blank-max-input"
          aria-label="Blank lines"
        />
      `,
    })
    mounted = mount(Host, { attachTo: document.body })
    await flushPromises()

    const input = mounted.get('[data-testid="blank-max-input"]')
    expect((input.element as HTMLInputElement).value).toBe('1')

    const inc = mounted.get('[data-slot="number-field-increment"]')
    const dec = mounted.get('[data-slot="number-field-decrement"]')

    const pressButton = async (target: typeof inc) => {
      target.element.dispatchEvent(
        new PointerEvent('pointerdown', {
          bubbles: true,
          cancelable: true,
          button: 0,
          pointerType: 'mouse',
          pointerId: 1,
        }),
      )
      window.dispatchEvent(
        new PointerEvent('pointerup', {
          bubbles: true,
          button: 0,
          pointerType: 'mouse',
          pointerId: 1,
        }),
      )
      await flushPromises()
    }

    await pressButton(inc)
    expect(value.value).toBe(2)

    // Upper bound stops further increment.
    await pressButton(inc)
    expect(value.value).toBe(2)

    await pressButton(dec)
    expect(value.value).toBe(1)

    await input.trigger('keydown', { key: 'ArrowDown' })
    await flushPromises()
    expect(value.value).toBe(0)
  })

  it('PanelSection, OptionGroup, and OptionRow render unified hierarchy and sub-parameters', () => {
    mounted = mount(
      defineComponent({
        components: { PanelSection, OptionGroup, OptionRow },
        template: `
          <PanelSection title="Format" description="Section note">
            <template #actions>
              <span data-testid="section-action">Reset</span>
            </template>
            <OptionGroup>
              <OptionRow label="Heading Style" description="Keep or clean headings">
                <template #badge><span data-testid="row-badge">Info</span></template>
                <template #meta><span data-testid="row-meta">2 hits</span></template>
                <span data-testid="row-control">Switch</span>
                <template #sub><span data-testid="row-sub">Max 1</span></template>
              </OptionRow>
            </OptionGroup>
          </PanelSection>
        `,
      }),
    )

    expect(mounted.text()).toContain('Format')
    expect(mounted.text()).toContain('Section note')
    expect(mounted.get('[data-testid="section-action"]').text()).toBe('Reset')
    expect(mounted.get('[data-slot="option-group"]').classes()).toContain('divide-y')
    expect(mounted.get('[data-testid="row-badge"]').text()).toBe('Info')
    expect(mounted.get('[data-testid="row-meta"]').text()).toBe('2 hits')
    expect(mounted.get('[data-testid="row-sub"]').text()).toBe('Max 1')
  })

  it('ToggleChip toggles aria-pressed and modelValue across inline and chip variants', async () => {
    const regex = ref(false)
    const Host = defineComponent({
      components: { ToggleChip },
      setup: () => ({ regex }),
      template: `
        <ToggleChip v-model="regex" label="Regex" variant="inline" test-id="flag-regex">
          .*
        </ToggleChip>
      `,
    })
    mounted = mount(Host)
    const btn = mounted.get('[data-testid="flag-regex"]')
    expect(btn.attributes('aria-pressed')).toBe('false')
    expect(btn.attributes('data-state')).toBe('off')

    await btn.trigger('click')
    await flushPromises()
    expect(regex.value).toBe(true)
    expect(btn.attributes('aria-pressed')).toBe('true')
    expect(btn.attributes('data-state')).toBe('on')
  })

  it('SegmentedControl block mode distributes full width evenly across options', () => {
    mounted = mount(SegmentedControl, {
      props: {
        modelValue: 'a',
        block: true,
        options: [
          { value: 'a', label: 'Alpha' },
          { value: 'b', label: 'Beta' },
        ],
      },
    })

    expect(mounted.get('[role="radiogroup"]').classes()).toEqual(
      expect.arrayContaining(['flex', 'w-full']),
    )
    for (const radio of mounted.findAll('[role="radio"]')) {
      expect(radio.classes()).toContain('flex-1')
    }
  })

  it('StatusBadge supports soft variant and interactive button mode', async () => {
    const onClick = vi.fn()
    mounted = mount(StatusBadge, {
      props: { tone: 'brand', variant: 'soft', as: 'button' },
      attrs: { onClick },
      slots: { default: '2 hits' },
    })

    expect(mounted.element.tagName).toBe('BUTTON')
    expect(mounted.classes()).toContain('border-transparent')
    await mounted.trigger('click')
    expect(onClick).toHaveBeenCalledOnce()
  })

  it('StepTabs renders underline tabs, status indicator dots, and switches active panel', async () => {
    const active = ref('recognition')
    const items = [
      { value: 'recognition', label: 'Recognize', testId: 'step-tab-recognition' },
      {
        value: 'clean',
        label: 'Clean',
        testId: 'step-tab-clean',
        indicator: 'brand' as const,
        indicatorLabel: '3 hits',
      },
    ]
    const Host = defineComponent({
      components: { AppTabs, AppTabsContent, StepTabs },
      setup: () => ({ active, items }),
      template: `
        <AppTabs v-model="active">
          <StepTabs :items="items" />
          <AppTabsContent value="recognition">Rec Body</AppTabsContent>
          <AppTabsContent value="clean">Clean Body</AppTabsContent>
        </AppTabs>
      `,
    })
    mounted = mount(Host)

    const recTab = mounted.get('[data-testid="step-tab-recognition"]')
    const cleanTab = mounted.get('[data-testid="step-tab-clean"]')
    const dot = cleanTab.find('[data-slot="step-tab-indicator"]')
    expect(recTab.attributes('title')).toBeUndefined()
    expect(cleanTab.attributes('title')).toBe('3 hits')
    expect(dot.exists()).toBe(true)
    expect(dot.attributes('aria-label')).toBe('3 hits')
    expect(dot.classes()).toEqual(
      expect.arrayContaining(['absolute', 'top-1/2', 'left-full', '-translate-y-1/2']),
    )

    await cleanTab.trigger('click')
    await flushPromises()
    expect(active.value).toBe('clean')
  })

  it('ListItem renders leading, content, meta, actions, and selected state', () => {
    mounted = mount(ListItem, {
      props: { selected: true, interactive: true, testId: 'demo-item' },
      slots: {
        leading: '<span data-testid="item-lead">1</span>',
        default: 'Chapter 1',
        meta: '<span data-testid="item-meta">UTF-8</span>',
        actions: '<button data-testid="item-del">Del</button>',
      },
    })

    const row = mounted.get('[data-testid="demo-item"]')
    expect(row.attributes('data-selected')).toBe('true')
    expect(mounted.get('[data-testid="item-lead"]').text()).toBe('1')
    expect(mounted.get('[data-testid="item-meta"]').text()).toBe('UTF-8')
    expect(mounted.get('[data-testid="item-del"]').text()).toBe('Del')
  })
})
