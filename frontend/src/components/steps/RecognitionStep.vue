<script setup lang="ts">
import { computed } from 'vue'
import AppInput from '@/components/base/AppInput.vue'
import AppSwitch from '@/components/base/AppSwitch.vue'
import OptionGroup from '@/components/common/OptionGroup.vue'
import OptionRow from '@/components/common/OptionRow.vue'
import PanelSection from '@/components/common/PanelSection.vue'
import SegmentedControl from '@/components/common/SegmentedControl.vue'
import SelectField, { type SelectOption } from '@/components/common/SelectField.vue'
import RecognitionScoreCard from '@/components/steps/RecognitionScoreCard.vue'
import { useDebouncedRecompute } from '@/composables/useDebouncedRecompute'
import { t } from '@/lib/i18n'
import { getPresetDisplayName } from '@/presentation/task'
import type { PresetItem } from '@/types/preset'
import type {
  DocumentFormat,
  MarkdownHeadingMode,
  RecognitionMode,
  RecognitionSpec,
  RuleSyntax,
} from '@/types/recipe'
import type { RuleSummary } from '@/types/workbench'
import { validateRecognitionSpec } from '@/validate/recipe'

const props = withDefaults(
  defineProps<{
    modelValue: RecognitionSpec
    availableRules: readonly PresetItem[]
    ruleSummary?: RuleSummary | null
    sourceFormat?: DocumentFormat
    showMarkdownOption?: boolean
    disabled?: boolean
  }>(),
  {
    ruleSummary: null,
    sourceFormat: 'txt',
    showMarkdownOption: false,
    disabled: false,
  },
)

const emit = defineEmits<{
  'update:modelValue': [value: RecognitionSpec]
  change: [value: RecognitionSpec]
}>()

let pendingSpec: RecognitionSpec | null = null
let ruleBeforeCustom = ''
const { trigger: triggerDebounced, cancel: cancelDebounced } = useDebouncedRecompute(() => {
  if (pendingSpec) {
    emit('change', pendingSpec)
    pendingSpec = null
  }
}, 300)

const emitSpec = (
  next: RecognitionSpec,
  mode: 'immediate' | 'debounced' | 'draft' = 'immediate',
) => {
  emit('update:modelValue', next)
  if (mode === 'debounced') {
    pendingSpec = next
    triggerDebounced()
    return
  }
  cancelDebounced()
  pendingSpec = null
  if (mode === 'immediate') {
    emit('change', next)
  }
}

const modeOptions = computed(() => [
  { value: 'auto' as const, label: t('steps.recognition.modeAuto'), testId: 'rec-mode-auto' },
  { value: 'manual' as const, label: t('steps.recognition.modeManual'), testId: 'rec-mode-manual' },
])

const syntaxOptions = computed(() => [
  { value: 'template' as const, label: t('steps.recognition.syntaxTemplate') },
  { value: 'regex' as const, label: t('steps.recognition.syntaxRegex') },
])

const mdOptions = computed(() => [
  { value: 'use_source' as const, label: t('steps.recognition.markdownUseSource') },
  { value: 'redetect' as const, label: t('steps.recognition.markdownRedetect') },
])

const ruleOptions = computed<SelectOption[]>(() =>
  props.availableRules.map((item) => ({
    value: item.id,
    label: getPresetDisplayName(item),
  })),
)

const selectedRuleId = computed(() => props.modelValue.rules?.[0] ?? '')
const useCustom = computed(() => Boolean(props.modelValue.custom))

const hasRule = (id: string | undefined): id is string =>
  Boolean(id && props.availableRules.some((item) => item.id === id))

const pickDefaultManualRuleId = (preferredId?: string): string => {
  if (hasRule(preferredId)) return preferredId
  const existing = props.modelValue.rules?.[0]
  if (hasRule(existing)) return existing
  const winnerId = props.ruleSummary?.winner?.ruleId
  if (hasRule(winnerId)) return winnerId
  const enabledChapter = props.availableRules.find((r) => r.enabled && r.level === 'chapter')
  if (enabledChapter) return enabledChapter.id
  return props.availableRules.find((r) => r.enabled)?.id ?? props.availableRules[0]?.id ?? ''
}

const emitManualRule = (base: RecognitionSpec, preferredId?: string) => {
  const ruleId = pickDefaultManualRuleId(preferredId)
  if (ruleId) {
    emitSpec({ ...base, mode: 'manual', rules: [ruleId], custom: null })
    return
  }
  emitSpec({ ...base, mode: 'manual', rules: undefined, custom: null }, 'draft')
}

