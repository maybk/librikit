<script setup lang="ts">
import { computed, nextTick, ref, useTemplateRef, watch } from 'vue'
import { AlertTriangle, Check, FileText } from '@lucide/vue'
import ChapterActionMenu from '@/components/workbench/ChapterActionMenu.vue'
import { OUTLINE_SELECT_ATTR } from '@/components/workbench/outlineFocus'
import {
  MANUAL_SPLIT_RULE_ID,
  type ChapterDiagnosticBadge,
  type SplitBoundaryMarker,
} from '@/domain/workbench'
import { t } from '@/lib/i18n'
import { formatChapterDiagnosticTooltip } from '@/presentation/diagnostics'
import { formatChapterTitle, formatCount } from '@/presentation/format'
import type { HeadingLevel } from '@/types/recipe'
import type { ChapterEntry, DiagnosticSeverity } from '@/types/workbench'

const props = withDefaults(
  defineProps<{
    chapter: ChapterEntry
    chapterIndex: number
    totalChapters: number
    selected: boolean
    multiSelected: boolean
    contextActive?: boolean
    batchSelectMode?: boolean
    filteredOut?: boolean
    diagnosticSeverity?: DiagnosticSeverity | null
    diagnosticBadge?: ChapterDiagnosticBadge | null
    splitBoundary?: SplitBoundaryMarker | null
    editing: boolean
  }>(),
  {
    contextActive: false,
    batchSelectMode: false,
    filteredOut: false,
    diagnosticSeverity: null,
    diagnosticBadge: null,
    splitBoundary: null,
  },
)

const emit = defineEmits<{
  select: []
  'toggle-multi': []
  'range-select': []
  'view-diff': []
  revert: []
  'attach-previous': []
  'attach-next': []
  'set-level': [value: HeadingLevel]
  delete: []
  'start-edit': []
  'commit-edit': [title: string]
  'cancel-edit': []
  'restore-focus': []
  contextmenu: []
}>()

const draftTitle = ref(props.chapter.title)
let editFinished = false
const inputEl = useTemplateRef<HTMLInputElement>('inputEl')

watch(
  () => props.editing,
  async (editing) => {
    if (editing) {
      editFinished = false
      draftTitle.value = props.chapter.title
      await nextTick()
      inputEl.value?.focus()
      inputEl.value?.select()
    }
  },
)

const isManualSplit = computed(() => props.chapter.ruleId === MANUAL_SPLIT_RULE_ID)
const resolvedDiagSeverity = computed(
  () => props.diagnosticBadge?.severity ?? props.diagnosticSeverity ?? null,
)
const diagnosticTooltip = computed(() =>
  props.diagnosticBadge?.codes.length
    ? formatChapterDiagnosticTooltip(props.diagnosticBadge.codes)
    : undefined,
)

const indentPadding = computed(() => {
  if (props.chapter.kind === 'front_matter' || props.chapter.kind === 'full_text') return 'pl-2'
  switch (props.chapter.level) {
    case 1:
      return 'pl-2'
    case 2:
      return 'pl-4'
    case 3:
      return 'pl-6'
    default:
      return 'pl-8'
  }
})

const displayLabel = computed(() => formatChapterTitle(props.chapter))

const handleRowClick = (ev: MouseEvent) => {
  if (ev.shiftKey) {
    emit('range-select')
    return
  }
  if (ev.metaKey || ev.ctrlKey || props.batchSelectMode) {
    emit('toggle-multi')
    return
  }
  emit('select')
}

const finishEditing = (commit: boolean, restoreFocus = false) => {
  if (editFinished) return
  editFinished = true
  const trimmed = draftTitle.value.trim()
  if (commit && trimmed && trimmed !== props.chapter.title) {
    emit('commit-edit', trimmed)
  } else {
    emit('cancel-edit')
  }
  if (restoreFocus) emit('restore-focus')
}

const handleEditEnter = (ev: KeyboardEvent) => {
  if (ev.isComposing) return
  ev.preventDefault()
  ev.stopPropagation()
  finishEditing(true, true)
}
</script>

