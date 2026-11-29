<script setup lang="ts">
import { computed, ref } from 'vue'
import { Copy, Save } from '@lucide/vue'
import AppInput from '@/components/base/AppInput.vue'
import AppTabs from '@/components/base/AppTabs.vue'
import AppTabsContent from '@/components/base/AppTabsContent.vue'
import AppButton from '@/components/base/button/AppButton.vue'
import InlineAlert from '@/components/common/InlineAlert.vue'
import PanelSection from '@/components/common/PanelSection.vue'
import StepTabs from '@/components/common/StepTabs.vue'
import CleanStep from '@/components/steps/CleanStep.vue'
import FilterStep from '@/components/steps/FilterStep.vue'
import OutputStep from '@/components/steps/OutputStep.vue'
import RecognitionStep from '@/components/steps/RecognitionStep.vue'
import SplitStep from '@/components/steps/SplitStep.vue'
import { usePresetDraft } from '@/composables/usePresetDraft'
import { createDefaultRecipe } from '@/domain/workbench'
import { t } from '@/lib/i18n'
import { buildRecipeStepTabs, getPresetDisplayName } from '@/presentation/task'
import type { PresetItem } from '@/types/preset'
import type { BuiltinCleanDef } from '@/types/workbench'
import { deepClone } from '@/utils/clone'
import { validatePresetDraft } from '@/validate/preset'
import { validateRecipeDraft } from '@/validate/recipe'

const props = defineProps<{
  item: PresetItem
  rules: readonly PresetItem[]
  cleansets: readonly PresetItem[]
  namingPresets: readonly PresetItem[]
  builtinCleanDefs: readonly BuiltinCleanDef[]
}>()

const emit = defineEmits<{
  save: [draft: PresetItem]
  duplicate: [id: string]
  'pick-directory': [onPicked: (path: string) => void]
}>()

const normalizeDraft = (item: PresetItem): PresetItem => {
  const copy = deepClone(item)
  const def = createDefaultRecipe()
  copy.recognition = copy.recognition ?? def.recognition
  copy.clean = copy.clean ?? def.clean
  copy.split = copy.split ?? def.split
  copy.output = copy.output ?? def.output
  return copy
}

const draft = usePresetDraft(() => props.item, normalizeDraft)
const stepTab = ref('recognition')

const isReadOnly = computed(() => Boolean(draft.value.builtin))
const validationIssue = computed(() => {
  const presetIssue = validatePresetDraft(draft.value)
  if (presetIssue) return presetIssue
  const item = draft.value
  if (!item.recognition || !item.clean || !item.split || !item.output) return null
  return validateRecipeDraft({
    version: 1,
    recognition: item.recognition,
    clean: item.clean,
    filter: item.filter ?? null,
    split: item.split,
    output: item.output,
  })
})

const stepItems = computed(() => buildRecipeStepTabs(draft.value))

const handlePickDir = () => {
  emit('pick-directory', (path) => {
    if (!draft.value.output) return
    draft.value.output = {
      ...draft.value.output,
      location: { ...draft.value.output.location, mode: 'custom', path },
    }
  })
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
          @click="emit('duplicate', draft.id)"
        >
          <Copy class="size-3.5" aria-hidden="true" />
          <span>{{ t('presets.duplicateBtn') }}</span>
        </AppButton>
        <AppButton
          v-else
          size="sm"
          :disabled="Boolean(validationIssue)"
          data-testid="preset-recipe-save-btn"
          @click="emit('save', draft)"
        >
          <Save class="size-3.5" aria-hidden="true" />
          <span>{{ t('common.save') }}</span>
        </AppButton>
      </div>

      <InlineAlert v-if="isReadOnly" tone="info" :message="t('presets.readOnlyHint')" />

      <InlineAlert
        v-if="draft.brokenRefs && draft.brokenRefs.length > 0"
        tone="danger"
        :message="t('presets.brokenRefsWarning', { refs: draft.brokenRefs.join(', ') })"
      />

      <PanelSection v-if="!isReadOnly" :title="t('presets.nameLabel')">
        <AppInput v-model="draft.name" size="sm" :placeholder="t('presets.namePlaceholder')" />
      </PanelSection>

      <AppTabs v-model="stepTab" class="space-y-4">
        <StepTabs :items="stepItems" class="rounded-t-lg border-x border-t border-border bg-card" />

        <AppTabsContent value="recognition">
          <RecognitionStep
            :model-value="draft.recognition!"
            :available-rules="rules"
            show-markdown-option
            :disabled="isReadOnly"
            @update:model-value="draft.recognition = $event"
          />
        </AppTabsContent>

        <AppTabsContent value="clean">
          <CleanStep
            :model-value="draft.clean!"
            :builtin-defs="builtinCleanDefs"
            :cleansets="cleansets"
            :disabled="isReadOnly"
            @update:model-value="draft.clean = $event"
          />
        </AppTabsContent>

        <AppTabsContent value="filter">
          <FilterStep
            :model-value="draft.filter"
            :disabled="isReadOnly"
            @update:model-value="draft.filter = $event"
          />
        </AppTabsContent>

        <AppTabsContent value="split">
          <SplitStep
            :model-value="draft.split!"
            :disabled="isReadOnly"
            @update:model-value="draft.split = $event"
          />
        </AppTabsContent>

        <AppTabsContent value="output">
          <OutputStep
            :model-value="draft.output!"
            :naming-presets="namingPresets"
            :split-mode="draft.split?.mode"
            :split-spec="draft.split"
            :disabled="isReadOnly"
            @update:model-value="draft.output = $event"
            @pick-directory="handlePickDir"
          />
        </AppTabsContent>
      </AppTabs>
    </div>
  </div>
</template>