const handleModeChange = (mode: RecognitionMode) => {
  if (mode === props.modelValue.mode) return
  if (mode === 'auto') {
    ruleBeforeCustom = ''
    emitSpec({ ...props.modelValue, mode: 'auto', rules: undefined, custom: null })
    return
  }
  if (props.modelValue.custom?.pattern.trim()) {
    emitSpec({ ...props.modelValue, mode: 'manual' })
    return
  }
  emitManualRule(props.modelValue)
}

const handleRuleChange = (ruleId: string) => {
  if (!ruleId) return
  ruleBeforeCustom = ''
  emitSpec({ ...props.modelValue, rules: [ruleId], custom: null })
}

const handleCustomToggle = (enabled: boolean) => {
  if (enabled) {
    ruleBeforeCustom = props.modelValue.rules?.[0] ?? ''
    emitSpec(
      { ...props.modelValue, rules: undefined, custom: { syntax: 'template', pattern: '' } },
      'draft',
    )
    return
  }
  const restoreId = ruleBeforeCustom
  ruleBeforeCustom = ''
  emitManualRule(props.modelValue, restoreId)
}

const patchCustom = (patch: Partial<{ syntax: RuleSyntax; pattern: string }>) => {
  const custom = {
    syntax: patch.syntax ?? props.modelValue.custom?.syntax ?? 'template',
    pattern: patch.pattern ?? props.modelValue.custom?.pattern ?? '',
    level: props.modelValue.custom?.level ?? 3,
  }
  emitSpec(
    { ...props.modelValue, rules: undefined, custom },
    custom.pattern.trim() ? 'debounced' : 'draft',
  )
}

const handleMarkdownModeChange = (markdownHeadings: MarkdownHeadingMode) => {
  const next: RecognitionSpec = { ...props.modelValue, markdownHeadings }
  emitSpec(next, validateRecognitionSpec(next) ? 'draft' : 'immediate')
}
</script>

<template>
  <div class="space-y-4">
    <PanelSection :title="t('steps.recognition.modeLabel')">
      <SegmentedControl
        :model-value="modelValue.mode"
        :options="modeOptions"
        :disabled="disabled"
        :aria-label="t('steps.recognition.modeAria')"
        block
        @update:model-value="handleModeChange"
      />
    </PanelSection>

    <PanelSection
      v-if="sourceFormat === 'md' || showMarkdownOption"
      :title="t('steps.recognition.markdownHeadingLabel')"
    >
      <SegmentedControl
        :model-value="modelValue.markdownHeadings ?? 'use_source'"
        :options="mdOptions"
        :disabled="disabled"
        size="xs"
        block
        @update:model-value="handleMarkdownModeChange"
      />
    </PanelSection>

    <RecognitionScoreCard
      v-if="modelValue.mode === 'auto' && ruleSummary?.winner?.ruleId"
      :rule-summary="ruleSummary"
    />

    <OptionGroup v-if="modelValue.mode === 'manual'">
      <OptionRow :label="t('steps.recognition.customRuleToggle')" :disabled="disabled">
        <AppSwitch
          size="sm"
          :model-value="useCustom"
          :disabled="disabled"
          :aria-label="t('steps.recognition.customRuleToggle')"
          data-testid="rec-custom-toggle"
          @update:model-value="handleCustomToggle"
        />
      </OptionRow>

      <OptionRow
        v-if="!useCustom"
        :label="t('steps.recognition.selectRuleLabel')"
        :disabled="disabled"
        stacked
      >
        <SelectField
          :model-value="selectedRuleId"
          :options="ruleOptions"
          :placeholder="t('steps.recognition.selectRulePlaceholder')"
          :disabled="disabled"
          size="sm"
          class="w-full"
          test-id="rec-rule-select"
          @update:model-value="handleRuleChange"
        />
      </OptionRow>

      <template v-else>
        <OptionRow :label="t('steps.recognition.syntaxLabel')" :disabled="disabled" stacked>
          <SegmentedControl
            :model-value="modelValue.custom?.syntax ?? 'template'"
            :options="syntaxOptions"
            :disabled="disabled"
            size="xs"
            block
            @update:model-value="patchCustom({ syntax: $event })"
          />
        </OptionRow>

        <OptionRow :label="t('steps.recognition.patternLabel')" :disabled="disabled" stacked>
          <AppInput
            :model-value="modelValue.custom?.pattern ?? ''"
            :disabled="disabled"
            size="sm"
            mono
            data-testid="rec-custom-pattern"
            :placeholder="
              (modelValue.custom?.syntax ?? 'template') === 'regex'
                ? t('steps.recognition.patternPlaceholderRegex')
                : t('steps.recognition.patternPlaceholderTemplate')
            "
            @update:model-value="patchCustom({ pattern: String($event) })"
          />
        </OptionRow>
      </template>
    </OptionGroup>
  </div>
</template>
