<script setup lang="ts">
import { Loader2 } from '@lucide/vue'
import AppAlertDialog from '@/components/base/AppAlertDialog.vue'
import AppAlertDialogCancel from '@/components/base/AppAlertDialogCancel.vue'
import AppAlertDialogContent, {
  type AppAlertDialogSize,
} from '@/components/base/AppAlertDialogContent.vue'
import AppAlertDialogDescription from '@/components/base/AppAlertDialogDescription.vue'
import AppAlertDialogTitle from '@/components/base/AppAlertDialogTitle.vue'
import AppButton from '@/components/base/button/AppButton.vue'
import { t } from '@/lib/i18n'

const open = defineModel<boolean>('open', { required: true })

const props = withDefaults(
  defineProps<{
    title: string
    description?: string
    confirmText?: string
    cancelText?: string
    variant?: 'destructive' | 'default'
    size?: AppAlertDialogSize
    busy?: boolean
    closeOnConfirm?: boolean
    confirmDisabled?: boolean
    confirmTestId?: string
    portalDisabled?: boolean
  }>(),
  {
    description: undefined,
    confirmText: undefined,
    cancelText: undefined,
    variant: 'destructive',
    size: 'sm',
    busy: false,
    closeOnConfirm: true,
    confirmDisabled: false,
    confirmTestId: undefined,
    portalDisabled: false,
  },
)

const emit = defineEmits<{
  confirm: []
  cancel: []
}>()

const handleOpenChange = (nextOpen: boolean) => {
  if (!nextOpen && props.busy) return
  if (!nextOpen && open.value) {
    emit('cancel')
    open.value = false
    return
  }
  open.value = nextOpen
}

const handleConfirm = () => {
  if (props.busy || props.confirmDisabled) return
  emit('confirm')
  if (props.closeOnConfirm) {
    open.value = false
  }
}
</script>

<template>
  <AppAlertDialog :open="open" @update:open="handleOpenChange">
    <AppAlertDialogContent
      :size="size"
      :portal-disabled="portalDisabled"
      @escape-key-down="(e) => busy && e.preventDefault()"
    >
      <div data-slot="alert-dialog-header" class="flex flex-col gap-2 px-5 py-4 text-left">
        <AppAlertDialogTitle>
          {{ title }}
        </AppAlertDialogTitle>
        <AppAlertDialogDescription v-if="description">
          {{ description }}
        </AppAlertDialogDescription>
        <AppAlertDialogDescription v-else class="sr-only">
          {{ title }}
        </AppAlertDialogDescription>
        <div v-if="$slots.default" class="pt-1 text-caption text-muted-foreground">
          <slot />
        </div>
      </div>
      <div
        data-slot="alert-dialog-footer"
        class="flex items-center justify-end gap-2 border-t border-border-subtle bg-muted/40 px-5 py-3"
      >
        <AppAlertDialogCancel as-child>
          <AppButton variant="outline" size="sm" :disabled="busy">
            {{ cancelText || t('common.cancel') }}
          </AppButton>
        </AppAlertDialogCancel>
        <AppButton
          :variant="variant"
          size="sm"
          :disabled="busy || confirmDisabled"
          :aria-busy="busy || undefined"
          :data-testid="confirmTestId"
          @click="handleConfirm"
        >
          <Loader2 v-if="busy" class="size-3.5 motion-safe:animate-spin" aria-hidden="true" />
          {{ confirmText || t('common.confirm') }}
        </AppButton>
      </div>
    </AppAlertDialogContent>
  </AppAlertDialog>
</template>
