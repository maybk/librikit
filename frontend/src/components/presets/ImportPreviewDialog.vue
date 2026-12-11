<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { FileUp, Loader2 } from '@lucide/vue'
import AppTextarea from '@/components/base/AppTextarea.vue'
import AppButton from '@/components/base/button/AppButton.vue'
import AppDialog from '@/components/common/AppDialog.vue'
import FieldGroup from '@/components/common/FieldGroup.vue'
import InlineAlert from '@/components/common/InlineAlert.vue'
import SegmentedControl from '@/components/common/SegmentedControl.vue'
import StatusBadge from '@/components/common/StatusBadge.vue'
import { t } from '@/lib/i18n'
import { getPresetDisplayName } from '@/presentation/task'
import type { ImportConflictStrategy, ImportPreviewEntry } from '@/types/preset'
import { validateImportPayload } from '@/validate/preset'

const open = defineModel<boolean>('open', { required: true })

const props = defineProps<{
  previewImport: (rawJson: string) => Promise<ImportPreviewEntry[] | null>
  confirmImport: (rawJson: string, strategy: ImportConflictStrategy) => Promise<boolean>
}>()

const rawJson = ref('')
const parsedRawJson = ref('')
const entries = ref<ImportPreviewEntry[]>([])
const conflictStrategy = ref<ImportConflictStrategy>('rename')
const busy = ref(false)
const localError = ref('')
const fileInputEl = ref<HTMLInputElement | null>(null)

watch(open, (isOpen) => {
  if (!isOpen) {
    rawJson.value = ''
    parsedRawJson.value = ''
    entries.value = []
    localError.value = ''
  }
})

watch(rawJson, (next) => {
  if (parsedRawJson.value && next !== parsedRawJson.value) {
    parsedRawJson.value = ''
    entries.value = []
    localError.value = ''
  }
})

const conflictOptions = computed(() => [
  { value: 'rename' as const, label: t('presets.importDialog.conflictRename') },
  { value: 'skip' as const, label: t('presets.importDialog.conflictSkip') },
])

const validCount = computed(() => entries.value.filter((e) => e.status !== 'invalid').length)

const handleFileSelected = async (ev: Event) => {
  const input = ev.target as HTMLInputElement | null
  const file = input?.files?.[0]
  if (!file) return
  try {
    rawJson.value = await file.text()
    localError.value = ''
    await handleParse()
  } catch {
    localError.value = t('presets.importDialog.fileReadFailed')
  } finally {
    if (input) input.value = ''
  }
}

const handleParse = async () => {
  if (busy.value) return
  const payload = rawJson.value
  const issue = validateImportPayload(payload)
  if (issue) {
    localError.value = t('presets.notices.importFailed')
    parsedRawJson.value = ''
    entries.value = []
    return
  }
  localError.value = ''
  busy.value = true
  try {
    const res = await props.previewImport(payload)
    if (rawJson.value !== payload) return
    parsedRawJson.value = res ? payload : ''
    entries.value = res ?? []
  } finally {
    busy.value = false
  }
}

const handleConfirm = async () => {
  if (busy.value || validCount.value === 0 || rawJson.value !== parsedRawJson.value) return
  busy.value = true
  try {
    const ok = await props.confirmImport(parsedRawJson.value, conflictStrategy.value)
    if (ok) open.value = false
  } finally {
    busy.value = false
  }
}
</script>

<template>
  <AppDialog
    v-model:open="open"
    :title="t('presets.importDialog.title')"
    :description="t('presets.importDialog.description')"
    :busy="busy"
    size="lg"
  >
    <div class="space-y-4">
      <FieldGroup :label="t('presets.importDialog.pasteLabel')" vertical>
        <AppTextarea
          v-model="rawJson"
          rows="6"
          mono
          :disabled="busy"
          data-testid="preset-import-textarea"
          :placeholder="t('presets.importDialog.pastePlaceholder')"
        />
      </FieldGroup>

      <div class="flex flex-wrap items-center justify-between gap-2">
        <div class="flex items-center gap-2">
          <input
            ref="fileInputEl"
            type="file"
            accept=".json,application/json"
            class="hidden"
            @change="handleFileSelected"
          />
          <AppButton
            size="sm"
            variant="outline"
            :disabled="busy"
            data-testid="preset-import-file-btn"
            @click="fileInputEl?.click()"
          >
            <FileUp class="size-3.5" aria-hidden="true" />
            <span>{{ t('presets.importDialog.loadFileBtn') }}</span>
          </AppButton>
          <AppButton
            size="sm"
            variant="outline"
            :disabled="!rawJson.trim() || busy"
            data-testid="preset-import-parse-btn"
            @click="handleParse"
          >
            {{ t('presets.importDialog.parseBtn') }}
          </AppButton>
        </div>

        <SegmentedControl
          v-if="entries.length > 0"
          v-model="conflictStrategy"
          :options="conflictOptions"
          :disabled="busy"
          size="xs"
        />
      </div>

      <InlineAlert v-if="localError" tone="danger" :message="localError" />

      <div
        v-if="entries.length > 0"
        data-testid="preset-import-preview-list"
        class="max-h-56 divide-y divide-border-subtle overflow-y-auto rounded-lg border border-border bg-surface-2/50"
      >
        <div
          v-for="(entry, idx) in entries"
          :key="`${entry.item.id}-${idx}`"
          class="flex items-center justify-between gap-2 px-3 py-2 text-caption"
        >
          <div class="min-w-0 flex-1">
            <div class="truncate font-medium text-foreground">
              {{ getPresetDisplayName(entry.item) }}
            </div>
            <div
              v-if="entry.warning"
              class="truncate text-micro text-tone-warning-fg"
              :title="entry.warning"
            >
              {{ entry.warning }}
            </div>
          </div>
          <div class="flex shrink-0 items-center gap-1.5">
            <StatusBadge tone="neutral">
              {{
                entry.sourceKind === 'legado'
                  ? t('presets.importDialog.sourceLegado')
                  : t('presets.importDialog.sourceLibrikit')
              }}
            </StatusBadge>
            <StatusBadge
              :tone="
                entry.status === 'new'
                  ? 'success'
                  : entry.status === 'conflict'
                    ? 'warning'
                    : 'danger'
              "
            >
              {{
                entry.status === 'new'
                  ? t('presets.importDialog.statusNew')
                  : entry.status === 'conflict'
                    ? t('presets.importDialog.statusConflict')
                    : t('presets.importDialog.statusInvalid')
              }}
            </StatusBadge>
          </div>
        </div>
      </div>
    </div>

    <template #footer>
      <AppButton variant="outline" size="sm" :disabled="busy" @click="open = false">
        {{ t('common.cancel') }}
      </AppButton>
      <AppButton
        size="sm"
        :disabled="validCount === 0 || busy || rawJson !== parsedRawJson"
        :aria-busy="busy || undefined"
        data-testid="preset-import-confirm-btn"
        @click="handleConfirm"
      >
        <Loader2 v-if="busy" class="size-3.5 motion-safe:animate-spin" aria-hidden="true" />
        <span>{{ t('presets.importDialog.confirmBtn', { count: String(validCount) }) }}</span>
      </AppButton>
    </template>
  </AppDialog>
</template>
