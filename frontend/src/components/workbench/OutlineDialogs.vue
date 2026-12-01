<script setup lang="ts">
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import { t } from '@/lib/i18n'

const batchDeleteOpen = defineModel<boolean>('batchDeleteOpen', { required: true })
const revertOpen = defineModel<boolean>('revertOpen', { required: true })

withDefaults(
  defineProps<{
    batchDeleteCount: number
    revertTitle: string
    batchDeleteBusy?: boolean
    revertBusy?: boolean
  }>(),
  { batchDeleteBusy: false, revertBusy: false },
)

const emit = defineEmits<{
  'confirm-batch-delete': []
  'cancel-batch-delete': []
  'confirm-revert': []
  'cancel-revert': []
}>()
</script>

<template>
  <ConfirmDialog
    v-model:open="batchDeleteOpen"
    :title="t('workbench.outline.deleteBatchConfirmTitle')"
    :description="
      t('workbench.outline.deleteBatchConfirmDesc', {
        count: String(batchDeleteCount),
      })
    "
    :confirm-text="t('workbench.outline.deleteSelectedBtn')"
    variant="destructive"
    :busy="batchDeleteBusy"
    :confirm-disabled="batchDeleteCount === 0"
    :close-on-confirm="false"
    confirm-test-id="outline-delete-batch-confirm-btn"
    @confirm="emit('confirm-batch-delete')"
    @cancel="emit('cancel-batch-delete')"
  />

  <ConfirmDialog
    v-model:open="revertOpen"
    :title="t('workbench.diff.revertConfirmTitle')"
    :description="t('workbench.diff.revertConfirmDesc', { title: revertTitle })"
    :confirm-text="t('workbench.diff.revertConfirmBtn')"
    variant="destructive"
    :busy="revertBusy"
    :close-on-confirm="false"
    confirm-test-id="outline-revert-confirm-btn"
    @confirm="emit('confirm-revert')"
    @cancel="emit('cancel-revert')"
  />
</template>