<template>
  <div
    :data-testid="`outline-row-${chapter.id}`"
    :data-split-start="splitBoundary?.isFirstInFile ? String(splitBoundary.fileIndex) : undefined"
    :class="[
      'group relative flex h-9 cursor-pointer items-center gap-1.5 rounded-lg pr-1.5 text-caption transition-colors select-none',
      indentPadding,
      splitBoundary?.isFirstInFile &&
        splitBoundary.fileIndex > 1 &&
        'before:pointer-events-none before:absolute before:inset-x-2 before:top-0 before:h-px before:bg-tone-brand-border/70',
      selected
        ? 'bg-tone-brand-soft/80 text-foreground ring-1 ring-tone-brand-border/60'
        : multiSelected || contextActive
          ? 'bg-muted/80 text-foreground'
          : 'hover:bg-muted/60',
    ]"
    @click="handleRowClick"
    @dblclick.stop="!batchSelectMode && emit('start-edit')"
    @contextmenu="emit('contextmenu')"
  >
    <button
      v-if="batchSelectMode"
      type="button"
      :aria-pressed="multiSelected"
      :aria-label="displayLabel"
      :data-testid="`outline-checkbox-${chapter.id}`"
      :class="[
        'inline-flex size-4 shrink-0 cursor-pointer items-center justify-center rounded-sm border transition-colors',
        multiSelected
          ? 'border-primary bg-primary text-primary-foreground'
          : 'border-border-strong bg-background hover:border-tone-brand-border',
      ]"
      @click.stop="emit('toggle-multi')"
    >
      <Check v-if="multiSelected" class="size-3" aria-hidden="true" />
    </button>

    <span v-else class="inline-flex size-4 shrink-0 items-center justify-center">
      <FileText
        :class="[
          'size-3.5',
          chapter.level <= 2 ? 'text-tone-brand-fg' : 'text-muted-foreground/75',
        ]"
        aria-hidden="true"
      />
    </span>

    <input
      v-if="editing"
      ref="inputEl"
      v-model="draftTitle"
      type="text"
      class="h-6 min-w-0 flex-1 rounded-sm border border-ring bg-background px-1.5 text-caption text-foreground outline-none"
      :aria-label="t('workbench.outline.renameField')"
      @click.stop
      @keydown.enter="handleEditEnter"
      @keydown.esc.prevent.stop="finishEditing(false, true)"
      @blur="finishEditing(true)"
    />
    <button
      v-else
      type="button"
      :[OUTLINE_SELECT_ATTR]="chapter.id"
      :aria-current="selected ? 'true' : undefined"
      :title="
        filteredOut ? `${displayLabel} (${t('workbench.outline.filteredOutTag')})` : displayLabel
      "
      :data-filtered-out="filteredOut ? 'true' : undefined"
      :class="[
        'h-full min-w-0 flex-1 cursor-pointer truncate rounded-sm text-left outline-none focus-visible:ring-2 focus-visible:ring-ring/60 focus-visible:ring-inset',
        filteredOut && 'text-muted-foreground opacity-45',
        !filteredOut && chapter.level <= 2 && 'font-semibold text-foreground',
      ]"
    >
      {{ displayLabel }}
    </button>

    <span
      v-if="chapter.edited"
      :title="t('workbench.outline.editedDotTitle')"
      data-testid="outline-edited-dot"
      class="size-1.5 shrink-0 rounded-full bg-tone-info-fg"
    />

    <span
      v-if="splitBoundary?.isFirstInFile"
      :title="splitBoundary.fileName"
      data-testid="outline-split-badge"
      class="inline-flex min-h-4 shrink-0 items-center rounded-sm bg-tone-brand-soft px-1 py-0.5 font-mono text-[10px] leading-3 font-medium text-tone-brand-fg tabular-nums"
    >
      <span class="leading-none text-box-cap">
        #{{ String(splitBoundary.fileIndex).padStart(2, '0') }}
      </span>
    </span>

    <span
      v-if="isManualSplit"
      class="inline-flex min-h-4 shrink-0 items-center rounded-sm bg-tone-info-soft px-1 py-0.5 text-[10px] leading-3 font-medium text-tone-info-fg"
    >
      {{ t('workbench.outline.manualSplitTag') }}
    </span>

    <span
      v-if="resolvedDiagSeverity"
      :title="diagnosticTooltip"
      data-testid="outline-diagnostic-icon"
      class="inline-flex shrink-0 items-center"
    >
      <AlertTriangle
        :class="[
          'size-3.5 shrink-0',
          resolvedDiagSeverity === 'error'
            ? 'text-tone-danger-fg'
            : resolvedDiagSeverity === 'warning'
              ? 'text-tone-warning-fg'
              : 'text-tone-info-fg',
        ]"
        aria-hidden="true"
      />
    </span>

    <span class="shrink-0 text-right font-mono text-micro text-muted-foreground tabular-nums">
      {{ formatCount(chapter.runes) }}
    </span>

    <ChapterActionMenu
      :level="chapter.level"
      :edited="Boolean(chapter.edited)"
      :allow-level-edit="chapter.kind === 'heading' || chapter.kind === 'special'"
      :can-attach-previous="chapterIndex > 0"
      :can-attach-next="chapterIndex >= 0 && chapterIndex < totalChapters - 1"
      :can-delete="totalChapters > 1"
      @rename="emit('start-edit')"
      @view-diff="emit('view-diff')"
      @revert="emit('revert')"
      @attach-previous="emit('attach-previous')"
      @attach-next="emit('attach-next')"
      @set-level="emit('set-level', $event)"
      @delete="emit('delete')"
    />
  </div>
</template>
