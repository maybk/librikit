import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vite-plus/test'
import AppNumberField from '@/components/base/AppNumberField.vue'
import CleanBuiltinRuleRow from '@/components/steps/CleanBuiltinRuleRow.vue'
import CleanStep from '@/components/steps/CleanStep.vue'
import FilterConditionRow from '@/components/steps/FilterConditionRow.vue'
import NamingTemplateField from '@/components/steps/NamingTemplateField.vue'
import OutputFormatOptions from '@/components/steps/OutputFormatOptions.vue'
import SplitStep from '@/components/steps/SplitStep.vue'
import type { CleanRuleSpec, FilterCondition, SplitSpec } from '@/types/recipe'
import type { BuiltinCleanDef } from '@/types/workbench'

describe('SplitStep, OutputFormatOptions, FilterConditionRow & NamingTemplateField interactions', () => {
  afterEach(() => {
    vi.useRealTimers()
  })

  it('shows groupByVolume switch for chapter/every_n split modes and emits updates', async () => {
    const wrapper = mount(SplitStep, {
      props: {
        modelValue: { mode: 'per_chapter', level: 3, groupByVolume: false },
        hasVolumes: true,
      },
    })

    const toggle = wrapper.find('[data-testid="split-group-by-volume-switch"]')
    expect(toggle.exists()).toBe(true)

    await toggle.trigger('click')
    const emitted = wrapper.emitted('change') as Array<[SplitSpec]> | undefined
    expect(emitted?.[0]?.[0]?.groupByVolume).toBe(true)

    // Volume-level split hides per-volume subfolder switch.
    await wrapper.setProps({
      modelValue: { mode: 'per_chapter', level: 2, groupByVolume: true },
    })
    expect(wrapper.find('[data-testid="split-group-by-volume-switch"]').exists()).toBe(false)
  })

  it('displays auto mode badge, live volume-subdir preview, resets to auto, and inserts variable at caret', async () => {
    const wrapper = mount(NamingTemplateField, {
      attachTo: document.body,
      props: {
        modelValue: { template: '' },
        splitSpec: { mode: 'per_chapter', level: 3, groupByVolume: true },
        hasVolumes: true,
        sampleBookName: 'DemoBook',
        sampleTitle: 'Chapter 1 Dawn',
        sampleVolume: 'Vol 1 Start',
        format: 'txt',
      },
    })

    expect(wrapper.find('[data-testid="naming-auto-badge"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="naming-reset-auto-btn"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="naming-preview-example"]').text()).toBe(
      '01_Vol 1 Start/001_Chapter 1 Dawn.txt',
    )

    // Custom template reveals reset-to-auto button.
    await wrapper.setProps({ modelValue: { template: '{name}_{index}' } })
    expect(wrapper.find('[data-testid="naming-auto-badge"]').exists()).toBe(false)
    const resetBtn = wrapper.find('[data-testid="naming-reset-auto-btn"]')
    expect(resetBtn.exists()).toBe(true)

    // Position caret between {name}_ and {index}, then insert {title} via popover.
    const input = wrapper.get('[data-testid="naming-template-input"]').element as HTMLInputElement
    input.setSelectionRange(7, 7)
    await wrapper.get('[data-testid="naming-template-input"]').trigger('click')

    await wrapper.get('[data-testid="naming-insert-var-trigger"]').trigger('click')
    await flushPromises()
    const titleVarBtn = document.body.querySelector(
      '[data-testid="naming-var-title"]',
    ) as HTMLButtonElement | null
    expect(titleVarBtn).not.toBeNull()
    titleVarBtn!.click()
    await flushPromises()

    const emittedAfterInsert = wrapper.emitted('update:modelValue')
    expect(emittedAfterInsert?.at(-1)?.[0]).toEqual({
      presetId: undefined,
      template: '{name}_{title}{index}',
    })

    await resetBtn.trigger('click')
    expect(wrapper.emitted('update:modelValue')?.at(-1)?.[0]).toEqual({
      presetId: undefined,
      template: '',
    })
    wrapper.unmount()
  })

  it('surfaces keep-raw blank-lines helpText in OutputFormatOptions and disables stepper only in keep mode', async () => {
    const wrapper = mount(OutputFormatOptions, {
      props: {
        format: 'txt',
        txt: { headingStyle: 'keep', chapterBlankLines: 1 },
      },
    })

    // HelpTip renders a trigger button when helpText is passed properly.
    expect(wrapper.findAll('button[aria-label]').length).toBeGreaterThan(0)
    expect(wrapper.find('[data-slot="number-field"]').attributes('data-disabled')).toBeDefined()

    await wrapper.setProps({ txt: { headingStyle: 'display', chapterBlankLines: 1 } })
    expect(wrapper.find('[data-slot="number-field"]').attributes('data-disabled')).toBeUndefined()
  })

  it('toggles inline regex/case/whole-word flags inside FilterConditionRow', async () => {
    const wrapper = mount(FilterConditionRow, {
      props: {
        condition: { match: 'contains', scope: 'title', keyword: 'test' },
      },
    })

    const toggles = wrapper.findAll('[data-slot="toggle"]')
    expect(toggles).toHaveLength(3)

    await toggles[0]!.trigger('click')
    const emitted = wrapper.emitted('update:condition') as Array<[FilterCondition]> | undefined
    expect(emitted?.[0]?.[0]?.regex).toBe(true)
  })

  it('preserves trailing commas while typing ad keywords and syncs when external preset changes', async () => {
    const def: BuiltinCleanDef = {
      id: 'builtin:ad-lines',
      nameKey: 'clean.builtin.adLines',
      defaultEnabled: false,
    }
    const rule: CleanRuleSpec = { ref: 'builtin:ad-lines', enabled: true, params: {} }
    const wrapper = mount(CleanBuiltinRuleRow, { props: { def, rule } })
    const input = wrapper.get('input')

    await input.setValue('请收藏本站,')
    expect((input.element as HTMLInputElement).value).toBe('请收藏本站,')
    expect(wrapper.emitted('update-param')?.at(-1)).toEqual(['keywords', ['请收藏本站']])

    // Parent echoing parsed array back must not strip the trailing comma being typed.
    await wrapper.setProps({ rule: { ...rule, params: { keywords: ['请收藏本站'] } } })
    expect((input.element as HTMLInputElement).value).toBe('请收藏本站,')

    // Switching to an external preset with different keywords updates the input cleanly.
    await wrapper.setProps({ rule: { ...rule, params: { keywords: ['最新章节', '手机阅读'] } } })
    expect((input.element as HTMLInputElement).value).toBe('最新章节, 手机阅读')
  })

  it('debounces numeric clean parameter edits while keeping modelValue updates immediate', async () => {
    vi.useFakeTimers()
    const defs: BuiltinCleanDef[] = [
      {
        id: 'builtin:blank-lines',
        nameKey: 'clean.builtin.blankLines',
        defaultEnabled: true,
        defaultParams: { max: 1 },
      },
    ]
    const wrapper = mount(CleanStep, {
      props: {
        modelValue: { rules: [{ ref: 'builtin:blank-lines', enabled: true, params: { max: 1 } }] },
        builtinDefs: defs,
      },
    })

    wrapper.getComponent(AppNumberField).vm.$emit('update:modelValue', 2)
    await flushPromises()
    expect(wrapper.emitted('update:modelValue')).toHaveLength(1)
    expect(wrapper.emitted('change')).toBeUndefined()

    await vi.advanceTimersByTimeAsync(200)
    expect(wrapper.emitted('change')).toHaveLength(1)
  })

  it('uses localized default sample names in NamingTemplateField when no live book sample is provided', () => {
    const wrapper = mount(NamingTemplateField, {
      props: {
        modelValue: { template: '{index}_{title}' },
        format: 'txt',
      },
    })

    expect(wrapper.find('[data-testid="naming-preview-example"]').text()).toBe('001_第一章.txt')
  })
})
