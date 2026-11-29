<script setup lang="ts">
import type { HTMLAttributes } from 'vue'
import { cn } from '@/lib/utils'

const props = withDefaults(
  defineProps<{
    inset?: boolean
    divided?: boolean
    class?: HTMLAttributes['class']
  }>(),
  {
    inset: false,
    divided: true,
    class: undefined,
  },
)
</script>

<template>
  <div
    data-slot="option-group"
    :data-inset="inset ? 'true' : undefined"
    :class="
      cn(
        'overflow-hidden rounded-lg border',
        inset
          ? 'border-border-subtle bg-surface-2/60'
          : 'border-border bg-card shadow-[var(--shadow-control)]',
        divided && 'divide-y divide-border-subtle',
        props.class,
      )
    "
  >
    <slot />
  </div>
</template>
