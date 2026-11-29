<script setup lang="ts">
import type { AlertDialogTitleProps } from 'reka-ui'
import type { HTMLAttributes } from 'vue'
import { reactiveOmit } from '@vueuse/core'
import { AlertDialogTitle, useForwardExpose, useForwardProps } from 'reka-ui'
import { cn } from '@/lib/utils'

const props = defineProps<AlertDialogTitleProps & { class?: HTMLAttributes['class'] }>()

const forwarded = useForwardProps(reactiveOmit(props, 'class'))
const { forwardRef } = useForwardExpose()
</script>

<template>
  <AlertDialogTitle
    :ref="forwardRef"
    data-slot="alert-dialog-title"
    v-bind="forwarded"
    :class="cn('text-title leading-normal font-semibold text-foreground', props.class)"
  >
    <slot />
  </AlertDialogTitle>
</template>
