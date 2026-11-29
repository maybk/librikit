<script setup lang="ts">
import type { TabsTriggerProps } from 'reka-ui'
import type { HTMLAttributes } from 'vue'
import { reactiveOmit } from '@vueuse/core'
import { injectTabsRootContext, TabsTrigger, useForwardExpose, useForwardProps } from 'reka-ui'
import { cn } from '@/lib/utils'

const BASE_TRIGGER_CLASS =
  'inline-flex cursor-pointer items-center justify-center gap-1.5 font-medium whitespace-nowrap duration-150 ease-out outline-none select-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/40 active:data-[state=inactive]:scale-[0.97] disabled:pointer-events-none disabled:opacity-50 data-[state=active]:text-foreground'

const VARIANT_CLASSES = {
  line: 'relative h-9 border-b-2 border-transparent px-3.5 text-body text-muted-foreground transition-[color,border-color,scale] data-[state=active]:border-tone-brand-fg',
  pill: 'h-7 transition-[color,background-color,box-shadow,scale] data-[state=active]:bg-card data-[state=active]:shadow-[var(--shadow-card)]',
} as const

const PILL_SIZE_CLASSES = {
  sm: 'rounded-sm px-2.5 text-caption',
  default: 'rounded-sm px-3.5 text-body',
} as const

const props = withDefaults(
  defineProps<
    TabsTriggerProps & {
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

const delegatedProps = reactiveOmit(props, 'class', 'variant', 'size')
const forwardedProps = useForwardProps(delegatedProps)
const { forwardRef } = useForwardExpose()
const rootContext = injectTabsRootContext()

const handleClick = (event: MouseEvent) => {
  if (event.defaultPrevented || props.disabled) return
  if (rootContext.modelValue.value !== props.value) {
    rootContext.changeModelValue(props.value)
  }
}
</script>

<template>
  <TabsTrigger
    :ref="forwardRef"
    data-slot="tabs-trigger"
    :data-variant="variant"
    :data-size="size"
    v-bind="forwardedProps"
    :class="
      cn(
        BASE_TRIGGER_CLASS,
        VARIANT_CLASSES[variant],
        variant === 'pill' && PILL_SIZE_CLASSES[size],
        props.class,
      )
    "
    @click="handleClick"
  >
    <slot />
  </TabsTrigger>
</template>
