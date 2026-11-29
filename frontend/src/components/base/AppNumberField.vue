<script setup lang="ts">
import type { NumberFieldRootEmits, NumberFieldRootProps } from 'reka-ui'
import type { HTMLAttributes } from 'vue'
import { computed } from 'vue'
import { reactiveOmit } from '@vueuse/core'
import { Minus, Plus } from '@lucide/vue'
import {
  NumberFieldDecrement,
  NumberFieldIncrement,
  NumberFieldInput,
  NumberFieldRoot,
  useForwardExpose,
  useForwardPropsEmits,
} from 'reka-ui'
import { cn } from '@/lib/utils'

export type AppNumberFieldSize = 'xs' | 'sm' | 'default'

defineOptions({
  inheritAttrs: false,
})

const props = withDefaults(
  defineProps<
    NumberFieldRootProps & {
      size?: AppNumberFieldSize
      ariaLabel?: string
      decrementLabel?: string
      incrementLabel?: string
      testId?: string
      class?: HTMLAttributes['class']
      inputClass?: HTMLAttributes['class']
    }
  >(),
  {
    size: 'sm',
    stepSnapping: false,
    disableWheelChange: true,
    ariaLabel: undefined,
    decrementLabel: 'Decrease',
    incrementLabel: 'Increase',
    testId: undefined,
    class: undefined,
    inputClass: undefined,
  },
)

const emits = defineEmits<NumberFieldRootEmits>()

const delegatedProps = reactiveOmit(
  props,
  'size',
  'ariaLabel',
  'decrementLabel',
  'incrementLabel',
  'testId',
  'class',
  'inputClass',
)
const forwarded = useForwardPropsEmits(delegatedProps, emits)
const { forwardRef } = useForwardExpose()

const rootSizeClass = computed(() => {
  if (props.size === 'xs') return 'h-7 rounded-md text-caption'
  if (props.size === 'default') return 'h-9 rounded-md text-body'
  return 'h-8 rounded-md text-caption'
})

const stepperClass = computed(() => {
  const width = props.size === 'xs' ? 'w-6' : props.size === 'default' ? 'w-8' : 'w-7'
  return cn(
    'inline-flex h-full shrink-0 cursor-pointer items-center justify-center text-muted-foreground transition-[color,background-color] duration-120 select-none hover:bg-muted/75 hover:text-foreground active:bg-muted disabled:pointer-events-none disabled:opacity-30',
    width,
  )
})
</script>

<template>
  <NumberFieldRoot
    :ref="forwardRef"
    data-slot="number-field"
    :data-size="size"
    v-bind="forwarded"
    :class="
      cn(
        'inline-flex items-center overflow-hidden border border-input bg-card text-foreground shadow-[var(--shadow-control)] transition-[border-color,box-shadow,background-color] duration-150 focus-within:border-ring focus-within:ring-3 focus-within:ring-ring/20 data-[disabled]:pointer-events-none data-[disabled]:opacity-50 dark:bg-background/55 dark:focus-within:bg-card',
        rootSizeClass,
        props.class,
      )
    "
  >
    <NumberFieldDecrement
      data-slot="number-field-decrement"
      :aria-label="decrementLabel"
      :class="cn(stepperClass, 'border-r border-border-subtle')"
    >
      <Minus class="size-3" aria-hidden="true" />
    </NumberFieldDecrement>

    <NumberFieldInput
      data-slot="number-field-input"
      v-bind="$attrs"
      :data-testid="testId"
      :aria-label="ariaLabel"
      :class="
        cn(
          'h-full min-w-0 flex-1 bg-transparent px-1.5 text-center font-mono text-inherit tabular-nums outline-none',
          props.inputClass,
        )
      "
    />

    <NumberFieldIncrement
      data-slot="number-field-increment"
      :aria-label="incrementLabel"
      :class="cn(stepperClass, 'border-l border-border-subtle')"
    >
      <Plus class="size-3" aria-hidden="true" />
    </NumberFieldIncrement>
  </NumberFieldRoot>
</template>
