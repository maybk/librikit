<script setup lang="ts">
import type { SelectTriggerProps } from 'reka-ui'
import type { HTMLAttributes } from 'vue'
import { computed } from 'vue'
import { reactiveOmit } from '@vueuse/core'
import { ChevronDown } from '@lucide/vue'
import { SelectIcon, SelectTrigger, useForwardExpose, useForwardProps } from 'reka-ui'
import { cn } from '@/lib/utils'

export type AppSelectSize = 'default' | 'md' | 'sm'
export type AppSelectVariant = 'default' | 'ghost' | 'pill'

const props = withDefaults(
  defineProps<
    SelectTriggerProps & {
      class?: HTMLAttributes['class']
      size?: AppSelectSize
      variant?: AppSelectVariant
    }
  >(),
  {
    size: 'default',
    variant: 'default',
  },
)

const delegatedProps = reactiveOmit(props, 'class', 'size', 'variant')
const forwarded = useForwardProps(delegatedProps)
const { forwardRef } = useForwardExpose()

const isSmall = computed(() => props.size === 'sm')

const triggerClasses = computed(() => {
  const sizeClass = isSmall.value ? 'h-8 px-2.5 text-caption' : 'h-9 px-3 text-body'
  const variantClass =
    props.variant === 'ghost'
      ? 'rounded-md border border-transparent bg-transparent px-1.5 shadow-none hover:bg-muted/60 focus-visible:ring-2 focus-visible:ring-ring/40'
      : props.variant === 'pill'
        ? 'h-8 rounded-full border border-tone-brand-border/60 bg-tone-brand-soft px-3 text-caption font-semibold text-tone-brand-fg hover:bg-tone-brand-border/45 focus-visible:ring-2 focus-visible:ring-ring/40'
        : 'rounded-lg border border-input bg-card text-foreground shadow-[var(--shadow-control)] hover:border-border focus-visible:border-ring focus-visible:ring-3 focus-visible:ring-ring/20 dark:bg-background/55 dark:focus-visible:bg-card'

  return cn(
    'group/select-trigger inline-flex cursor-pointer items-center justify-between gap-2 font-medium whitespace-nowrap transition-[border-color,box-shadow,background-color,color] duration-150 outline-none select-none disabled:pointer-events-none disabled:cursor-not-allowed disabled:opacity-50',
    sizeClass,
    variantClass,
    props.class,
  )
})
</script>

<template>
  <SelectTrigger
    :ref="forwardRef"
    data-slot="select-trigger"
    :data-size="isSmall ? 'sm' : 'default'"
    :data-variant="variant"
    v-bind="forwarded"
    :class="triggerClasses"
  >
    <span class="flex min-w-0 flex-1 items-center gap-1.5 overflow-hidden">
      <slot name="prefix" />
      <slot />
    </span>
    <SelectIcon as-child>
      <ChevronDown
        class="size-3.5 shrink-0 opacity-65 transition-transform duration-150 group-data-[state=open]/select-trigger:rotate-180"
      />
    </SelectIcon>
  </SelectTrigger>
</template>
