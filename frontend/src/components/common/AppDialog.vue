<script setup lang="ts">
import { ref, watch, type HTMLAttributes } from 'vue'
import AppDialogContent, {
  type AppDialogHeight,
  type AppDialogPlacement,
  type AppDialogSize,
} from '@/components/base/AppDialogContent.vue'
import AppDialogDescription from '@/components/base/AppDialogDescription.vue'
import AppDialogTitle from '@/components/base/AppDialogTitle.vue'
import { Dialog, DialogFooter, DialogHeader } from '@/components/ui/dialog'
import { t } from '@/lib/i18n'
import { cn } from '@/lib/utils'

export type {
  AppDialogHeight,
  AppDialogPlacement,
  AppDialogSize,
} from '@/components/base/AppDialogContent.vue'

defineOptions({ inheritAttrs: false })

const open = defineModel<boolean>('open', { required: true })
const bodyRef = ref<HTMLDivElement | null>(null)

const props = withDefaults(
  defineProps<{
    title: string
    description?: string
    size?: AppDialogSize
    placement?: AppDialogPlacement
    height?: AppDialogHeight
    scrollResetKey?: string | number
    busy?: boolean
    portalDisabled?: boolean
    contentClass?: HTMLAttributes['class']
    bodyClass?: HTMLAttributes['class']
    footerClass?: HTMLAttributes['class']
  }>(),
  {
    description: undefined,
    size: 'md',
    placement: 'center',
    height: 'auto',
    scrollResetKey: undefined,
    busy: false,
    portalDisabled: false,
    contentClass: undefined,
    bodyClass: undefined,
    footerClass: undefined,
  },
)

const handleOpenChange = (next: boolean) => {
  if (!next && props.busy) return
  open.value = next
}

const guardBusyDismiss = (event: Event) => {
  if (props.busy) event.preventDefault()
}

watch(
  () => props.scrollResetKey,
  () => {
    if (bodyRef.value) {
      bodyRef.value.scrollTop = 0
    }
  },
)
</script>

<template>
  <Dialog :open="open" @update:open="handleOpenChange">
    <AppDialogContent
      v-bind="$attrs"
      :size="props.size"
      :placement="props.placement"
      :height="props.height"
      :show-close-button="!props.busy"
      :close-label="t('common.close')"
      :portal-disabled="props.portalDisabled"
      :class="cn('gap-0 p-0', props.contentClass)"
      @escape-key-down="guardBusyDismiss"
      @pointer-down-outside="guardBusyDismiss"
      @interact-outside="guardBusyDismiss"
    >
      <DialogHeader class="shrink-0 border-b border-border-subtle px-5 py-3.5 pr-12">
        <div class="flex items-center justify-between gap-3">
          <div class="min-w-0 space-y-0.5">
            <AppDialogTitle>
              {{ title }}
            </AppDialogTitle>
            <AppDialogDescription
              :class="description ? 'text-caption text-muted-foreground' : 'sr-only'"
            >
              {{ description || t('common.dialogDetails') }}
            </AppDialogDescription>
          </div>
          <slot name="header-extra" />
        </div>
      </DialogHeader>

      <div
        ref="bodyRef"
        :class="
          cn('dialog-scroll-body min-h-0 w-full flex-1 overflow-y-auto px-5 py-4', props.bodyClass)
        "
      >
        <slot />
      </div>

      <DialogFooter
        v-if="$slots.footer"
        :class="
          cn(
            'm-0 flex shrink-0 flex-row items-center justify-end gap-2 rounded-none border-t border-border-subtle bg-muted/40 px-5 py-3 sm:justify-end',
            props.footerClass,
          )
        "
      >
        <slot name="footer" />
      </DialogFooter>
    </AppDialogContent>
  </Dialog>
</template>
