<script setup lang="ts">
import { computed, type HTMLAttributes } from 'vue'
import AppSelectContent from '@/components/base/AppSelectContent.vue'
import AppSelectItem from '@/components/base/AppSelectItem.vue'
import AppSelectTrigger, {
  type AppSelectSize,
  type AppSelectVariant,
} from '@/components/base/AppSelectTrigger.vue'
import { Select, SelectValue } from '@/components/ui/select'
import { t } from '@/lib/i18n'

export interface SelectOption {
  value: string
  label: string
  disabled?: boolean
}

const EMPTY_SENTINEL = '__LIBRIKIT_EMPTY__'

defineOptions({
  inheritAttrs: false,
})

const modelValue = defineModel<string>({ default: '' })

const props = withDefaults(
  defineProps<{
    options: readonly SelectOption[]
    placeholder?: string
    disabled?: boolean
    size?: AppSelectSize
    variant?: AppSelectVariant
    ariaLabel?: string
    testId?: string
    class?: HTMLAttributes['class']
    contentClass?: HTMLAttributes['class']
  }>(),
  {
    placeholder: undefined,
    disabled: false,
    size: 'default',
    variant: 'default',
    ariaLabel: undefined,
    testId: undefined,
    class: undefined,
    contentClass: undefined,
  },
)

const resolvedPlaceholder = computed(() => props.placeholder ?? t('common.selectPlaceholder'))

const internalValue = computed<string>({
  get() {
    return modelValue.value === '' ? EMPTY_SENTINEL : (modelValue.value ?? EMPTY_SENTINEL)
  },
  set(val: string) {
    modelValue.value = val === EMPTY_SENTINEL ? '' : val
  },
})

const normalizedOptions = computed(() =>
  props.options.map((opt) => ({
    ...opt,
    internalValue: opt.value === '' ? EMPTY_SENTINEL : opt.value,
  })),
)

const selectedOption = computed(() =>
  props.options.find((opt) => opt.value === (modelValue.value ?? '')),
)

const selectedLabel = computed(() =>
  selectedOption.value ? selectedOption.value.label : resolvedPlaceholder.value,
)
</script>

<template>
  <Select v-model="internalValue" :disabled="disabled">
    <AppSelectTrigger
      v-bind="$attrs"
      :size="size"
      :variant="variant"
      :aria-label="ariaLabel"
      :class="props.class"
    >
      <template v-if="$slots.prefix" #prefix>
        <slot name="prefix" />
      </template>
      <SelectValue :placeholder="resolvedPlaceholder" class="min-w-0 truncate">
        <span
          data-slot="select-value-label"
          :title="selectedOption ? selectedLabel : undefined"
          :class="['block truncate', !selectedOption && 'font-normal text-muted-foreground/75']"
        >
          {{ selectedLabel }}
        </span>
      </SelectValue>
    </AppSelectTrigger>

    <AppSelectContent :class="props.contentClass">
      <AppSelectItem
        v-for="opt in normalizedOptions"
        :key="opt.internalValue"
        :value="opt.internalValue"
        :disabled="opt.disabled"
      >
        {{ opt.label }}
      </AppSelectItem>
    </AppSelectContent>
  </Select>

  <select
    v-if="testId"
    :data-testid="testId"
    :value="modelValue"
    :disabled="disabled"
    tabindex="-1"
    aria-hidden="true"
    class="sr-only"
    @change="modelValue = ($event.target as HTMLSelectElement).value"
  >
    <option v-for="opt in options" :key="opt.value" :value="opt.value" :disabled="opt.disabled">
      {{ opt.label }}
    </option>
  </select>
</template>
