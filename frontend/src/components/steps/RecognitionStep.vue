<script setup lang="ts">
import { computed, toRef } from 'vue'
import { Loader2, RefreshCw } from '@lucide/vue'
import AppInput from '@/components/base/AppInput.vue'
import AppSwitch from '@/components/base/AppSwitch.vue'
import AppButton from '@/components/base/button/AppButton.vue'
import OptionGroup from '@/components/common/OptionGroup.vue'
import OptionRow from '@/components/common/OptionRow.vue'
import PanelSection from '@/components/common/PanelSection.vue'
import SegmentedControl from '@/components/common/SegmentedControl.vue'
import SelectField, { type SelectOption } from '@/components/common/SelectField.vue'
import RecognitionScoreCard from '@/components/steps/RecognitionScoreCard.vue'
import { useRecognitionForm } from '@/components/steps/recognitionForm'
import { t } from '@/lib/i18n'
import { getPresetDisplayName } from '@/presentation/task'
import type { PresetItem } from '@/types/preset'
import type { DocumentFormat, RecognitionSpec } from '@/types/recipe'
import type { RuleSummary } from '@/types/workbench'

const props = withDefaults(
  defineProps<{
    modelValue: RecognitionSpec
    availableRules: readonly PresetItem[]
    ruleSummary?: RuleSummary | null
    sourceFormat?: DocumentFormat
    showMarkdownOption?: boolean
    showApplyAction?: boolean
    applying?: boolean
    disabled?: boolean
  }>(),
  {
    ruleSummary: null,
    sourceFormat: 'txt',
    showMarkdownOption: false,
    showApplyAction: false,
    applying: false,
    disabled: false,
  },
)

const emit = defineEmits<{
  'update:modelValue': [value: RecognitionSpec]
  change: [value: RecognitionSpec]
  apply: [value: RecognitionSpec]
}>()

const controlsDisabled = computed(() => props.disabled || props.applying)

const form = useRecognitionForm({
  modelValue: toRef(props, 'modelValue'),
  availableRules: toRef(props, 'availableRules'),
  ruleSummary: toRef(props, 'ruleSummary'),
  showApplyAction: toRef(props, 'showApplyAction'),
  applying: toRef(props, 'applying'),
  onUpdate: (next) => emit('update:modelValue', next),
  onChange: (next) => emit('change', next),
  onApply: (next) => emit('apply', next),
})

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
</script>

<template>
  <div class="space-y-4">
    <PanelSection :title="t('steps.recognition.modeLabel')">
      <SegmentedControl
        :model-value="form.activeSpec.value.mode"
        :options="modeOptions"
        :disabled="controlsDisabled"
        :aria-label="t('steps.recognition.modeAria')"
        block
        @update:model-value="form.handleModeChange"
      />
    </PanelSection>

    <PanelSection
      v-if="sourceFormat === 'md' || showMarkdownOption"
      :title="t('steps.recognition.markdownHeadingLabel')"
    >
      <SegmentedControl
        :model-value="form.activeSpec.value.markdownHeadings ?? 'use_source'"
        :options="mdOptions"
        :disabled="controlsDisabled"
        size="xs"
        block
        @update:model-value="form.handleMarkdownModeChange"
      />
    </PanelSection>

    <RecognitionScoreCard
      v-if="form.activeSpec.value.mode === 'auto' && ruleSummary?.winner?.ruleId"
      :rule-summary="ruleSummary"
      :available-rules="availableRules"
    />

    <OptionGroup v-if="form.activeSpec.value.mode === 'manual'">
      <OptionRow :label="t('steps.recognition.customRuleToggle')" :disabled="controlsDisabled">
        <AppSwitch
          size="sm"
          :model-value="form.useCustom.value"
          :disabled="controlsDisabled"
          :aria-label="t('steps.recognition.customRuleToggle')"
          data-testid="rec-custom-toggle"
          @update:model-value="form.handleCustomToggle"
        />
      </OptionRow>

      <OptionRow
        v-if="!form.useCustom.value"
        :label="t('steps.recognition.selectRuleLabel')"
        :disabled="controlsDisabled"
        stacked
      >
        <SelectField
          :model-value="form.selectedRuleId.value"
          :options="ruleOptions"
          :placeholder="t('steps.recognition.selectRulePlaceholder')"
          :disabled="controlsDisabled"
          size="sm"
          class="w-full"
          test-id="rec-rule-select"
          @update:model-value="form.handleRuleChange"
        />
      </OptionRow>

      <template v-else>
        <OptionRow :label="t('steps.recognition.syntaxLabel')" :disabled="controlsDisabled" stacked>
          <SegmentedControl
            :model-value="form.activeSpec.value.custom?.syntax ?? 'template'"
            :options="syntaxOptions"
            :disabled="controlsDisabled"
            size="xs"
            block
            @update:model-value="form.patchCustom({ syntax: $event })"
          />
        </OptionRow>

        <OptionRow
          :label="t('steps.recognition.patternLabel')"
          :disabled="controlsDisabled"
          stacked
        >
          <AppInput
            :model-value="form.activeSpec.value.custom?.pattern ?? ''"
            :disabled="controlsDisabled"
            size="sm"
            mono
            data-testid="rec-custom-pattern"
            :placeholder="
              (form.activeSpec.value.custom?.syntax ?? 'template') === 'regex'
                ? t('steps.recognition.patternPlaceholderRegex')
                : t('steps.recognition.patternPlaceholderTemplate')
            "
            @update:model-value="form.patchCustom({ pattern: String($event) })"
          />
        </OptionRow>
      </template>
    </OptionGroup>

    <div v-if="showApplyAction && form.isDirty.value" class="flex items-center gap-2 pt-1">
      <AppButton
        type="button"
        size="sm"
        class="flex-1"
        :disabled="!form.isDraftValid.value || applying"
        data-testid="rec-apply-btn"
        @click="form.handleApplyDraft"
      >
        <Loader2 v-if="applying" class="size-3.5 motion-safe:animate-spin" aria-hidden="true" />
        <RefreshCw v-else class="size-3.5" aria-hidden="true" />
        <span>
          {{ applying ? t('steps.recognition.applyingBtn') : t('steps.recognition.applyBtn') }}
        </span>
      </AppButton>
      <AppButton
        type="button"
        size="sm"
        variant="ghost"
        :disabled="applying"
        data-testid="rec-reset-btn"
        @click="form.handleResetDraft"
      >
        {{ t('steps.recognition.resetDraftBtn') }}
      </AppButton>
    </div>
  </div>
</template>
