<script setup lang="ts">
import type { HTMLAttributes } from 'vue'
import { cn } from '@/lib/utils'

const props = defineProps<{
  class?: HTMLAttributes['class']
}>()
</script>

<template>
  <div
    :class="
      cn(
        'flex h-full w-full gap-(--layout-page-gap) overflow-hidden px-(--layout-page-px) pt-(--layout-page-pt) pb-(--layout-page-pb)',
        props.class,
      )
    "
  >
    <div class="flex min-h-0 min-w-0 flex-1 flex-col">
      <slot />
    </div>
    <slot name="rail" />
  </div>
</template>
