<script setup lang="ts">
import type { HTMLAttributes } from 'vue'
import AppCard from '@/components/base/card/AppCard.vue'
import { cn } from '@/lib/utils'

const props = defineProps<{
  page?: boolean
  hideToolbar?: boolean
  class?: HTMLAttributes['class']
  toolbarClass?: HTMLAttributes['class']
  bodyClass?: HTMLAttributes['class']
}>()
</script>

<template>
  <section
    :class="
      cn(
        'flex min-h-0 flex-1 flex-col gap-3',
        props.page &&
          'h-full min-w-0 overflow-hidden px-(--layout-page-px) pt-(--layout-page-pt) pb-(--layout-page-pb)',
        props.class,
      )
    "
  >
    <div
      v-if="$slots.toolbar && !hideToolbar"
      :class="
        cn(
          'flex min-h-8 shrink-0 flex-wrap items-center justify-between gap-2.5',
          props.toolbarClass,
        )
      "
    >
      <slot name="toolbar" />
    </div>
    <AppCard
      padding="none"
      :class="cn('flex min-h-0 flex-1 flex-col overflow-hidden', props.bodyClass)"
    >
      <slot />
    </AppCard>
  </section>
</template>
