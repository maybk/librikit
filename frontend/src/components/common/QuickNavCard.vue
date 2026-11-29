<script setup lang="ts">
import type { Component } from 'vue'
import AppCard from '@/components/base/card/AppCard.vue'
import { TONE_CLASSES } from '@/constants/tone'

const props = defineProps<{
  icon: Component
  actionIcon: Component
  tone: 'brand' | 'info' | 'warning'
  value: number | string
  label: string
  cardTestId: string
  cardAriaLabel: string
  actionTestId: string
  actionAriaLabel: string
}>()

const emit = defineEmits<{
  navigate: []
  action: []
}>()
</script>

<template>
  <AppCard
    variant="interactive"
    class="group relative flex min-h-[128px] flex-col justify-between has-[>[data-card-hit]:active]:scale-[0.985]"
  >
    <button
      type="button"
      data-card-hit
      :data-testid="cardTestId"
      :aria-label="cardAriaLabel"
      class="absolute inset-0 cursor-pointer rounded-2xl outline-none focus-visible:ring-2 focus-visible:ring-ring/50"
      @click="emit('navigate')"
    />

    <div class="pointer-events-none relative z-10 flex items-center justify-between">
      <div
        :class="[
          'flex size-9 items-center justify-center rounded-xl border transition-transform duration-200 ease-(--ease-out-kit) group-hover:scale-[1.04]',
          TONE_CLASSES[props.tone].iconBox,
        ]"
      >
        <component :is="icon" class="size-4.5" aria-hidden="true" />
      </div>
      <button
        type="button"
        :data-testid="actionTestId"
        :aria-label="actionAriaLabel"
        :title="actionAriaLabel"
        :class="[
          'pointer-events-auto relative flex size-7.5 cursor-pointer items-center justify-center rounded-lg border transition-[background-color,border-color,opacity,scale] duration-150 ease-out outline-none before:absolute before:-inset-1.5 hover:opacity-90 focus-visible:ring-2 focus-visible:ring-ring/50 active:scale-[0.96]',
          TONE_CLASSES[props.tone].iconBox,
        ]"
        @click="emit('action')"
      >
        <component :is="actionIcon" class="size-4" aria-hidden="true" />
      </button>
    </div>

    <div class="pointer-events-none relative z-10 mt-5">
      <div class="text-2xl font-bold text-foreground tabular-nums">
        {{ value }}
      </div>
      <div
        class="mt-0.5 text-caption text-muted-foreground transition-colors duration-150 group-hover:text-foreground/80"
      >
        {{ label }}
      </div>
    </div>
  </AppCard>
</template>
