<script setup lang="ts">
import type { AlertDialogDescriptionProps } from 'reka-ui'
import type { HTMLAttributes } from 'vue'
import { reactiveOmit } from '@vueuse/core'
import { AlertDialogDescription, useForwardExpose, useForwardProps } from 'reka-ui'
import { cn } from '@/lib/utils'

const props = defineProps<AlertDialogDescriptionProps & { class?: HTMLAttributes['class'] }>()

const forwarded = useForwardProps(reactiveOmit(props, 'class'))
const { forwardRef } = useForwardExpose()
</script>

<template>
  <AlertDialogDescription
    :ref="forwardRef"
    data-slot="alert-dialog-description"
    v-bind="forwarded"
    :class="cn('text-body leading-relaxed break-words text-muted-foreground', props.class)"
  >
    <slot />
  </AlertDialogDescription>
</template>
