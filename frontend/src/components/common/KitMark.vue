<script setup lang="ts">
import brandMarkDark from '@/assets/brand/brand-mark-dark.svg'
import brandMarkLight from '@/assets/brand/brand-mark-light.svg'
import { cn } from '@/lib/utils'

const props = withDefaults(
  defineProps<{
    size?: 'sm' | 'md' | 'lg'
    class?: string
  }>(),
  {
    size: 'md',
    class: '',
  },
)

const sizeClasses: Record<'sm' | 'md' | 'lg', string> = {
  sm: 'size-7',
  md: 'size-9',
  lg: 'size-12',
}
</script>

<template>
  <span
    role="img"
    aria-label="LibriKit"
    :class="cn('inline-flex shrink-0 select-none', sizeClasses[props.size], props.class)"
  >
    <img :src="brandMarkLight" alt="" draggable="false" class="size-full dark:hidden" />
    <img :src="brandMarkDark" alt="" draggable="false" class="hidden size-full dark:block" />
  </span>
</template>
