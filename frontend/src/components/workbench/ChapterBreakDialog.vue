<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Loader2 } from '@lucide/vue'
import AppInput from '@/components/base/AppInput.vue'
import AppButton from '@/components/base/button/AppButton.vue'
import AppDialog from '@/components/common/AppDialog.vue'
import FieldGroup from '@/components/common/FieldGroup.vue'
import SelectField, { type SelectOption } from '@/components/common/SelectField.vue'
import { suggestSplitTitleFromLine } from '@/domain/workbench'
import { t } from '@/lib/i18n'
import type { HeadingLevel } from '@/types/recipe'

const open = defineModel<boolean>('open', { required: true })

export interface SplitBreakPayload {
  line: number
  title: string
  level: HeadingLevel
}

const props = defineProps<{
  line: number
  lineText: string
  busy?: boolean
  splitAtLine?: (payload: SplitBreakPayload) => Promise<boolean>
}>()

const title = ref('')
const level = ref<HeadingLevel>(3)
const submitting = ref(false)
const isBusy = computed(() => Boolean(props.busy || submitting.value))

const levelOptions = computed<SelectOption[]>(() => [
  { value: '1', label: t('workbench.outline.levelPart') },
  { value: '2', label: t('workbench.outline.levelVolume') },
  { value: '3', label: t('workbench.outline.levelChapter') },
  { value: '4', label: t('workbench.outline.levelSection') },
])

watch(
  () => [open.value, props.line, props.lineText] as const,
  ([isOpen, line, lineText]) => {
    if (!isOpen) return
    const fallback = t('workbench.preview.diffLine', { line: String(line + 1) })
    title.value = suggestSplitTitleFromLine(lineText, fallback)
    level.value = 3
  },
  { immediate: true },
)

const handleConfirm = async () => {
  if (isBusy.value || !props.splitAtLine) return
  const trimmed = title.value.trim()
  if (!trimmed) return
  submitting.value = true
  try {
    const ok = await props.splitAtLine({ line: props.line, title: trimmed, level: level.value })
    if (ok) open.value = false
  } finally {
    submitting.value = false
  }
}

const handleLevelChange = (val: string) => {
  const n = Number.parseInt(val, 10)
  if (n === 1 || n === 2 || n === 3 || n === 4) {
    level.value = n as HeadingLevel
  }
}
</script>

<template>
  <AppDialog
    v-model:open="open"
    :title="t('workbench.preview.splitDialogTitle')"
    :description="t('workbench.preview.splitDialogDesc', { line: String(line + 1) })"
    :busy="isBusy"
    size="sm"
    data-testid="chapter-break-dialog"
  >
    <div class="space-y-3.5">
      <div class="space-y-1">
        <div class="text-micro font-medium text-muted-foreground">
          {{ t('workbench.preview.splitLinePreviewLabel') }}
        </div>
        <div
          class="rounded-lg border border-border-subtle bg-surface-2/60 px-3 py-2 font-mono text-caption text-foreground break-words"
        >
          {{ lineText.trim() || ' ' }}
        </div>
      </div>

      <FieldGroup :label="t('workbench.preview.splitTitleLabel')" vertical>
        <AppInput
          v-model="title"
          size="sm"
          :disabled="isBusy"
          data-testid="chapter-break-title-input"
          :placeholder="t('workbench.preview.splitTitlePlaceholder')"
          @keydown.enter.prevent="handleConfirm"
        />
      </FieldGroup>

      <FieldGroup :label="t('workbench.preview.splitLevelLabel')" vertical>
        <SelectField
          size="sm"
          class="w-full"
          :disabled="isBusy"
          :options="levelOptions"
          :model-value="String(level)"
          test-id="chapter-break-level-select"
          @update:model-value="handleLevelChange"
        />
      </FieldGroup>
    </div>

    <template #footer>
      <AppButton variant="outline" size="sm" :disabled="isBusy" @click="open = false">
        {{ t('common.cancel') }}
      </AppButton>
      <AppButton
        size="sm"
        :disabled="isBusy || !title.trim()"
        :aria-busy="isBusy || undefined"
        data-testid="chapter-break-confirm-btn"
        @click="handleConfirm"
      >
        <Loader2 v-if="isBusy" class="size-3.5 motion-safe:animate-spin" aria-hidden="true" />
        <span>{{ t('workbench.preview.splitConfirmBtn') }}</span>
      </AppButton>
    </template>
  </AppDialog>
</template>
