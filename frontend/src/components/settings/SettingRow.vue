<script setup lang="ts">
import HelpTip from '@/components/common/HelpTip.vue'

withDefaults(
  defineProps<{
    label: string
    help?: string
    vertical?: boolean
  }>(),
  {
    help: undefined,
    vertical: false,
  },
)
</script>

<template>
  <div
    :class="
      vertical ? 'flex flex-col gap-2.5 py-4' : 'flex items-center justify-between gap-4 py-3.5'
    "
  >
    <div class="min-w-0">
      <div class="flex items-center gap-1.5">
        <span class="text-body font-medium text-foreground">{{ label }}</span>
        <HelpTip v-if="help" :text="help" />
      </div>
      <div v-if="$slots.description" class="mt-0.5 min-w-0">
        <slot name="description" />
      </div>
    </div>

    <div :class="vertical ? 'w-full' : 'shrink-0'">
      <slot />
    </div>
  </div>
</template>
