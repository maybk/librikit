<script setup lang="ts">
import { computed } from 'vue'
import { TONE_CLASSES, type Tone } from '@/constants/tone'
import { cn } from '@/lib/utils'
import StatusDot from './StatusDot.vue'

const props = withDefaults(
  defineProps<{
    tone?: Tone
    variant?: 'outline' | 'soft'
    as?: 'span' | 'button'
    dot?: boolean
    pulse?: boolean
    /** 仅用于协议、版本号、百分比等纯 ASCII 等宽短令牌（启用 cap-height 光学居中）；含 CJK 混排请用 tabular-nums。 */
    mono?: boolean
    size?: 'xs' | 'sm'
    disabled?: boolean
    class?: string
  }>(),
  {
    tone: 'neutral',
    variant: 'outline',
    as: 'span',
    dot: false,
    pulse: false,
    mono: false,
    size: 'xs',
    disabled: false,
    class: '',
  },
)

const toneSet = computed(() => TONE_CLASSES[props.tone] ?? TONE_CLASSES.neutral)
const surfaceClass = computed(() =>
  props.variant === 'soft' ? cn('border-transparent', toneSet.value.pill) : toneSet.value.badge,
)
</script>

<template>
  <component
    :is="as"
    :type="as === 'button' ? 'button' : undefined"
    :disabled="as === 'button' ? disabled : undefined"
    :class="
      cn(
        'inline-flex shrink-0 items-center gap-1.5 rounded-sm border font-medium whitespace-nowrap transition-[color,background-color,border-color,opacity,scale] duration-150',
        props.size === 'sm'
          ? 'min-h-6 px-2 py-0.5 text-caption leading-4.5'
          : 'min-h-5.5 px-1.5 py-0.5 text-micro leading-4',
        props.mono && 'font-mono tabular-nums',
        props.as === 'button' &&
          'cursor-pointer outline-none select-none hover:brightness-95 focus-visible:ring-2 focus-visible:ring-ring/40 active:scale-[0.96] disabled:pointer-events-none disabled:opacity-45 dark:hover:brightness-110',
        surfaceClass,
        props.class,
      )
    "
  >
    <StatusDot v-if="props.dot" :tone="tone" :pulse="pulse" size="sm" />
    <span v-if="props.mono" class="inline-flex items-center gap-1 leading-none text-box-cap">
      <slot />
    </span>
    <slot v-else />
  </component>
</template>
