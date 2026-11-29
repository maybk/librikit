<script setup lang="ts">
import type { Component, HTMLAttributes } from 'vue'
import { cn } from '@/lib/utils'

const props = defineProps<{
  icon?: Component
  title: string
  description?: string
  testId?: string
  class?: HTMLAttributes['class']
}>()
</script>

<template>
  <div
    :data-testid="testId"
    :class="
      cn(
        'flex min-h-56 flex-1 flex-col items-center justify-center px-6 py-12 text-center',
        props.class,
      )
    "
  >
    <div
      v-if="icon"
      class="mb-4 flex size-12 items-center justify-center rounded-2xl bg-surface-2/85 text-muted-foreground ring-1 ring-border-subtle"
    >
      <component :is="icon" class="size-5" aria-hidden="true" />
    </div>
    <h3 class="text-body font-semibold text-balance text-foreground">{{ title }}</h3>
    <p
      v-if="description"
      class="mt-1.5 max-w-md text-caption leading-relaxed text-pretty text-muted-foreground"
    >
      {{ description }}
    </p>
    <div v-if="$slots.actions" class="mt-5 flex flex-wrap items-center justify-center gap-2.5">
      <slot name="actions" />
    </div>
  </div>
</template>
