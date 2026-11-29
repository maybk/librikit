<script setup lang="ts">
import type { Component, HTMLAttributes } from 'vue'
import type { Tone } from '@/constants/tone'
import { cn } from '@/lib/utils'
import StatusDot from './StatusDot.vue'

const props = withDefaults(
  defineProps<{
    icon?: Component
    label: string
    tooltip?: string
    active?: boolean
    collapsed?: boolean
    badge?: string | number
    badgeTone?: 'neutral' | 'brand'
    dot?: boolean
    dotTone?: Tone
    dotTestId?: string
    testId?: string
    class?: HTMLAttributes['class']
  }>(),
  {
    icon: undefined,
    tooltip: undefined,
    active: false,
    collapsed: false,
    badge: undefined,
    badgeTone: 'neutral',
    dot: false,
    dotTone: 'brand',
    dotTestId: undefined,
    testId: undefined,
    class: undefined,
  },
)

const emit = defineEmits<{
  click: []
}>()
</script>

<template>
  <button
    type="button"
    :data-testid="testId"
    :title="collapsed ? (tooltip ?? label) : undefined"
    :aria-label="collapsed ? label : undefined"
    :aria-current="active ? 'page' : undefined"
    :class="
      cn(
        'relative flex w-full items-center gap-2.5 rounded-lg py-1.5 text-body transition-[color,background-color,box-shadow,scale] duration-150 ease-out outline-none focus-visible:ring-2 focus-visible:ring-ring/50 active:scale-[0.985]',
        collapsed ? 'justify-center px-0' : 'justify-between px-3',
        active
          ? 'bg-foreground/7 font-semibold text-foreground shadow-2xs before:absolute before:top-1.5 before:bottom-1.5 before:left-1 before:w-0.5 before:rounded-full before:bg-tone-brand-fg dark:bg-foreground/10'
          : 'font-medium text-sidebar-foreground/85 hover:bg-foreground/6 hover:text-foreground',
        props.class,
      )
    "
    @click="emit('click')"
  >
    <span class="flex min-w-0 items-center gap-2.5 truncate">
      <component
        :is="icon"
        v-if="icon"
        aria-hidden="true"
        :class="cn('size-4 shrink-0 transition-colors', active ? 'text-tone-brand-fg' : '')"
      />
      <span v-if="!collapsed" class="truncate">{{ label }}</span>
    </span>

    <span
      v-if="!collapsed && badge !== undefined && badge !== '' && badge !== 0"
      :class="
        cn(
          'inline-flex min-h-4.5 items-center justify-center rounded-full px-1.5 py-0.5 text-micro leading-4 font-medium tabular-nums',
          badgeTone === 'brand' || active
            ? 'bg-tone-brand-soft text-tone-brand-fg'
            : 'bg-foreground/7 text-muted-foreground',
        )
      "
    >
      <span v-if="typeof badge === 'number'" class="leading-none text-box-cap">{{ badge }}</span>
      <template v-else>{{ badge }}</template>
    </span>

    <StatusDot
      v-if="dot"
      :data-testid="dotTestId"
      :tone="dotTone"
      size="sm"
      :class="collapsed ? 'absolute top-1.5 right-1.5' : ''"
    />
  </button>
</template>
