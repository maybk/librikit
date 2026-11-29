<script setup lang="ts">
import type { HTMLAttributes } from 'vue'
import { reactiveOmit } from '@vueuse/core'
import { cva } from 'class-variance-authority'
import { useForwardExpose, useForwardPropsEmits } from 'reka-ui'
import { Input } from '@/components/ui/input'
import { cn } from '@/lib/utils'

export type AppInputSize = 'default' | 'sm'

const inputVariants = cva(
  'w-full min-w-0 rounded-lg border border-input bg-card text-foreground shadow-[var(--shadow-control)] transition-[border-color,box-shadow,background-color] duration-150 outline-none placeholder:text-caption placeholder:font-normal placeholder:text-muted-foreground/55 focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/20 disabled:pointer-events-none disabled:cursor-not-allowed disabled:bg-card disabled:opacity-50 dark:bg-background/55 dark:focus-visible:bg-card dark:disabled:bg-background/55',
  {
    variants: {
      size: {
        default: 'h-9 px-3 py-1.5',
        sm: 'h-8 px-2.5 py-1',
      },
      mono: {
        true: 'font-mono text-caption md:text-caption',
        false: '',
      },
    },
    compoundVariants: [
      { size: 'default', mono: false, class: 'text-body md:text-body' },
      { size: 'sm', mono: false, class: 'text-caption md:text-caption' },
    ],
    defaultVariants: {
      size: 'default',
      mono: false,
    },
  },
)

const props = withDefaults(
  defineProps<{
    defaultValue?: string | number
    modelValue?: string | number
    size?: AppInputSize
    mono?: boolean
    class?: HTMLAttributes['class']
  }>(),
  {
    defaultValue: undefined,
    modelValue: undefined,
    size: 'default',
    mono: false,
    class: undefined,
  },
)
const emit = defineEmits<{ 'update:modelValue': [value: string | number] }>()
const forwarded = useForwardPropsEmits(reactiveOmit(props, 'class', 'size', 'mono'), emit)
const { forwardRef } = useForwardExpose()
</script>

<template>
  <Input
    :ref="forwardRef"
    :data-size="props.size"
    :data-mono="props.mono ? 'true' : undefined"
    :spellcheck="props.mono ? false : undefined"
    :autocorrect="props.mono ? 'off' : undefined"
    :autocapitalize="props.mono ? 'off' : undefined"
    v-bind="forwarded"
    :class="cn(inputVariants({ size: props.size, mono: props.mono }), props.class)"
  >
    <slot />
  </Input>
</template>
