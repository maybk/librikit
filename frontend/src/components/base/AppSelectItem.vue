<script setup lang="ts">
import type { SelectItemEmits, SelectItemProps } from 'reka-ui'
import type { HTMLAttributes } from 'vue'
import { reactiveOmit } from '@vueuse/core'
import { Check } from '@lucide/vue'
import {
  SelectItem,
  SelectItemIndicator,
  SelectItemText,
  useForwardExpose,
  useForwardPropsEmits,
} from 'reka-ui'
import { cn } from '@/lib/utils'

const props = defineProps<SelectItemProps & { class?: HTMLAttributes['class'] }>()
const emits = defineEmits<SelectItemEmits>()

const forwarded = useForwardPropsEmits(reactiveOmit(props, 'class'), emits)
const { forwardRef } = useForwardExpose()
</script>

<template>
  <SelectItem
    :ref="forwardRef"
    data-slot="select-item"
    v-bind="forwarded"
    :class="
      cn(
        'relative flex cursor-pointer items-center justify-between gap-3 rounded-lg py-1.5 pr-2.5 pl-7 text-body font-medium text-foreground outline-none select-none data-disabled:pointer-events-none data-disabled:opacity-45 data-highlighted:bg-muted data-[state=checked]:bg-tone-brand-soft data-[state=checked]:font-semibold data-[state=checked]:text-tone-brand-fg',
        props.class,
      )
    "
  >
    <SelectItemIndicator
      class="absolute left-2 inline-flex items-center justify-center text-tone-brand-fg"
    >
      <Check class="size-3.5" aria-hidden="true" />
    </SelectItemIndicator>
    <SelectItemText class="truncate">
      <slot />
    </SelectItemText>
  </SelectItem>
</template>
