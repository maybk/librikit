<script setup lang="ts">
import type { PopoverTriggerProps } from 'reka-ui'
import { PopoverTrigger, useForwardExpose, useForwardProps } from 'reka-ui'

const props = defineProps<PopoverTriggerProps>()
const forwarded = useForwardProps(props)
const { forwardRef } = useForwardExpose()
</script>

<template>
  <PopoverTrigger :ref="forwardRef" data-slot="popover-trigger" v-bind="forwarded">
    <slot />
  </PopoverTrigger>
</template>
