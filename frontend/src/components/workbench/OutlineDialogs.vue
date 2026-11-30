<script setup lang="ts">
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import { t } from '@/lib/i18n'

const batchDeleteOpen = defineModel<boolean>('batchDeleteOpen', { required: true })
const revertOpen = defineModel<boolean>('revertOpen', { required: true })

defineProps<{
  batchDeleteCount: number
  revertTitle: string
}>()

const emit = defineEmits<{
  'confirm-batch-delete': []
  'confirm-revert': []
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
    confirm-test-id="outline-delete-batch-confirm-btn"
    @confirm="emit('confirm-batch-delete')"
  />

  <ConfirmDialog
    v-model:open="revertOpen"
    :title="t('workbench.diff.revertConfirmTitle')"
    :description="t('workbench.diff.revertConfirmDesc', { title: revertTitle })"
    :confirm-text="t('workbench.diff.revertConfirmBtn')"
    variant="destructive"
    confirm-test-id="outline-revert-confirm-btn"
    @confirm="emit('confirm-revert')"
  />
</template>
