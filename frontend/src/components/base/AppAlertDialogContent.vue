<script setup lang="ts">
import type { AlertDialogContentEmits, AlertDialogContentProps } from 'reka-ui'
import type { HTMLAttributes } from 'vue'
import { reactiveOmit } from '@vueuse/core'
import {
  AlertDialogContent,
  AlertDialogOverlay,
  AlertDialogPortal,
  useForwardExpose,
  useForwardPropsEmits,
} from 'reka-ui'
import { cn } from '@/lib/utils'

export type AppAlertDialogSize = 'sm' | 'md'

const SIZE_CLASSES: Record<AppAlertDialogSize, string> = {
  sm: 'w-[min(400px,calc(100vw-2rem))] min-w-[min(400px,calc(100vw-2rem))] max-w-[calc(100vw-2rem)]',
  md: 'w-[min(460px,calc(100vw-2rem))] min-w-[min(460px,calc(100vw-2rem))] max-w-[calc(100vw-2rem)]',
}

defineOptions({ inheritAttrs: false })

const props = withDefaults(
  defineProps<
    AlertDialogContentProps & {
      class?: HTMLAttributes['class']
      size?: AppAlertDialogSize
      portalDisabled?: boolean
    }
  >(),
  {
    size: 'sm',
    portalDisabled: false,
  },
)

const emits = defineEmits<AlertDialogContentEmits>()
const delegatedProps = reactiveOmit(props, 'class', 'size', 'portalDisabled')
const { forwardRef } = useForwardExpose()
const forwarded = useForwardPropsEmits(delegatedProps, emits)
</script>

<template>
  <AlertDialogPortal :disabled="portalDisabled">
    <AlertDialogOverlay
      data-slot="alert-dialog-overlay"
      class="fixed inset-0 z-50 bg-black/45 backdrop-blur-[1.5px] duration-150 data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:animate-in data-[state=open]:fade-in-0"
    />
    <AlertDialogContent
      :ref="forwardRef"
      data-slot="alert-dialog-content"
      v-bind="{ ...$attrs, ...forwarded }"
      :class="
        cn(
          'fixed top-1/2 left-1/2 z-50 flex max-h-[calc(100vh-3rem)] -translate-x-1/2 -translate-y-1/2 flex-col gap-0 overflow-hidden rounded-2xl bg-popover p-0 text-popover-foreground shadow-[var(--shadow-overlay)] duration-150 ease-out outline-none supports-[height:100dvh]:max-h-[calc(100dvh-3rem)] data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=closed]:zoom-out-95 data-[state=open]:animate-in data-[state=open]:fade-in-0 data-[state=open]:zoom-in-95 [&>*]:min-w-0',
          SIZE_CLASSES[size],
          props.class,
        )
      "
    >
      <slot />
    </AlertDialogContent>
  </AlertDialogPortal>
</template>
