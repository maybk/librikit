<script setup lang="ts">
import { getToneClasses, type Tone } from '@/constants/tone'
import { cn } from '@/lib/utils'

const props = withDefaults(
  defineProps<{
    tone?: Tone
    size?: 'sm' | 'md'
    pulse?: boolean
  }>(),
  { tone: 'neutral', size: 'md', pulse: false },
)
</script>

<template>
  <span
    aria-hidden="true"
    :class="
      cn(
        'relative inline-flex shrink-0 rounded-full',
        size === 'sm' ? 'size-1.5' : 'size-2',
        getToneClasses(tone).dot,
      )
    "
  >
    <span
      v-if="props.pulse"
      aria-hidden="true"
      :class="
        cn(
          'pointer-events-none absolute inset-0 rounded-full motion-safe:animate-[status-halo_2s_cubic-bezier(0,0,0.2,1)_infinite]',
          getToneClasses(tone).dot,
        )
      "
    />
  </span>
</template>
