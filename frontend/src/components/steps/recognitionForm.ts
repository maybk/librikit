import { computed, ref, watch, type Ref } from 'vue'
import { useDebouncedRecompute } from '@/composables/useDebouncedRecompute'
import type { PresetItem } from '@/types/preset'
import type {
  MarkdownHeadingMode,
  RecognitionMode,
  RecognitionSpec,
  RuleSyntax,
} from '@/types/recipe'
import type { RuleSummary } from '@/types/workbench'
import { validateRecognitionSpec } from '@/validate/recipe'

export function cloneRecognitionSpec(spec: RecognitionSpec): RecognitionSpec {
  return {
    mode: spec.mode,
    rules: spec.rules ? [...spec.rules] : undefined,
    custom: spec.custom ? { ...spec.custom } : null,
    markdownHeadings: spec.markdownHeadings,
  }
}

export function isSameRecognitionSpec(a: RecognitionSpec, b: RecognitionSpec): boolean {
  if (a.mode !== b.mode) return false
  if ((a.markdownHeadings ?? 'use_source') !== (b.markdownHeadings ?? 'use_source')) return false
  const rulesA = a.rules ?? []
  const rulesB = b.rules ?? []
  if (rulesA.length !== rulesB.length || rulesA.some((id, idx) => id !== rulesB[idx])) return false
  const customA = a.custom ?? null
  const customB = b.custom ?? null
  if (!customA && !customB) return true
  if (!customA || !customB) return false
  return (
    customA.syntax === customB.syntax &&
    customA.pattern === customB.pattern &&
    (customA.level ?? 3) === (customB.level ?? 3)
  )
}

export function pickDefaultManualRuleId(
  availableRules: readonly PresetItem[],
  currentRules?: readonly string[],
  ruleSummary?: RuleSummary | null,
  preferredId?: string,
): string {
  const hasRule = (id: string | undefined): id is string =>
    Boolean(id && availableRules.some((item) => item.id === id))
  if (hasRule(preferredId)) return preferredId
  const existing = currentRules?.[0]
  if (hasRule(existing)) return existing
  const winnerId = ruleSummary?.winner?.ruleId
  if (hasRule(winnerId)) return winnerId
  const enabledChapter = availableRules.find((r) => r.enabled && r.level === 'chapter')
  if (enabledChapter) return enabledChapter.id
  return availableRules.find((r) => r.enabled)?.id ?? availableRules[0]?.id ?? ''
}

export function useRecognitionForm(opts: {
  modelValue: Readonly<Ref<RecognitionSpec>>
  availableRules: Readonly<Ref<readonly PresetItem[]>>
  ruleSummary: Readonly<Ref<RuleSummary | null>>
  showApplyAction: Readonly<Ref<boolean>>
  applying: Readonly<Ref<boolean>>
  onUpdate: (next: RecognitionSpec) => void
  onChange: (next: RecognitionSpec) => void
  onApply: (next: RecognitionSpec) => void
}) {
  const draft = ref<RecognitionSpec>(cloneRecognitionSpec(opts.modelValue.value))
  watch(
    opts.modelValue,
    (next) => {
      draft.value = cloneRecognitionSpec(next)
    },
    { deep: true },
  )

  const activeSpec = computed(() =>
    opts.showApplyAction.value ? draft.value : opts.modelValue.value,
  )
  const isDirty = computed(
    () => opts.showApplyAction.value && !isSameRecognitionSpec(draft.value, opts.modelValue.value),
  )
  const isDraftValid = computed(() => !validateRecognitionSpec(activeSpec.value))
  const selectedRuleId = computed(() => activeSpec.value.rules?.[0] ?? '')
  const useCustom = computed(() => Boolean(activeSpec.value.custom))

  let pendingSpec: RecognitionSpec | null = null
  let ruleBeforeCustom = ''
  const { trigger: triggerDebounced, cancel: cancelDebounced } = useDebouncedRecompute(() => {
    if (pendingSpec) {
      opts.onChange(pendingSpec)
      pendingSpec = null
    }
  }, 300)

  const emitSpec = (
    next: RecognitionSpec,
    mode: 'immediate' | 'debounced' | 'draft' = 'immediate',
  ) => {
    if (opts.showApplyAction.value) {
      draft.value = next
      return
    }
    opts.onUpdate(next)
    if (mode === 'debounced') {
      pendingSpec = next
      triggerDebounced()
      return
    }
    cancelDebounced()
    pendingSpec = null
    if (mode === 'immediate') opts.onChange(next)
  }

  const emitManualRule = (base: RecognitionSpec, preferredId?: string) => {
    const ruleId = pickDefaultManualRuleId(
      opts.availableRules.value,
      base.rules,
      opts.ruleSummary.value,
      preferredId,
    )
    if (ruleId) {
      emitSpec({ ...base, mode: 'manual', rules: [ruleId], custom: null })
      return
    }
    emitSpec({ ...base, mode: 'manual', rules: undefined, custom: null }, 'draft')
  }

  const handleModeChange = (mode: RecognitionMode) => {
    const current = activeSpec.value
    if (mode === current.mode) return
    if (mode === 'auto') {
      ruleBeforeCustom = ''
      emitSpec({ ...current, mode: 'auto', rules: undefined, custom: null })
      return
    }
    if (current.custom?.pattern.trim()) {
      emitSpec({ ...current, mode: 'manual' })
      return
    }
    emitManualRule(current)
  }

  const handleRuleChange = (ruleId: string) => {
    if (!ruleId) return
    ruleBeforeCustom = ''
    emitSpec({ ...activeSpec.value, rules: [ruleId], custom: null })
  }

  const handleCustomToggle = (enabled: boolean) => {
    const current = activeSpec.value
    if (enabled) {
      ruleBeforeCustom = current.rules?.[0] ?? ''
      emitSpec(
        { ...current, rules: undefined, custom: { syntax: 'template', pattern: '' } },
        'draft',
      )
      return
    }
    const restoreId = ruleBeforeCustom
    ruleBeforeCustom = ''
    emitManualRule(current, restoreId)
  }

  const patchCustom = (patch: Partial<{ syntax: RuleSyntax; pattern: string }>) => {
    const current = activeSpec.value
    const custom = {
      syntax: patch.syntax ?? current.custom?.syntax ?? 'template',
      pattern: patch.pattern ?? current.custom?.pattern ?? '',
      level: current.custom?.level ?? 3,
    }
    emitSpec(
      { ...current, rules: undefined, custom },
      custom.pattern.trim() ? 'debounced' : 'draft',
    )
  }

  const handleMarkdownModeChange = (markdownHeadings: MarkdownHeadingMode) => {
    const next: RecognitionSpec = { ...activeSpec.value, markdownHeadings }
    emitSpec(next, validateRecognitionSpec(next) ? 'draft' : 'immediate')
  }

  const handleApplyDraft = () => {
    if (!isDirty.value || !isDraftValid.value || opts.applying.value) return
    opts.onApply(cloneRecognitionSpec(draft.value))
  }

  const handleResetDraft = () => {
    ruleBeforeCustom = ''
    draft.value = cloneRecognitionSpec(opts.modelValue.value)
  }

  return {
    activeSpec,
    isDirty,
    isDraftValid,
    selectedRuleId,
    useCustom,
    handleModeChange,
    handleRuleChange,
    handleCustomToggle,
    patchCustom,
    handleMarkdownModeChange,
    handleApplyDraft,
    handleResetDraft,
  }
}
