<script setup lang="ts">
import { ref } from 'vue'
import { Loader2, Sparkles } from '@lucide/vue'
import AppButton from '@/components/base/button/AppButton.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import { t } from '@/lib/i18n'
import { formatCount } from '@/presentation/format'
import type { BookCleanReport } from '@/types/workbench'

const props = withDefaults(
  defineProps<{
    report?: BookCleanReport | null
    cleanAppliedCount?: number
    applying?: boolean
    disabled?: boolean
    applyClean?: () => Promise<boolean>
  }>(),
  {
    report: null,
    cleanAppliedCount: 0,
    applying: false,
    disabled: false,
    applyClean: undefined,
  },
)

const applyConfirmOpen = ref(false)
const submitting = ref(false)

const handleConfirmApply = async () => {
  if (submitting.value || props.applying || !props.applyClean) return
  submitting.value = true
  try {
    const ok = await props.applyClean()
    if (ok) applyConfirmOpen.value = false
  } finally {
    submitting.value = false
  }
}
</script>

<template>
  <div class="space-y-2 rounded-lg border border-border bg-card p-3">
    <div
      class="flex flex-wrap items-center justify-between gap-2 text-micro text-muted-foreground tabular-nums"
    >
      <span v-if="report?.changed">
        {{ t('steps.clean.previewSummary', { count: formatCount(report.changedChapters) }) }}
      </span>
      <span v-else>{{ t('workbench.notices.cleanNoChanges') }}</span>
      <span v-if="cleanAppliedCount > 0" class="text-tone-info-fg">
        {{ t('steps.clean.appliedSummary', { count: String(cleanAppliedCount) }) }}
      </span>
    </div>
    <AppButton
      type="button"
      size="sm"
      variant="secondary"
      class="w-full"
      data-testid="clean-apply-btn"
      :disabled="disabled || applying || submitting || !report?.changed"
      :aria-busy="applying || submitting || undefined"
      @click="applyConfirmOpen = true"
    >
      <Loader2
        v-if="applying || submitting"
        class="size-3.5 motion-safe:animate-spin"
        aria-hidden="true"
      />
      <Sparkles v-else class="size-3.5" aria-hidden="true" />
      <span>
        {{
          applying || submitting ? t('steps.clean.applyingBtn') : t('steps.clean.applyToBookBtn')
        }}
      </span>
    </AppButton>

    <ConfirmDialog
      v-model:open="applyConfirmOpen"
      :title="t('steps.clean.applyConfirmTitle')"
      :description="
        t('steps.clean.applyConfirmDesc', { count: formatCount(report?.changedChapters ?? 0) })
      "
      :confirm-text="t('steps.clean.applyConfirmBtn')"
      variant="destructive"
      :busy="submitting || applying"
      :confirm-disabled="!report?.changed"
      :close-on-confirm="false"
      confirm-test-id="clean-apply-confirm-btn"
      @confirm="handleConfirmApply"
    />
  </div>
</template>
