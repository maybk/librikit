<script setup lang="ts">
import type { ContextMenuItemEmits, ContextMenuItemProps } from 'reka-ui'
import type { HTMLAttributes } from 'vue'
import { reactiveOmit } from '@vueuse/core'
import { ContextMenuItem, useForwardExpose, useForwardPropsEmits } from 'reka-ui'
import { cn } from '@/lib/utils'

const props = defineProps<
  ContextMenuItemProps & {
    class?: HTMLAttributes['class']
    variant?: 'default' | 'destructive'
  }
>()
const emits = defineEmits<ContextMenuItemEmits>()

const forwarded = useForwardPropsEmits(reactiveOmit(props, 'class', 'variant'), emits)
const { forwardRef } = useForwardExpose()
</script>

<template>
  <ContextMenuItem
    :ref="forwardRef"
    v-bind="forwarded"
    :data-variant="variant"
    :class="
      cn(
        'relative flex cursor-pointer items-center gap-2 rounded-md px-2.5 py-1.5 text-caption transition-colors outline-none select-none focus:bg-accent focus:text-accent-foreground data-[disabled]:pointer-events-none data-[disabled]:opacity-45 data-[variant=destructive]:text-destructive data-[variant=destructive]:focus:bg-destructive/10 data-[variant=destructive]:focus:text-destructive [&_svg]:pointer-events-none [&_svg]:shrink-0 [&_svg:not([class*=size-])]:size-3.5',
        props.class,
      )
    "
  >
    <slot />
  </ContextMenuItem>
</template>
