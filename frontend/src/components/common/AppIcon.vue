<script setup lang="ts">
import { computed, ref, watch, type HTMLAttributes } from 'vue'
import { AppWindow, Layers } from '@lucide/vue'
import { cn } from '@/lib/utils'

const props = withDefaults(
  defineProps<{
    src?: string
    kind?: 'application' | 'collection'
    size?: 'sm' | 'md' | 'lg'
    class?: HTMLAttributes['class']
  }>(),
  { src: '', kind: 'application', size: 'md', class: undefined },
)

const failed = ref(false)
watch(
  () => props.src,
  () => {
    failed.value = false
  },
)
const sizes = computed(() =>
  props.size === 'sm'
    ? 'size-5 rounded-md'
    : props.size === 'lg'
      ? 'size-11 rounded-xl'
      : 'size-8 rounded-lg',
)
</script>

<template>
  <span
    aria-hidden="true"
    :class="
      cn(
        'inline-flex shrink-0 items-center justify-center overflow-hidden',
        sizes,
        src && !failed
          ? 'outline outline-1 -outline-offset-1 outline-black/8 dark:outline-white/10'
          : 'border border-border bg-muted/60 text-muted-foreground',
        props.class,
      )
    "
  >
    <img
      v-if="src && !failed"
      :src="src"
      alt=""
      width="128"
      height="128"
      draggable="false"
      decoding="async"
      class="size-full object-contain select-none"
      @error="failed = true"
    />
    <component
      v-else
      :is="kind === 'collection' ? Layers : AppWindow"
      :class="size === 'sm' ? 'size-3' : size === 'lg' ? 'size-5.5' : 'size-4'"
    />
  </span>
</template>
