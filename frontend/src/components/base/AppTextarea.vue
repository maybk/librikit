<script setup lang="ts">
import type { HTMLAttributes } from 'vue'
import { reactiveOmit } from '@vueuse/core'
import { cva } from 'class-variance-authority'
import { useForwardExpose, useForwardPropsEmits } from 'reka-ui'
import { Textarea } from '@/components/ui/textarea'
import { cn } from '@/lib/utils'

export type AppTextareaResize = 'vertical' | 'none'

const textareaVariants = cva(
  'block field-sizing-fixed min-h-0 w-full min-w-0 overflow-y-auto rounded-lg border border-input bg-card px-3 py-2 leading-relaxed text-foreground shadow-[var(--shadow-control)] transition-[border-color,box-shadow,background-color] duration-150 outline-none placeholder:text-caption placeholder:font-normal placeholder:text-muted-foreground/55 focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/20 disabled:pointer-events-none disabled:cursor-not-allowed disabled:bg-card disabled:opacity-50 dark:bg-background/55 dark:focus-visible:bg-card dark:disabled:bg-background/55',
  {
    variants: {
      mono: {
        true: 'font-mono text-caption md:text-caption',
        false: 'text-body md:text-body',
      },
      resize: {
        vertical: 'resize-y',
        none: 'resize-none',
      },
    },
    defaultVariants: {
      mono: false,
      resize: 'vertical',
    },
  },
)

const props = withDefaults(
  defineProps<{
    defaultValue?: string | number
    modelValue?: string | number
    mono?: boolean
    resize?: AppTextareaResize
    class?: HTMLAttributes['class']
  }>(),
  {
    defaultValue: undefined,
    modelValue: undefined,
    mono: false,
    resize: 'vertical',
    class: undefined,
  },
)
const emit = defineEmits<{ 'update:modelValue': [value: string | number] }>()
const forwarded = useForwardPropsEmits(reactiveOmit(props, 'class', 'mono', 'resize'), emit)
const { forwardRef } = useForwardExpose()
</script>

<template>
  <Textarea
    :ref="forwardRef"
    :data-mono="props.mono ? 'true' : undefined"
    :data-resize="props.resize"
    spellcheck="false"
    :autocorrect="props.mono ? 'off' : undefined"
    :autocapitalize="props.mono ? 'off' : undefined"
    v-bind="forwarded"
    :class="cn(textareaVariants({ mono: props.mono, resize: props.resize }), props.class)"
  >
    <slot />
  </Textarea>
</template>
