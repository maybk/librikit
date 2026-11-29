<script setup lang="ts">
import type { ContextMenuLabelProps } from 'reka-ui'
import type { HTMLAttributes } from 'vue'
import { reactiveOmit } from '@vueuse/core'
import { ContextMenuLabel, useForwardProps } from 'reka-ui'
import { cn } from '@/lib/utils'

const props = defineProps<ContextMenuLabelProps & { class?: HTMLAttributes['class'] }>()
const forwarded = useForwardProps(reactiveOmit(props, 'class'))
</script>

<template>
  <ContextMenuLabel
    v-bind="forwarded"
    :class="cn('px-2.5 py-1 text-micro font-medium text-muted-foreground select-none', props.class)"
  >
    <slot />
  </ContextMenuLabel>
</template>
