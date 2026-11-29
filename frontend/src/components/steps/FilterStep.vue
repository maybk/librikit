<script setup lang="ts">
import { computed } from 'vue'
import { Plus } from '@lucide/vue'
import AppSwitch from '@/components/base/AppSwitch.vue'
import AppButton from '@/components/base/button/AppButton.vue'
import OptionGroup from '@/components/common/OptionGroup.vue'
import OptionRow from '@/components/common/OptionRow.vue'
import PanelSection from '@/components/common/PanelSection.vue'
import SegmentedControl from '@/components/common/SegmentedControl.vue'
import FilterConditionRow from '@/components/steps/FilterConditionRow.vue'
import { useDebouncedRecompute } from '@/composables/useDebouncedRecompute'
import { t } from '@/lib/i18n'
import type { FilterCondition, FilterOperator, FilterSpec } from '@/types/recipe'
import { MAX_FILTER_CONDITIONS } from '@/validate/recipe'

const props = withDefaults(
  defineProps<{
    modelValue?: FilterSpec | null
    disabled?: boolean
  }>(),
  { modelValue: null, disabled: false },
)

const emit = defineEmits<{
  'update:modelValue': [value: FilterSpec | null]
  change: [value: FilterSpec | null]
}>()

let pending: FilterSpec | null | undefined
const { trigger: triggerDebounced, cancel: cancelDebounced } = useDebouncedRecompute(() => {
  if (pending !== undefined) {
    emit('change', pending)
    pending = undefined
  }
}, 300)

const emitFilter = (next: FilterSpec | null, debounced = false) => {
  emit('update:modelValue', next)
  if (debounced) {
    pending = next
    triggerDebounced()
  } else {
    cancelDebounced()
    pending = undefined
    emit('change', next)
  }
}

const enabled = computed(() => Boolean(props.modelValue))
const canAddCondition = computed(
  () => (props.modelValue?.conditions.length ?? 0) < MAX_FILTER_CONDITIONS,
)

const operatorOptions = computed(() => [
  { value: 'AND' as const, label: t('steps.filter.operatorAnd') },
  { value: 'OR' as const, label: t('steps.filter.operatorOr') },
])

const handleToggle = (on: boolean) => {
  if (!on) {
    emitFilter(null)
    return
  }
  emitFilter({
    operator: 'AND',
    conditions: [{ match: 'contains', scope: 'title', keyword: '' }],
  })
}

const handleOperatorChange = (operator: FilterOperator) => {
  if (!props.modelValue) return
  emitFilter({ ...props.modelValue, operator })
}

const handleUpdateCondition = (index: number, nextCond: FilterCondition) => {
  if (!props.modelValue) return
  const conditions = props.modelValue.conditions.map((item, i) => (i === index ? nextCond : item))
  emitFilter({ ...props.modelValue, conditions }, true)
}

const handleAddCondition = () => {
  const base = props.modelValue ?? { operator: 'AND' as const, conditions: [] }
  if (base.conditions.length >= MAX_FILTER_CONDITIONS) return
  emitFilter({
    ...base,
    conditions: [...base.conditions, { match: 'contains', scope: 'title', keyword: '' }],
  })
}

const handleRemoveCondition = (index: number) => {
  if (!props.modelValue) return
  const conditions = props.modelValue.conditions.filter((_, i) => i !== index)
  emitFilter(conditions.length > 0 ? { ...props.modelValue, conditions } : null)
}
</script>

<template>
  <div class="space-y-4">
    <OptionGroup>
      <OptionRow
        :label="t('steps.filter.enableLabel')"
        :description="t('steps.filter.enableHelp')"
        :disabled="disabled"
      >
        <AppSwitch
          size="sm"
          :disabled="disabled"
          :model-value="enabled"
          :aria-label="t('steps.filter.enableLabel')"
          data-testid="filter-enable-switch"
          @update:model-value="handleToggle"
        />
      </OptionRow>
    </OptionGroup>

    <template v-if="modelValue">
      <PanelSection :title="t('steps.filter.operatorLabel')">
        <SegmentedControl
          :model-value="modelValue.operator"
          :options="operatorOptions"
          :disabled="disabled"
          size="xs"
          block
          @update:model-value="handleOperatorChange"
        />
      </PanelSection>

      <PanelSection :title="t('steps.filter.conditionsLabel')">
        <div class="space-y-2">
          <FilterConditionRow
            v-for="(cond, idx) in modelValue.conditions"
            :key="idx"
            :condition="cond"
            :disabled="disabled"
            @update:condition="handleUpdateCondition(idx, $event)"
            @remove="handleRemoveCondition(idx)"
          />
        </div>

        <AppButton
          type="button"
          variant="outline"
          size="sm"
          :disabled="disabled || !canAddCondition"
          class="w-full"
          data-testid="filter-add-condition"
          @click="handleAddCondition"
        >
          <Plus class="size-3.5" aria-hidden="true" />
          <span>{{ t('steps.filter.addConditionBtn') }}</span>
        </AppButton>
      </PanelSection>
    </template>
  </div>
</template>
