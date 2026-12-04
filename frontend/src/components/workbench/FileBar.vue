<script setup lang="ts">
import { computed } from 'vue'
import { AlertTriangle, CheckCircle2, RotateCcw } from '@lucide/vue'
import AppButton from '@/components/base/button/AppButton.vue'
import SelectField, { type SelectOption } from '@/components/common/SelectField.vue'
import StatusBadge from '@/components/common/StatusBadge.vue'
import EncodingPicker from '@/components/workbench/EncodingPicker.vue'
import { t } from '@/lib/i18n'
import { formatCount, formatRunesCount } from '@/presentation/format'
import { getPresetDisplayName } from '@/presentation/task'
import type { PresetItem } from '@/types/preset'
import type { BookManifest } from '@/types/workbench'

const props = withDefaults(
  defineProps<{
    book: BookManifest
    supportedCharsets: readonly string[]
    recipes: readonly PresetItem[]
    selectedRecipeId: string
    diagnosticsCount: number
    hasDiagnosticErrors?: boolean
    diagnosticsOpen: boolean
    busy?: boolean
  }>(),
  { hasDiagnosticErrors: undefined, busy: false },
)

const emit = defineEmits<{
  'change-encoding': [charset: string]
  'select-recipe': [presetId: string]
  'toggle-diagnostics': []
  'reset-book': []
}>()

const recipeOptions = computed<SelectOption[]>(() => [
  { value: '', label: t('workbench.recipeCustom') },
  ...props.recipes.map((item) => ({
    value: item.id,
    label: getPresetDisplayName(item),
  })),
])

const hasErrors = computed(
  () => props.hasDiagnosticErrors ?? props.book.diagnostics.some((d) => d.severity === 'error'),
)

const isLowConfidenceEncoding = computed(
  () =>
    !props.book.source.isMerged &&
    props.book.source.encoding.method === 'detect' &&
    props.book.source.encoding.confidence < 0.85,
)

const hasBookChanges = computed(
  () =>
    props.book.stats.editedChapters > 0 ||
    props.book.stats.trashedChapters > 0 ||
    props.book.stats.cleanAppliedCount > 0 ||
    Boolean(props.book.stats.structureModified) ||
    props.book.recognition.mode !== 'auto' ||
    props.book.recognition.markdownHeadings === 'redetect',
)
</script>

<template>
  <header
    data-testid="workbench-file-bar"
    class="flex shrink-0 flex-wrap items-center justify-between gap-2.5 border-b border-border bg-card/85 px-4 py-1.5"
  >
    <div class="flex min-w-0 items-center gap-2.5">
      <StatusBadge v-if="book.source.isMerged" tone="brand">
        {{ t('workbench.mergeSessionBadge') }}
      </StatusBadge>

      <div class="flex min-w-0 items-center gap-2 text-caption text-muted-foreground tabular-nums">
        <span class="truncate">{{ formatRunesCount(book.stats.runes) }}</span>
        <span aria-hidden="true">·</span>
        <span class="shrink-0">{{
          t('workbench.stats.chaptersCount', { count: formatCount(book.stats.chapters) })
        }}</span>
      </div>

      <EncodingPicker
        v-if="isLowConfidenceEncoding"
        :encoding="book.source.encoding"
        :supported-charsets="supportedCharsets"
        @select="emit('change-encoding', $event)"
      />
    </div>

    <div class="flex shrink-0 items-center gap-2">
      <AppButton
        v-if="hasBookChanges"
        type="button"
        variant="ghost"
        size="sm"
        :disabled="busy"
        data-testid="workbench-reset-book-btn"
        class="text-muted-foreground hover:text-foreground"
        @click="emit('reset-book')"
      >
        <RotateCcw class="size-3.5" aria-hidden="true" />
        <span>{{ t('workbench.resetBookBtn') }}</span>
      </AppButton>

      <AppButton
        type="button"
        variant="outline"
        size="sm"
        data-testid="workbench-diagnostics-toggle"
        :aria-expanded="diagnosticsOpen"
        :class="[
          'tabular-nums',
          diagnosticsCount === 0
            ? 'border-tone-success-border bg-tone-success-soft/70 text-tone-success-fg hover:bg-tone-success-soft'
            : hasErrors
              ? 'border-tone-danger-border bg-tone-danger-soft/75 text-tone-danger-fg hover:bg-tone-danger-soft'
              : 'border-tone-warning-border bg-tone-warning-soft/75 text-tone-warning-fg hover:bg-tone-warning-soft',
          diagnosticsOpen && 'ring-2 ring-ring/30',
        ]"
        @click="emit('toggle-diagnostics')"
      >
        <CheckCircle2 v-if="diagnosticsCount === 0" class="size-3.5" aria-hidden="true" />
        <AlertTriangle v-else class="size-3.5" aria-hidden="true" />
        <span>
          {{
            diagnosticsCount === 0
              ? t('workbench.stats.noDiagnostics')
              : t('workbench.stats.diagnosticsCount', { count: formatCount(diagnosticsCount) })
          }}
        </span>
      </AppButton>

      <SelectField
        v-if="recipes.length > 0"
        size="sm"
        class="w-44"
        :options="recipeOptions"
        :model-value="selectedRecipeId"
        :aria-label="t('workbench.recipeQuickSelect')"
        test-id="workbench-recipe-select"
        @update:model-value="emit('select-recipe', $event)"
      />
    </div>
  </header>
</template>
