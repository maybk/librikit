<script setup lang="ts">
import type { HTMLAttributes } from 'vue'
import AppCard from '@/components/base/card/AppCard.vue'
import { cn } from '@/lib/utils'

const props = defineProps<{
  title?: string
  class?: HTMLAttributes['class']
  headerClass?: HTMLAttributes['class']
  bodyClass?: HTMLAttributes['class']
  footerClass?: HTMLAttributes['class']
}>()
</script>

<template>
  <AppCard
    as="aside"
    padding="none"
    :class="
      cn('flex min-h-0 w-(--layout-rail-width) shrink-0 flex-col overflow-hidden', props.class)
    "
  >
    <header
      v-if="props.title || $slots.header || $slots['header-actions']"
      :class="
        cn(
          'flex shrink-0 items-center justify-between gap-2 border-b border-border-subtle px-4 py-3',
          props.headerClass,
        )
      "
    >
      <slot name="header">
        <h3 class="truncate text-body font-semibold text-foreground">{{ props.title }}</h3>
      </slot>
      <div v-if="$slots['header-actions']" class="flex shrink-0 items-center gap-1">
        <slot name="header-actions" />
      </div>
    </header>

    <div :class="cn('min-h-0 flex-1 overflow-y-auto p-4', props.bodyClass)">
      <slot />
    </div>

    <footer
      v-if="$slots.footer"
      :class="cn('shrink-0 border-t border-border-subtle p-4', props.footerClass)"
    >
      <slot name="footer" />
    </footer>
  </AppCard>
</template>
