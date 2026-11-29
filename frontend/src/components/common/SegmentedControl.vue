<script setup lang="ts" generic="T extends string">
import type { HTMLAttributes, VNodeChild } from 'vue'
import AppRadioGroup from '@/components/base/AppRadioGroup.vue'
import AppRadioGroupItem from '@/components/base/AppRadioGroupItem.vue'
import { cn } from '@/lib/utils'

export interface SegmentedOption<V extends string = string> {
  value: V
  label: string
  testId?: string
  disabled?: boolean
}

const modelValue = defineModel<T>({ required: true })
const props = withDefaults(
  defineProps<{
    options: ReadonlyArray<SegmentedOption<T>>
    variant?: 'card' | 'primary'
    size?: 'xs' | 'sm' | 'default'
    block?: boolean
    disabled?: boolean
    ariaLabel?: string
    class?: HTMLAttributes['class']
  }>(),
  { variant: 'card', size: 'sm', block: false, disabled: false },
)
defineSlots<{
  option?: (props: { option: SegmentedOption<T>; selected: boolean }) => VNodeChild
}>()

const rootSizeStyles = {
  xs: 'h-7 rounded-md p-0.5 text-micro',
  sm: 'h-8 rounded-md p-0.5 text-caption',
  default: 'h-9 rounded-lg p-1 text-body',
} as const

const itemSizeStyles = {
  xs: 'h-6 rounded-sm px-2 font-medium',
  sm: 'h-7 rounded-sm px-2.5 font-medium',
  default: 'h-7 rounded-sm px-2.5 font-medium',
} as const

const selectedStyles = {
  card: 'data-[state=checked]:bg-card data-[state=checked]:text-foreground data-[state=checked]:shadow-[var(--shadow-card)]',
  primary:
    'data-[state=checked]:bg-primary data-[state=checked]:text-primary-foreground data-[state=checked]:shadow-2xs',
} as const

const selectOption = (value: unknown) => {
  if (props.disabled) return
  const option = props.options.find((item) => item.value === value && !item.disabled)
  if (option) modelValue.value = option.value
}
</script>

<template>
  <AppRadioGroup
    :model-value="modelValue"
    orientation="horizontal"
    :disabled="disabled"
    :aria-disabled="disabled || undefined"
    :aria-label="ariaLabel"
    :class="
      cn(
        'items-center gap-0.5 bg-muted/90 ring-1 ring-black/[0.04] dark:ring-white/[0.06]',
        block ? 'flex w-full' : 'inline-flex shrink-0',
        rootSizeStyles[size],
        props.class,
      )
    "
    @update:model-value="selectOption"
  >
    <AppRadioGroupItem
      v-for="opt in options"
      :key="opt.value"
      :value="opt.value"
      :data-testid="opt.testId"
      :aria-label="opt.label"
      :disabled="opt.disabled"
      :class="
        cn(
          'inline-flex cursor-pointer items-center justify-center gap-1.5 whitespace-nowrap text-muted-foreground transition-[color,background-color,box-shadow,scale] duration-150 ease-out outline-none select-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/50 active:data-[state=unchecked]:scale-[0.96] disabled:cursor-not-allowed disabled:opacity-50',
          block && 'min-w-0 flex-1 truncate',
          itemSizeStyles[size],
          selectedStyles[variant],
        )
      "
    >
      <slot name="option" :option="opt" :selected="modelValue === opt.value">{{ opt.label }}</slot>
    </AppRadioGroupItem>
  </AppRadioGroup>
</template>
