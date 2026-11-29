<script setup lang="ts">
import { computed } from 'vue'
import { CaseSensitive, Regex, Trash2, WholeWord } from '@lucide/vue'
import AppInput from '@/components/base/AppInput.vue'
import AppButton from '@/components/base/button/AppButton.vue'
import OptionGroup from '@/components/common/OptionGroup.vue'
import SelectField, { type SelectOption } from '@/components/common/SelectField.vue'
import ToggleChip from '@/components/common/ToggleChip.vue'
import { t } from '@/lib/i18n'
import type { FilterCondition, FilterMatch, FilterScope } from '@/types/recipe'

const props = withDefaults(
  defineProps<{
    condition: FilterCondition
    disabled?: boolean
  }>(),
  { disabled: false },
)

const emit = defineEmits<{
  'update:condition': [value: FilterCondition]
  remove: []
}>()

const matchOptions = computed<SelectOption[]>(() => [
  { value: 'contains', label: t('steps.filter.matchContains') },
  { value: 'not_contains', label: t('steps.filter.matchNotContains') },
])

const scopeOptions = computed<SelectOption[]>(() => [
  { value: 'title', label: t('steps.filter.scopeTitle') },
  { value: 'body', label: t('steps.filter.scopeBody') },
  { value: 'all', label: t('steps.filter.scopeAll') },
])

const patch = (next: Partial<FilterCondition>) => {
  emit('update:condition', { ...props.condition, ...next })
}
</script>

<template>
  <OptionGroup :divided="false" class="space-y-2 p-2.5">
    <div class="flex items-center gap-1.5">
      <SelectField
        size="sm"
        class="w-24"
        :disabled="disabled"
        :options="matchOptions"
        :model-value="condition.match"
        @update:model-value="patch({ match: $event as FilterMatch })"
      />
      <SelectField
        size="sm"
        class="flex-1"
        :disabled="disabled"
        :options="scopeOptions"
        :model-value="condition.scope"
        @update:model-value="patch({ scope: $event as FilterScope })"
      />
      <AppButton
        type="button"
        variant="ghost"
        size="icon-xs"
        :disabled="disabled"
        :aria-label="t('steps.filter.removeConditionAria')"
        @click="emit('remove')"
      >
        <Trash2 class="size-3.5" aria-hidden="true" />
      </AppButton>
    </div>

    <div class="relative flex items-center">
      <AppInput
        size="sm"
        :mono="condition.regex"
        :disabled="disabled"
        class="pr-22"
        :placeholder="t('steps.filter.keywordPlaceholder')"
        :model-value="condition.keyword"
        @update:model-value="patch({ keyword: String($event) })"
      />
      <div class="absolute right-1 flex items-center gap-0.5">
        <ToggleChip
          :model-value="Boolean(condition.regex)"
          :label="t('steps.filter.regexFlag')"
          :disabled="disabled"
          @update:model-value="patch({ regex: $event })"
        >
          <Regex class="size-3.5" aria-hidden="true" />
        </ToggleChip>
        <ToggleChip
          :model-value="Boolean(condition.caseSensitive)"
          :label="t('steps.filter.caseFlag')"
          :disabled="disabled"
          @update:model-value="patch({ caseSensitive: $event })"
        >
          <CaseSensitive class="size-3.5" aria-hidden="true" />
        </ToggleChip>
        <ToggleChip
          :model-value="Boolean(condition.wholeWord)"
          :label="t('steps.filter.wholeWordFlag')"
          :disabled="disabled"
          @update:model-value="patch({ wholeWord: $event })"
        >
          <WholeWord class="size-3.5" aria-hidden="true" />
        </ToggleChip>
      </div>
    </div>
  </OptionGroup>
</template>
