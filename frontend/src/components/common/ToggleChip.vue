<script setup lang="ts">
import type { HTMLAttributes } from 'vue'
import AppToggle from '@/components/base/AppToggle.vue'
import { cn } from '@/lib/utils'

const modelValue = defineModel<boolean>({ default: false })

const props = withDefaults(
  defineProps<{
    label: string
    variant?: 'inline' | 'chip'
    disabled?: boolean
    testId?: string
    class?: HTMLAttributes['class']
  }>(),
  {
    variant: 'inline',
    disabled: false,
    testId: undefined,
    class: undefined,
  },
)
</script>

<template>
  <AppToggle
    v-model="modelValue"
    :disabled="disabled"
    :title="label"
    :aria-label="label"
    :data-testid="testId"
    :data-variant="variant"
    :class="
      cn(
        'inline-flex shrink-0 cursor-pointer items-center justify-center rounded-sm border font-medium whitespace-nowrap transition-[color,background-color,border-color,scale] duration-150 ease-out outline-none select-none focus-visible:ring-2 focus-visible:ring-ring/40 active:scale-[0.96] disabled:pointer-events-none disabled:opacity-45',
        variant === 'inline'
          ? 'size-6 border-transparent bg-transparent text-muted-foreground hover:bg-muted/80 hover:text-foreground data-[state=on]:border-tone-brand-border data-[state=on]:bg-tone-brand-soft data-[state=on]:text-tone-brand-fg'
          : 'h-6.5 gap-1 border-border bg-surface-2/60 px-2 text-micro text-muted-foreground hover:border-border-strong hover:text-foreground data-[state=on]:border-tone-brand-border data-[state=on]:bg-tone-brand-soft data-[state=on]:text-tone-brand-fg',
        props.class,
      )
    "
  >
    <slot>{{ label }}</slot>
  </AppToggle>
</template>
