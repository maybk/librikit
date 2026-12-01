<script setup lang="ts">
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import { t } from '@/lib/i18n'
import { getPresetDisplayName } from '@/presentation/task'
import type { PresetItem } from '@/types/preset'

const restoreOpen = defineModel<boolean>('restoreOpen', { required: true })

withDefaults(
  defineProps<{
    deleteTarget: PresetItem | null
    busy?: boolean
  }>(),
  { busy: false },
)

const emit = defineEmits<{
  'confirm-restore': []
  'confirm-delete': []
  'cancel-delete': []
}>()
</script>

<template>
  <ConfirmDialog
    v-model:open="restoreOpen"
    :title="t('presets.restoreConfirm.title')"
    :description="t('presets.restoreConfirm.description')"
    :confirm-text="t('presets.restoreConfirm.confirmBtn')"
    variant="default"
    :busy="busy"
    :close-on-confirm="false"
    confirm-test-id="presets-restore-confirm"
    @confirm="emit('confirm-restore')"
  />

  <ConfirmDialog
    :open="Boolean(deleteTarget)"
    :title="t('presets.deleteConfirm.title')"
    :description="
      t('presets.deleteConfirm.description', {
        name: deleteTarget ? getPresetDisplayName(deleteTarget) : '',
      })
    "
    :confirm-text="t('presets.deleteConfirm.confirmBtn')"
    variant="destructive"
    :busy="busy"
    :close-on-confirm="false"
    confirm-test-id="presets-delete-confirm"
    @update:open="!$event && !busy && emit('cancel-delete')"
    @confirm="emit('confirm-delete')"
  />
</template>
