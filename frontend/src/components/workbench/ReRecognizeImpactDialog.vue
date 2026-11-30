<script setup lang="ts">
import { computed } from 'vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import { t } from '@/lib/i18n'
import type { ReRecognizeImpact } from '@/types/workbench'

export type ReRecognizeDialogMode = 're-recognize' | 'reset'

const open = defineModel<boolean>('open', { required: true })

const props = withDefaults(
  defineProps<{
    mode?: ReRecognizeDialogMode
    impact: ReRecognizeImpact | null
    busy?: boolean
  }>(),
  { mode: 're-recognize', busy: false },
)

const emit = defineEmits<{
  confirm: []
  cancel: []
}>()

const hasImpactItems = computed(() =>
  Boolean(
    props.impact &&
    (props.impact.editedChapters > 0 ||
      props.impact.trashedChapters > 0 ||
      props.impact.cleanAppliedCount > 0),
  ),
)

const dialogTitle = computed(() =>
  props.mode === 'reset'
    ? t('workbench.resetBook.confirmTitle')
    : t('workbench.reRecognize.confirmTitle'),
)

const dialogDesc = computed(() => {
  if (props.mode === 'reset') {
    return hasImpactItems.value
      ? t('workbench.resetBook.confirmDescImpact')
      : t('workbench.resetBook.confirmDesc')
  }
  return t('workbench.reRecognize.confirmDesc')
})

const confirmText = computed(() =>
  props.mode === 'reset'
    ? t('workbench.resetBook.confirmBtn')
    : t('workbench.reRecognize.confirmBtn'),
)
</script>

<template>
  <ConfirmDialog
    v-model:open="open"
    :title="dialogTitle"
    :description="dialogDesc"
    :confirm-text="confirmText"
    variant="destructive"
    :busy="busy"
    :close-on-confirm="false"
    confirm-test-id="re-recognize-confirm-btn"
    @confirm="emit('confirm')"
    @cancel="emit('cancel')"
  >
    <ul
      v-if="impact && hasImpactItems"
      class="list-disc space-y-1 pl-4 text-caption text-foreground"
    >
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
