<script setup lang="ts">
import { computed } from 'vue'
import { Copy, Save } from '@lucide/vue'
import AppInput from '@/components/base/AppInput.vue'
import AppNumberField from '@/components/base/AppNumberField.vue'
import AppSwitch from '@/components/base/AppSwitch.vue'
import AppButton from '@/components/base/button/AppButton.vue'
import InlineAlert from '@/components/common/InlineAlert.vue'
import OptionGroup from '@/components/common/OptionGroup.vue'
import OptionRow from '@/components/common/OptionRow.vue'
import PanelSection from '@/components/common/PanelSection.vue'
import SegmentedControl from '@/components/common/SegmentedControl.vue'
import SelectField, { type SelectOption } from '@/components/common/SelectField.vue'
import RuleTester from '@/components/presets/RuleTester.vue'
import { usePresetDraft } from '@/composables/usePresetDraft'
import { t } from '@/lib/i18n'
import { getPresetDisplayName } from '@/presentation/task'
import type { PresetItem, PresetRuleLevel, RuleMatchHit } from '@/types/preset'
import type { RuleSyntax } from '@/types/recipe'
import { validatePresetDraft } from '@/validate/preset'

const props = defineProps<{
  item: PresetItem
  runTest: (item: PresetItem, sampleText: string) => Promise<RuleMatchHit[]>
}>()

const emit = defineEmits<{
  save: [draft: PresetItem]
  duplicate: [id: string]
}>()

const draft = usePresetDraft(() => props.item)

const isReadOnly = computed(() => Boolean(draft.value.builtin))
const validationIssue = computed(() => validatePresetDraft(draft.value))

const levelOptions = computed<SelectOption[]>(() => [
  { value: 'part', label: t('workbench.outline.levelPart') },
  { value: 'volume', label: t('workbench.outline.levelVolume') },
  { value: 'chapter', label: t('workbench.outline.levelChapter') },
  { value: 'section', label: t('workbench.outline.levelSection') },
  { value: 'special', label: t('presets.ruleEditor.levelSpecial') },
])

const syntaxOptions = computed(() => [
  { value: 'template' as const, label: t('steps.recognition.syntaxTemplate') },
  { value: 'regex' as const, label: t('steps.recognition.syntaxRegex') },
])

const handleMaxRunes = (val: number | undefined) => {
  if (typeof val !== 'number' || !Number.isFinite(val)) return
  draft.value.maxTitleRunes = Math.min(200, Math.max(10, Math.round(val)))
}
</script>

<template>
  <div class="flex min-h-0 flex-1 flex-col overflow-y-auto bg-surface-0 p-5">
    <div class="mx-auto w-full max-w-2xl space-y-4">
      <div class="flex items-center justify-between gap-3">
        <h3 class="truncate text-body font-semibold text-foreground">
          {{ getPresetDisplayName(draft) }}
        </h3>
        <AppButton
          v-if="isReadOnly"
          size="sm"
          variant="outline"
          data-testid="preset-duplicate-btn"
          @click="emit('duplicate', draft.id)"
        >
          <Copy class="size-3.5" aria-hidden="true" />
          <span>{{ t('presets.duplicateBtn') }}</span>
        </AppButton>
        <AppButton
          v-else
          size="sm"
          :disabled="Boolean(validationIssue)"
          data-testid="preset-save-btn"
          @click="emit('save', draft)"
        >
          <Save class="size-3.5" aria-hidden="true" />
          <span>{{ t('common.save') }}</span>
        </AppButton>
      </div>

      <InlineAlert v-if="isReadOnly" tone="info" :message="t('presets.readOnlyHint')" />

      <PanelSection v-if="!isReadOnly" :title="t('presets.nameLabel')">
        <AppInput
          v-model="draft.name"
          size="sm"
          data-testid="preset-name-input"
          :placeholder="t('presets.namePlaceholder')"
        />
      </PanelSection>

      <OptionGroup>
        <OptionRow :label="t('presets.ruleEditor.levelLabel')" :disabled="isReadOnly">
          <SelectField
            size="sm"
            class="w-40"
            :disabled="isReadOnly"
            :options="levelOptions"
            :model-value="draft.level ?? 'chapter'"
            @update:model-value="draft.level = $event as PresetRuleLevel"
          />
        </OptionRow>

        <OptionRow :label="t('presets.ruleEditor.syntaxLabel')" :disabled="isReadOnly">
          <SegmentedControl
            size="xs"
            :disabled="isReadOnly"
            :options="syntaxOptions"
            :model-value="draft.syntax ?? 'regex'"
            @update:model-value="draft.syntax = $event as RuleSyntax"
          />
        </OptionRow>

        <OptionRow :label="t('presets.ruleEditor.patternLabel')" :disabled="isReadOnly" stacked>
          <AppInput
            v-model="draft.pattern"
            size="sm"
            mono
            :disabled="isReadOnly"
            data-testid="preset-pattern-input"
          />
        </OptionRow>

        <OptionRow :label="t('presets.ruleEditor.exampleLabel')" :disabled="isReadOnly" stacked>
          <AppInput
            v-model="draft.example"
            size="sm"
            :disabled="isReadOnly"
            :placeholder="t('presets.ruleEditor.examplePlaceholder')"
          />
        </OptionRow>

        <OptionRow :label="t('presets.ruleEditor.maxRunesLabel')" :disabled="isReadOnly">
          <AppNumberField
            :min="10"
            :max="200"
            :step="5"
            size="xs"
            class="w-28"
            :disabled="isReadOnly"
            :aria-label="t('presets.ruleEditor.maxRunesLabel')"
            :decrement-label="t('common.decrease')"
            :increment-label="t('common.increase')"
            :model-value="draft.maxTitleRunes ?? 80"
            @update:model-value="handleMaxRunes"
          />
        </OptionRow>

        <OptionRow :label="t('presets.ruleEditor.ignoreCaseLabel')" :disabled="isReadOnly">
          <AppSwitch
            v-model="draft.ignoreCase"
            size="sm"
            :disabled="isReadOnly"
            :aria-label="t('presets.ruleEditor.ignoreCaseLabel')"
          />
        </OptionRow>
      </OptionGroup>

      <RuleTester :item="draft" :run-test="runTest" />
    </div>
  </div>
</template>
