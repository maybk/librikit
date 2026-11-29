<script setup lang="ts">
import { computed, nextTick, ref, useTemplateRef, watch } from 'vue'
import { AlertTriangle, Check, CornerLeftDown, CornerLeftUp, EyeOff, FileText } from '@lucide/vue'
import DispositionMenu from '@/components/workbench/DispositionMenu.vue'
import { OUTLINE_SELECT_ATTR } from '@/components/workbench/outlineFocus'
import { MANUAL_SPLIT_RULE_ID, type SplitBoundaryMarker } from '@/domain/workbench'
import { t } from '@/lib/i18n'
import { formatCount } from '@/presentation/format'
import type { HeadingLevel } from '@/types/recipe'
import type { DiagnosticSeverity, Disposition, OutlineNode } from '@/types/workbench'

const props = withDefaults(
  defineProps<{
    node: OutlineNode
    title: string
    disposition: Disposition
    level: HeadingLevel
    selected: boolean
    multiSelected: boolean
    batchSelectMode?: boolean
    filteredOut?: boolean
    diagnosticSeverity?: DiagnosticSeverity | null
    splitBoundary?: SplitBoundaryMarker | null
    editing: boolean
  }>(),
  {
    batchSelectMode: false,
    filteredOut: false,
    diagnosticSeverity: null,
    splitBoundary: null,
  },
)

const emit = defineEmits<{
  select: []
  'toggle-multi': []
  'range-select': []
  'set-disposition': [value: Disposition]
  'set-level': [value: HeadingLevel]
  'remove-manual-split': []
  'start-edit': []
  'commit-edit': [title: string]
  'cancel-edit': []
  'restore-focus': []
}>()

const draftTitle = ref(props.title)
let editFinished = false
const inputEl = useTemplateRef<HTMLInputElement>('inputEl')

watch(
  () => props.editing,
  async (editing) => {
    if (editing) {
      editFinished = false
      draftTitle.value = props.title
      await nextTick()
      inputEl.value?.focus()
      inputEl.value?.select()
    }
  },
)

const isManualSplit = computed(() => props.node.ruleId === MANUAL_SPLIT_RULE_ID)

