<script setup lang="ts">
import type { DialogContentEmits, DialogContentProps } from 'reka-ui'
import type { HTMLAttributes } from 'vue'
import { reactiveOmit } from '@vueuse/core'
import { X } from '@lucide/vue'
import {
  DialogClose,
  DialogContent,
  DialogOverlay,
  DialogPortal,
  useForwardExpose,
  useForwardPropsEmits,
} from 'reka-ui'
import { cn } from '@/lib/utils'

export type AppDialogSize = 'sm' | 'md' | 'lg' | 'xl'
export type AppDialogPlacement = 'center' | 'top'
export type AppDialogHeight = 'auto' | 'fixed'

const SIZE_CLASSES: Record<AppDialogSize, string> = {
  sm: 'w-[min(400px,calc(100vw-2rem))] min-w-[min(400px,calc(100vw-2rem))] max-w-[calc(100vw-2rem)]',
  md: 'w-[min(460px,calc(100vw-2rem))] min-w-[min(460px,calc(100vw-2rem))] max-w-[calc(100vw-2rem)]',
  lg: 'w-[min(540px,calc(100vw-2rem))] min-w-[min(540px,calc(100vw-2rem))] max-w-[calc(100vw-2rem)]',
  xl: 'w-[min(640px,calc(100vw-2rem))] min-w-[min(640px,calc(100vw-2rem))] max-w-[calc(100vw-2rem)]',
}

const PLACEMENT_CLASSES: Record<AppDialogPlacement, string> = {
  center:
    'top-1/2 -translate-y-1/2 max-h-[calc(100vh-3rem)] supports-[height:100dvh]:max-h-[calc(100dvh-3rem)]',
  top: 'top-(--dialog-top-offset) max-h-[calc(100vh-var(--dialog-top-offset)-1.5rem)] supports-[height:100dvh]:max-h-[calc(100dvh-var(--dialog-top-offset)-1.5rem)]',
}

const FIXED_HEIGHT_CLASSES: Record<AppDialogPlacement, string> = {
  center:
    'h-[min(var(--dialog-fixed-height),calc(100vh-3rem))] supports-[height:100dvh]:h-[min(var(--dialog-fixed-height),calc(100dvh-3rem))]',
  top: 'h-[min(var(--dialog-fixed-height),calc(100vh-var(--dialog-top-offset)-1.5rem))] supports-[height:100dvh]:h-[min(var(--dialog-fixed-height),calc(100dvh-var(--dialog-top-offset)-1.5rem))]',
}

defineOptions({ inheritAttrs: false })

const props = withDefaults(
  defineProps<
    DialogContentProps & {
      class?: HTMLAttributes['class']
      showCloseButton?: boolean
      closeLabel?: string
      size?: AppDialogSize
      placement?: AppDialogPlacement
      height?: AppDialogHeight
      portalDisabled?: boolean
    }
  >(),
  {
    showCloseButton: true,
    closeLabel: 'Close',
    size: 'md',
    placement: 'center',
    height: 'auto',
    portalDisabled: false,
  },
)

const emits = defineEmits<DialogContentEmits>()
const delegatedProps = reactiveOmit(
  props,
  'class',
  'showCloseButton',
  'closeLabel',
  'size',
  'placement',
  'height',
  'portalDisabled',
)
const { forwardRef } = useForwardExpose()
const forwarded = useForwardPropsEmits(delegatedProps, emits)
</script>

<template>
  <DialogPortal :disabled="portalDisabled">
    <DialogOverlay
      data-slot="dialog-overlay"
      class="fixed inset-0 z-50 bg-black/45 backdrop-blur-[1.5px] duration-150 data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=open]:animate-in data-[state=open]:fade-in-0"
    />
    <DialogContent
      :ref="forwardRef"
      data-slot="dialog-content"
      :data-placement="placement"
      :data-height="height"
      v-bind="{ ...$attrs, ...forwarded }"
      :class="
        cn(
          'fixed left-1/2 z-50 flex -translate-x-1/2 flex-col gap-4 overflow-hidden rounded-2xl bg-popover p-5 text-popover-foreground shadow-[var(--shadow-overlay)] duration-150 ease-out outline-none data-[state=closed]:animate-out data-[state=closed]:fade-out-0 data-[state=closed]:zoom-out-95 data-[state=open]:animate-in data-[state=open]:fade-in-0 data-[state=open]:zoom-in-95 [&>*]:min-w-0',
          SIZE_CLASSES[size],
          PLACEMENT_CLASSES[placement],
          height === 'fixed' && FIXED_HEIGHT_CLASSES[placement],
          props.class,
        )
      "
    >
      <slot />
      <DialogClose
        v-if="showCloseButton"
        data-slot="dialog-close"
        :aria-label="closeLabel"
        class="absolute top-3.5 right-3.5 inline-flex size-7 cursor-pointer items-center justify-center rounded-lg text-muted-foreground transition-[color,background-color,scale] duration-150 outline-none hover:bg-muted hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/40 active:scale-[0.96]"
      >
        <X class="size-4" aria-hidden="true" />
      </DialogClose>
    </DialogContent>
  </DialogPortal>
</template>
