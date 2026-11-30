<script setup lang="ts">
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import { t } from '@/lib/i18n'
import type { ReRecognizeImpact } from '@/types/workbench'

const open = defineModel<boolean>('open', { required: true })

withDefaults(
  defineProps<{
    impact: ReRecognizeImpact | null
    busy?: boolean
  }>(),
  { busy: false },
)

const emit = defineEmits<{
  confirm: []
  cancel: []
}>()
</script>

<template>
  <ConfirmDialog
    v-model:open="open"
    :title="t('workbench.reRecognize.confirmTitle')"
    :description="t('workbench.reRecognize.confirmDesc')"
    :confirm-text="t('workbench.reRecognize.confirmBtn')"
    variant="destructive"
    :busy="busy"
    :close-on-confirm="false"
    confirm-test-id="re-recognize-confirm-btn"
    @confirm="emit('confirm')"
    @cancel="emit('cancel')"
  >
    <ul v-if="impact" class="list-disc space-y-1 pl-4 text-caption text-foreground">
      <li v-if="impact.editedChapters > 0">
        {{ t('workbench.reRecognize.impactEdited', { count: String(impact.editedChapters) }) }}
      </li>
      <li v-if="impact.trashedChapters > 0">
        {{ t('workbench.reRecognize.impactTrashed', { count: String(impact.trashedChapters) }) }}
      </li>
      <li v-if="impact.cleanAppliedCount > 0">
        {{ t('workbench.reRecognize.impactClean', { count: String(impact.cleanAppliedCount) }) }}
      </li>
    </ul>
  </ConfirmDialog>
</template>
