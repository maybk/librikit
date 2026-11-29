<script setup lang="ts">
import type { DialogTitleProps } from 'reka-ui'
import type { HTMLAttributes } from 'vue'
import { reactiveOmit } from '@vueuse/core'
import { useForwardExpose, useForwardProps } from 'reka-ui'
import { DialogTitle } from '@/components/ui/dialog'
import { cn } from '@/lib/utils'

const props = defineProps<DialogTitleProps & { class?: HTMLAttributes['class'] }>()

const forwarded = useForwardProps(reactiveOmit(props, 'class'))
const { forwardRef } = useForwardExpose()
</script>

<template>
  <DialogTitle
    :ref="forwardRef"
    v-bind="forwarded"
    :class="cn('text-title leading-normal font-semibold text-foreground', props.class)"
  >
    <slot />
  </DialogTitle>
</template>
