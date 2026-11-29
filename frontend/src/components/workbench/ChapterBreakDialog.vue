<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import AppInput from '@/components/base/AppInput.vue'
import AppButton from '@/components/base/button/AppButton.vue'
import AppDialog from '@/components/common/AppDialog.vue'
import FieldGroup from '@/components/common/FieldGroup.vue'
import SelectField, { type SelectOption } from '@/components/common/SelectField.vue'
import { suggestSplitTitleFromLine } from '@/domain/workbench'
import { t } from '@/lib/i18n'
import type { HeadingLevel } from '@/types/recipe'

const open = defineModel<boolean>('open', { required: true })

const props = defineProps<{
  line: number
  lineText: string
  busy?: boolean
}>()

const emit = defineEmits<{
  confirm: [payload: { line: number; title: string; level: HeadingLevel }]
}>()

const title = ref('')
const level = ref<HeadingLevel>(3)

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

const handleConfirm = () => {
  const trimmed = title.value.trim()
  if (!trimmed) return
  emit('confirm', { line: props.line, title: trimmed, level: level.value })
  open.value = false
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
    :busy="busy"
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
          data-testid="chapter-break-title-input"
          :placeholder="t('workbench.preview.splitTitlePlaceholder')"
          @keydown.enter.prevent="handleConfirm"
        />
      </FieldGroup>

      <FieldGroup :label="t('workbench.preview.splitLevelLabel')" vertical>
        <SelectField
          size="sm"
          class="w-full"
          :options="levelOptions"
          :model-value="String(level)"
          test-id="chapter-break-level-select"
          @update:model-value="handleLevelChange"
        />
      </FieldGroup>
    </div>

    <template #footer>
      <AppButton variant="outline" size="sm" :disabled="busy" @click="open = false">
        {{ t('common.cancel') }}
      </AppButton>
      <AppButton
        size="sm"
        :disabled="busy || !title.trim()"
        data-testid="chapter-break-confirm-btn"
        @click="handleConfirm"
      >
        {{ t('workbench.preview.splitConfirmBtn') }}
      </AppButton>
    </template>
  </AppDialog>
</template>
