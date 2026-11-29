<script setup lang="ts">
import type { HTMLAttributes } from 'vue'
import HelpTip from '@/components/common/HelpTip.vue'
import { cn } from '@/lib/utils'

const props = defineProps<{
  title: string
  description?: string
  helpText?: string
  class?: HTMLAttributes['class']
  contentClass?: HTMLAttributes['class']
}>()
</script>

<template>
  <section :class="cn('min-w-0 space-y-2', props.class)">
    <header class="flex min-h-5 items-center justify-between gap-2 px-0.5">
      <div class="flex min-w-0 items-center gap-1.5">
        <h3 class="truncate text-caption font-medium text-muted-foreground">
          {{ title }}
        </h3>
        <HelpTip v-if="helpText" :text="helpText" />
      </div>
      <div v-if="$slots.actions" class="flex shrink-0 items-center gap-1.5">
        <slot name="actions" />
      </div>
    </header>

    <div :class="cn('min-w-0 space-y-2', props.contentClass)">
      <slot />
    </div>

    <p
      v-if="description"
      class="px-0.5 text-micro leading-relaxed text-pretty text-muted-foreground"
    >
      {{ description }}
    </p>
  </section>
</template>
