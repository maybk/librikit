<script setup lang="ts">
import type { HTMLAttributes } from 'vue'
import HelpTip from '@/components/common/HelpTip.vue'
import { cn } from '@/lib/utils'

const props = withDefaults(
  defineProps<{
    label: string
    description?: string
    helpText?: string
    stacked?: boolean
    compact?: boolean
    disabled?: boolean
    class?: HTMLAttributes['class']
  }>(),
  {
    description: undefined,
    helpText: undefined,
    stacked: false,
    compact: false,
    disabled: false,
    class: undefined,
  },
)
</script>

<template>
  <div
    data-slot="option-row"
    :data-disabled="disabled ? 'true' : undefined"
    :class="cn(compact ? 'px-3 py-2' : 'px-3 py-2.5', props.class)"
  >
    <div :class="stacked ? 'space-y-2' : 'flex min-h-7 items-center justify-between gap-3'">
      <div class="min-w-0 flex-1 space-y-0.5">
        <div class="flex min-w-0 items-center gap-1.5">
          <span
            :title="label"
            :class="
              cn(
                'truncate text-control leading-snug text-foreground transition-colors',
                description ? 'font-medium' : 'font-normal',
                disabled && 'text-muted-foreground',
              )
            "
          >
            {{ label }}
          </span>
          <slot name="badge" />
          <HelpTip v-if="helpText" :text="helpText" />
        </div>
        <p v-if="description" class="text-micro leading-relaxed text-pretty text-muted-foreground">
          {{ description }}
        </p>
      </div>

      <div
        v-if="$slots.default || $slots.meta"
        :class="cn(stacked ? 'w-full min-w-0' : 'flex shrink-0 items-center gap-2')"
      >
        <slot name="meta" />
        <slot />
      </div>
    </div>

    <div v-if="$slots.sub" class="mt-2 space-y-2 border-t border-border-subtle pt-2">
      <slot name="sub" />
    </div>
  </div>
</template>
