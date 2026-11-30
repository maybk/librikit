import { mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vite-plus/test'
import RecognitionStep from '@/components/steps/RecognitionStep.vue'
import type { PresetItem } from '@/types/preset'
import type { RecognitionSpec } from '@/types/recipe'
import type { RuleSummary } from '@/types/workbench'

const sampleRules: PresetItem[] = [
  {
    schema: 'librikit/preset',
    version: 1,
    kind: 'rule',
    id: 'builtin:cn-volume',
    nameKey: 'rules.builtin.cnVolume',
    builtin: true,
    enabled: true,
    order: 10,
    level: 'volume',
    syntax: 'template',
    pattern: '第*卷',
  },
  {
    schema: 'librikit/preset',
    version: 1,
    kind: 'rule',
    id: 'builtin:cn-chapter',
    nameKey: 'rules.builtin.cnChapter',
    builtin: true,
    enabled: true,
    order: 20,
    level: 'chapter',
    syntax: 'template',
    pattern: '第*章',
  },
  {
    schema: 'librikit/preset',
    version: 1,
    kind: 'rule',
    id: 'builtin:cn-hui',
    nameKey: 'rules.builtin.cnHui',
    builtin: true,
    enabled: true,
    order: 30,
    level: 'chapter',
    syntax: 'template',
    pattern: '第*回',
  },
]

const winnerSummary = (ruleId: string): RuleSummary => ({
  winner: {
    ruleId,
    total: 0.92,
    continuity: 0.95,
    uniformity: 0.88,
    count: 0.9,
    coherence: 0.94,
    coverage: 0.93,
  },
})

describe('RecognitionStep', () => {
  afterEach(() => {
    vi.useRealTimers()
  })

  it('preselects the auto winning rule when switching to manual mode and omits empty rule options', async () => {
    const wrapper = mount(RecognitionStep, {
      props: {
        modelValue: { mode: 'auto', markdownHeadings: 'use_source' },
        availableRules: sampleRules,
        ruleSummary: winnerSummary('builtin:cn-hui'),
      },
    })

    expect(wrapper.find('[data-testid="recognition-score-card"]').exists()).toBe(true)

    await wrapper.get('[data-testid="rec-mode-manual"]').trigger('click')
    const updated = wrapper.emitted('update:modelValue')?.[0]?.[0] as RecognitionSpec
    const changed = wrapper.emitted('change')?.[0]?.[0] as RecognitionSpec
    expect(updated).toEqual({
      mode: 'manual',
      markdownHeadings: 'use_source',
      rules: ['builtin:cn-hui'],
      custom: null,
    })
    expect(changed).toEqual(updated)

    await wrapper.setProps({ modelValue: updated })
    const options = wrapper
      .findAll('[data-testid="rec-rule-select"] option')
      .map((opt) => opt.attributes('value'))
    expect(options).toEqual(['builtin:cn-volume', 'builtin:cn-chapter', 'builtin:cn-hui'])
  })

  it('falls back to the first enabled chapter rule when auto winner is not in availableRules', async () => {
    const wrapper = mount(RecognitionStep, {
      props: {
        modelValue: { mode: 'auto' },
        availableRules: sampleRules,
        ruleSummary: winnerSummary('auto:derived'),
      },
    })

    await wrapper.get('[data-testid="rec-mode-manual"]').trigger('click')
    expect(wrapper.emitted('change')?.[0]?.[0]).toEqual({
      mode: 'manual',
      rules: ['builtin:cn-chapter'],
      custom: null,
    })
  })

  it('clears manual rules and custom expression when switching back to auto mode', async () => {
    const wrapper = mount(RecognitionStep, {
      props: {
        modelValue: { mode: 'manual', rules: ['builtin:cn-hui'], custom: null },
        availableRules: sampleRules,
      },
    })

    await wrapper.get('[data-testid="rec-mode-auto"]').trigger('click')
    expect(wrapper.emitted('change')?.[0]?.[0]).toEqual({
      mode: 'auto',
      rules: undefined,
      custom: null,
    })
  })

  it('treats empty custom expression as draft without emitting change, debounces non-empty patterns, and restores prior rule on toggle off', async () => {
    vi.useFakeTimers()
    const wrapper = mount(RecognitionStep, {
      props: {
        modelValue: { mode: 'manual', rules: ['builtin:cn-hui'], custom: null },
        availableRules: sampleRules,
      },
    })

    // Toggling custom on updates draft without triggering recognize RPC.
    await wrapper.get('[data-testid="rec-custom-toggle"]').trigger('click')
    const draftSpec = wrapper.emitted('update:modelValue')?.at(-1)?.[0] as RecognitionSpec
    expect(draftSpec).toEqual({
      mode: 'manual',
      rules: undefined,
      custom: { syntax: 'template', pattern: '' },
    })
    await vi.advanceTimersByTimeAsync(500)
    expect(wrapper.emitted('change')).toBeUndefined()

    // Typing a non-empty pattern triggers debounced change.
    await wrapper.setProps({ modelValue: draftSpec })
    await wrapper.get('[data-testid="rec-custom-pattern"]').setValue('第*节')
    const typedSpec = wrapper.emitted('update:modelValue')?.at(-1)?.[0] as RecognitionSpec
    expect(typedSpec.custom?.pattern).toBe('第*节')
    expect(wrapper.emitted('change')).toBeUndefined()
    await vi.advanceTimersByTimeAsync(300)
    expect(wrapper.emitted('change')).toHaveLength(1)
    expect(wrapper.emitted('change')?.[0]?.[0]).toEqual(typedSpec)

    // Clearing pattern cancels debounce and emits no invalid change.
    await wrapper.setProps({ modelValue: typedSpec })
    await wrapper.get('[data-testid="rec-custom-pattern"]').setValue('   ')
    await vi.advanceTimersByTimeAsync(500)
    expect(wrapper.emitted('change')).toHaveLength(1)

    // Toggling custom off restores the previously selected rule and triggers change immediately.
    await wrapper.setProps({
      modelValue: wrapper.emitted('update:modelValue')?.at(-1)?.[0] as RecognitionSpec,
    })
    await wrapper.get('[data-testid="rec-custom-toggle"]').trigger('click')
    expect(wrapper.emitted('change')).toHaveLength(2)
    expect(wrapper.emitted('change')?.[1]?.[0]).toEqual({
      mode: 'manual',
      rules: ['builtin:cn-hui'],
      custom: null,
    })
  })

  it('buffers edits locally in showApplyAction mode and only emits apply on explicit button click', async () => {
    const wrapper = mount(RecognitionStep, {
      props: {
        modelValue: { mode: 'auto', markdownHeadings: 'use_source' },
        availableRules: sampleRules,
        ruleSummary: winnerSummary('builtin:cn-hui'),
        showApplyAction: true,
      },
    })

    // Switching to manual does not trigger immediate re-recognition or mutate modelValue.
    await wrapper.get('[data-testid="rec-mode-manual"]').trigger('click')
    expect(wrapper.emitted('change')).toBeUndefined()
    expect(wrapper.emitted('apply')).toBeUndefined()
    expect(wrapper.emitted('update:modelValue')).toBeUndefined()
    expect(wrapper.find('[data-testid="rec-apply-btn"]').exists()).toBe(true)

    // Empty custom pattern disables the apply button instead of triggering errors.
    await wrapper.get('[data-testid="rec-custom-toggle"]').trigger('click')
    expect(
      (wrapper.get('[data-testid="rec-apply-btn"]').element as HTMLButtonElement).disabled,
    ).toBe(true)

    // Typing a valid pattern enables apply and emits only when clicking Re-recognize.
    await wrapper.get('[data-testid="rec-custom-pattern"]').setValue('第*节')
    expect(wrapper.emitted('apply')).toBeUndefined()
    await wrapper.get('[data-testid="rec-apply-btn"]').trigger('click')
    expect(wrapper.emitted('apply')).toEqual([
      [
        {
          mode: 'manual',
          markdownHeadings: 'use_source',
          rules: undefined,
          custom: { syntax: 'template', pattern: '第*节', level: 3 },
        },
      ],
    ])

    // Clicking Cancel discards the unapplied draft and hides the action bar.
    await wrapper.get('[data-testid="rec-reset-btn"]').trigger('click')
    expect(wrapper.find('[data-testid="rec-apply-btn"]').exists()).toBe(false)
  })
})
