<script setup lang="ts">
import type { SelectContentEmits, SelectContentProps } from 'reka-ui'
import type { HTMLAttributes } from 'vue'
import { reactiveOmit } from '@vueuse/core'
import {
  SelectContent,
  SelectPortal,
  SelectViewport,
  useForwardExpose,
  useForwardPropsEmits,
} from 'reka-ui'
import { cn } from '@/lib/utils'

defineOptions({
  inheritAttrs: false,
})

const props = withDefaults(
  defineProps<
    SelectContentProps & {
      class?: HTMLAttributes['class']
    }
  >(),
  {
    position: 'popper',
    sideOffset: 5,
    align: 'start',
  },
)

const emits = defineEmits<SelectContentEmits>()
const delegatedProps = reactiveOmit(props, 'class')
const forwarded = useForwardPropsEmits(delegatedProps, emits)
const { forwardRef } = useForwardExpose()
</script>

<template>
  <SelectPortal>
    <SelectContent
      :ref="forwardRef"
      data-slot="select-content"
      v-bind="{ ...$attrs, ...forwarded }"
      :class="
        cn(
          'z-90 max-h-68 min-w-(--reka-select-trigger-width) overflow-hidden rounded-xl bg-popover p-1 text-popover-foreground shadow-[var(--shadow-overlay)] duration-120 outline-none data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=closed]:zoom-out-95 data-[state=open]:animate-in data-[state=open]:fade-in-0 data-[state=open]:zoom-in-95',
          props.class,
        )
      "
    >
      <SelectViewport class="space-y-0.5">
        <slot />
      </SelectViewport>
    </SelectContent>
  </SelectPortal>
</template>
