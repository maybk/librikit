<script setup lang="ts">
import type { HTMLAttributes } from 'vue'
import { cn } from '@/lib/utils'

const props = withDefaults(
  defineProps<{
    selected?: boolean
    interactive?: boolean
    compact?: boolean
    testId?: string
    class?: HTMLAttributes['class']
  }>(),
  {
    selected: false,
    interactive: false,
    compact: false,
    testId: undefined,
    class: undefined,
  },
)
</script>

<template>
  <div
    data-slot="list-item"
    :data-testid="testId"
    :data-selected="selected ? 'true' : undefined"
    :class="
      cn(
        'group flex items-center gap-2.5 rounded-lg border text-caption transition-[color,background-color,border-color] duration-150',
        compact ? 'px-2.5 py-2' : 'px-3 py-2',
        selected
          ? 'border-tone-brand-border bg-tone-brand-soft/45'
          : interactive
            ? 'border-border bg-card hover:border-border-strong hover:bg-muted/35'
            : 'border-border bg-card',
        props.class,
      )
    "
  >
    <div v-if="$slots.leading" class="flex shrink-0 items-center gap-1.5">
      <slot name="leading" />
    </div>

    <div class="min-w-0 flex-1">
      <slot />
    </div>

    <div v-if="$slots.meta" class="flex shrink-0 items-center gap-2">
      <slot name="meta" />
    </div>

    <div v-if="$slots.actions" class="flex shrink-0 items-center gap-1">
      <slot name="actions" />
    </div>
  </div>
</template>
