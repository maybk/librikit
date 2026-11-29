<script setup lang="ts">
import type { ToggleEmits, ToggleProps } from 'reka-ui'
import type { HTMLAttributes } from 'vue'
import { reactiveOmit } from '@vueuse/core'
import { Toggle, useForwardExpose, useForwardPropsEmits } from 'reka-ui'
import { cn } from '@/lib/utils'

const props = defineProps<ToggleProps & { class?: HTMLAttributes['class'] }>()
const emits = defineEmits<ToggleEmits>()

const forwarded = useForwardPropsEmits(reactiveOmit(props, 'class'), emits)
const { forwardRef } = useForwardExpose()
</script>

<template>
  <Toggle :ref="forwardRef" data-slot="toggle" v-bind="forwarded" :class="cn(props.class)">
    <slot />
  </Toggle>
</template>