const indentPadding = computed(() => {
  if (props.node.kind === 'front_matter' || props.node.kind === 'full_text') return 'pl-2'
  switch (props.level) {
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

const displayLabel = computed(() => {
  if (props.title) return props.title
  if (props.node.kind === 'front_matter') return t('workbench.outline.frontMatter')
  if (props.node.kind === 'full_text') return t('workbench.outline.fullText')
  return props.node.id
})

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
  if (commit && trimmed && trimmed !== props.title) {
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
    :data-testid="`outline-row-${node.id}`"
    :data-split-start="splitBoundary?.isFirstInFile ? String(splitBoundary.fileIndex) : undefined"
    :class="[
      'group relative flex h-9 cursor-pointer items-center gap-1.5 rounded-lg pr-1.5 text-caption transition-colors select-none',
      indentPadding,
      splitBoundary?.isFirstInFile &&
        splitBoundary.fileIndex > 1 &&
        'before:pointer-events-none before:absolute before:inset-x-2 before:top-0 before:h-px before:bg-tone-brand-border/70',
      selected
        ? 'bg-tone-brand-soft/80 text-foreground ring-1 ring-tone-brand-border/60'
        : multiSelected
          ? 'bg-muted/80 text-foreground'
          : 'hover:bg-muted/60',
    ]"
    @click="handleRowClick"
    @dblclick.stop="!batchSelectMode && emit('start-edit')"
  >
    <button
      v-if="batchSelectMode"
      type="button"
      :aria-pressed="multiSelected"
      :aria-label="displayLabel"
      :data-testid="`outline-checkbox-${node.id}`"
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
      <EyeOff
        v-if="disposition === 'exclude'"
        class="size-3.5 text-muted-foreground"
        aria-hidden="true"
      />
      <CornerLeftUp
        v-else-if="disposition === 'attach_previous'"
        class="size-3.5 text-tone-warning-fg"
        aria-hidden="true"
      />
      <CornerLeftDown
        v-else-if="disposition === 'attach_next'"
        class="size-3.5 text-tone-info-fg"
        aria-hidden="true"
      />
      <FileText
        v-else
        :class="['size-3.5', level <= 2 ? 'text-tone-brand-fg' : 'text-muted-foreground/75']"
        aria-hidden="true"
      />
    </span>

    <input
      v-if="editing"
      ref="inputEl"
      v-model="draftTitle"
      type="text"
      class="h-6 min-w-0 flex-1 rounded-sm border border-ring bg-background px-1.5 text-caption text-foreground outline-none"
      @click.stop
      :aria-label="t('workbench.outline.renameField')"
      @keydown.enter="handleEditEnter"
      @keydown.esc.prevent.stop="finishEditing(false, true)"
      @blur="finishEditing(true)"
    />
    <button
      v-else
      type="button"
      :[OUTLINE_SELECT_ATTR]="node.id"
      :aria-current="selected ? 'true' : undefined"
      :title="
        filteredOut && disposition !== 'exclude'
          ? `${displayLabel} (${t('workbench.outline.filteredOutTag')})`
          : displayLabel
      "
      :data-filtered-out="filteredOut && disposition !== 'exclude' ? 'true' : undefined"
      :class="[
        'h-full min-w-0 flex-1 cursor-pointer truncate rounded-sm text-left outline-none focus-visible:ring-2 focus-visible:ring-ring/60 focus-visible:ring-inset',
        disposition === 'exclude' && 'text-muted-foreground line-through opacity-65',
        filteredOut && disposition !== 'exclude' && 'text-muted-foreground opacity-45',
        disposition === 'attach_previous' && !filteredOut && 'text-tone-warning-fg',
        disposition === 'attach_next' && !filteredOut && 'text-tone-info-fg',
        disposition === 'include' && !filteredOut && level <= 2 && 'font-semibold text-foreground',
      ]"
    >
      {{ displayLabel }}
    </button>

    <span
      v-if="splitBoundary?.isFirstInFile"
      :title="splitBoundary.fileName"
      data-testid="outline-split-badge"
      class="shrink-0 rounded-sm bg-tone-brand-soft px-1 py-0.5 font-mono text-[10px] leading-none font-medium text-tone-brand-fg tabular-nums"
    >
      #{{ String(splitBoundary.fileIndex).padStart(2, '0') }}
    </span>

    <span
      v-if="isManualSplit"
      class="shrink-0 rounded-sm bg-tone-info-soft px-1 py-0.5 text-[10px] leading-none font-medium text-tone-info-fg"
    >
      {{ t('workbench.outline.manualSplitTag') }}
    </span>

    <span
      v-if="disposition !== 'include'"
      :title="
        disposition === 'attach_next'
          ? t('workbench.disposition.attachNext')
          : disposition === 'attach_previous'
            ? t('workbench.disposition.attachPrevious')
            : t('workbench.disposition.exclude')
      "
      :class="[
        'shrink-0 rounded-sm px-1 py-0.5 text-[10px] leading-none font-medium',
        disposition === 'attach_next' && 'bg-tone-info-soft text-tone-info-fg',
        disposition === 'attach_previous' && 'bg-tone-warning-soft text-tone-warning-fg',
        disposition === 'exclude' && 'bg-muted text-muted-foreground',
      ]"
    >
      {{
        disposition === 'attach_next'
          ? t('workbench.disposition.attachNextShort')
          : disposition === 'attach_previous'
            ? t('workbench.disposition.attachPreviousShort')
            : t('workbench.disposition.excludeShort')
      }}
    </span>

    <AlertTriangle
      v-if="diagnosticSeverity"
      :class="[
        'size-3.5 shrink-0',
        diagnosticSeverity === 'error'
          ? 'text-tone-danger-fg'
          : diagnosticSeverity === 'warning'
            ? 'text-tone-warning-fg'
            : 'text-tone-info-fg',
      ]"
      aria-hidden="true"
    />

    <span class="shrink-0 text-right font-mono text-micro text-muted-foreground tabular-nums">
      {{ formatCount(node.runes) }}
    </span>

    <DispositionMenu
      :disposition="disposition"
      :level="level"
      :allow-level-edit="node.kind === 'heading' || node.kind === 'special'"
      :is-manual-split="isManualSplit"
      @set-disposition="emit('set-disposition', $event)"
      @set-level="emit('set-level', $event)"
      @remove-manual-split="emit('remove-manual-split')"
    />
  </div>
</template>
