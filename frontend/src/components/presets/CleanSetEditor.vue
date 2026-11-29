<script setup lang="ts">
import { computed } from 'vue'
import { Copy, Save } from '@lucide/vue'
import AppInput from '@/components/base/AppInput.vue'
import AppButton from '@/components/base/button/AppButton.vue'
import InlineAlert from '@/components/common/InlineAlert.vue'
import PanelSection from '@/components/common/PanelSection.vue'
import CleanStep from '@/components/steps/CleanStep.vue'
import { usePresetDraft } from '@/composables/usePresetDraft'
import { t } from '@/lib/i18n'
import { getPresetDisplayName } from '@/presentation/task'
import type { PresetItem } from '@/types/preset'
import type { BuiltinCleanDef } from '@/types/workbench'
import { validatePresetDraft } from '@/validate/preset'

const props = defineProps<{
  item: PresetItem
  builtinCleanDefs: readonly BuiltinCleanDef[]
}>()

const emit = defineEmits<{
  save: [draft: PresetItem]
  duplicate: [id: string]
}>()

const draft = usePresetDraft(() => props.item)

const isReadOnly = computed(() => Boolean(draft.value.builtin))
const validationIssue = computed(() => validatePresetDraft(draft.value))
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
          @click="emit('save', draft)"
        >
          <Save class="size-3.5" aria-hidden="true" />
          <span>{{ t('common.save') }}</span>
        </AppButton>
      </div>

      <InlineAlert v-if="isReadOnly" tone="info" :message="t('presets.readOnlyHint')" />

      <PanelSection v-if="!isReadOnly" :title="t('presets.nameLabel')">
        <AppInput v-model="draft.name" size="sm" :placeholder="t('presets.namePlaceholder')" />
      </PanelSection>

      <CleanStep
        :model-value="{ rules: draft.rules ?? [] }"
        :builtin-defs="builtinCleanDefs"
        :show-preset-picker="false"
        :disabled="isReadOnly"
        @update:model-value="draft.rules = $event.rules"
      />
    </div>
  </div>
</template>
