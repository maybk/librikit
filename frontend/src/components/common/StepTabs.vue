<script setup lang="ts">
import type { HTMLAttributes } from 'vue'
import AppTabsList from '@/components/base/AppTabsList.vue'
import AppTabsTrigger from '@/components/base/AppTabsTrigger.vue'
import { TONE_CLASSES, type Tone } from '@/constants/tone'
import { cn } from '@/lib/utils'

export interface StepTabItem {
  value: string
  label: string
  testId?: string
  indicator?: Tone | 'none'
  indicatorLabel?: string
}

const props = defineProps<{
  items: readonly StepTabItem[]
  class?: HTMLAttributes['class']
}>()

const hasIndicator = (item: StepTabItem): boolean =>
  Boolean(item.indicator && item.indicator !== 'none')

const indicatorDotClass = (tone?: Tone | 'none') => {
  if (!tone || tone === 'none') return ''
  return TONE_CLASSES[tone]?.dot ?? TONE_CLASSES.brand.dot
}
</script>

<template>
  <AppTabsList
    variant="line"
    data-slot="step-tabs"
    :class="
      cn(
        'grid h-11 w-full auto-cols-fr grid-flow-col items-stretch gap-0 rounded-none border-b border-border bg-card/85 px-1.5 group-data-horizontal/tabs:h-11',
        props.class,
      )
    "
  >
    <AppTabsTrigger
      v-for="item in items"
      :key="item.value"
      variant="line"
      :value="item.value"
      :data-testid="item.testId"
      :title="hasIndicator(item) ? item.indicatorLabel : undefined"
      class="relative h-full border-b-0 px-1 text-caption font-medium text-muted-foreground transition-[color] duration-150 after:pointer-events-none after:absolute after:inset-x-2 after:bottom-0 after:h-0.5 after:rounded-full after:bg-transparent after:transition-[background-color,opacity] after:duration-150 hover:text-foreground data-[state=active]:font-semibold data-[state=active]:text-foreground data-[state=active]:after:bg-tone-brand-solid"
    >
      <span class="relative inline-flex items-center">
        <span>{{ item.label }}</span>
        <span
          v-if="hasIndicator(item)"
          data-slot="step-tab-indicator"
          :aria-label="item.indicatorLabel"
          :class="
            cn(
              'pointer-events-none absolute top-1/2 left-full ml-1 size-1.5 -translate-y-1/2 rounded-full',
              indicatorDotClass(item.indicator),
            )
          "
        />
      </span>
    </AppTabsTrigger>
  </AppTabsList>
</template>
