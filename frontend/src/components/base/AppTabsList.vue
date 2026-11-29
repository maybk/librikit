<script setup lang="ts">
import type { TabsListProps } from 'reka-ui'
import type { HTMLAttributes } from 'vue'
import { reactiveOmit } from '@vueuse/core'
import { useForwardExpose, useForwardProps } from 'reka-ui'
import { TabsList } from '@/components/ui/tabs'
import { cn } from '@/lib/utils'

const props = withDefaults(
  defineProps<
    TabsListProps & {
      variant?: 'pill' | 'line'
      size?: 'sm' | 'default'
      class?: HTMLAttributes['class']
    }
  >(),
  {
    variant: 'pill',
    size: 'default',
  },
)

const forwarded = useForwardProps(reactiveOmit(props, 'class', 'variant', 'size'))
const { forwardRef } = useForwardExpose()
</script>

<template>
  <TabsList
    :ref="forwardRef"
    :data-variant="variant"
    :data-size="size"
    v-bind="forwarded"
    :class="
      cn(
        variant === 'line'
          ? 'inline-flex h-9 w-fit items-center justify-start gap-1 rounded-none border-b border-border bg-transparent p-0 text-muted-foreground group-data-horizontal/tabs:h-9'
          : size === 'sm'
            ? 'inline-flex h-8 w-fit items-center justify-center gap-0.5 rounded-md bg-muted/90 p-0.5 text-muted-foreground ring-1 ring-black/[0.04] group-data-horizontal/tabs:h-8 dark:ring-white/[0.06]'
            : 'inline-flex h-9 w-fit items-center justify-center gap-0.5 rounded-lg bg-muted/90 p-1 text-muted-foreground ring-1 ring-black/[0.04] group-data-horizontal/tabs:h-9 dark:ring-white/[0.06]',
        props.class,
      )
    "
  >
    <slot />
  </TabsList>
</template>
