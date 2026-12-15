<script setup lang="ts">
import { computed } from 'vue'
import { CornerLeftUp, ScissorsLineDashed, SlidersHorizontal, Trash2 } from '@lucide/vue'
import AppButton from '@/components/base/button/AppButton.vue'
import { t } from '@/lib/i18n'
import { formatDiagnosticActionLabel } from '@/presentation/diagnostics'
import type { RuleDisplayRef } from '@/presentation/task'
import type { HeadingLevel } from '@/types/recipe'
import type { DiagnosticAction, DiagnosticCandidate } from '@/types/workbench'

export interface DisplayDiagnosticItem {
  key: string
  code: string
  nodeId: string | null
  chapterIndex: number | null
  chapterLabel: string | null
  showChapterLabel: boolean
  detail: string
  line: number | null
  isActive: boolean
  candidates: readonly DiagnosticCandidate[]
  actions: readonly DiagnosticAction[]
}

const props = withDefaults(
  defineProps<{
    item: DisplayDiagnosticItem
    index: number
    totalChapters?: number
    rules?: readonly RuleDisplayRef[]
    busy?: boolean
  }>(),
  {
    totalChapters: 0,
    rules: () => [],
    busy: false,
  },
)

const emit = defineEmits<{
  'jump-chapter': [chapterId: string, line: number | null]
  'split-candidate': [chapterId: string, line: number, title: string, level: HeadingLevel]
  'attach-chapter': [chapterId: string]
  'delete-chapters': [chapterIds: string[]]
  'switch-rule': [ruleId: string]
  'open-recognition': []
}>()

const resolveDeleteIds = (action: DiagnosticAction): string[] => {
  if (action.chapterIds && action.chapterIds.length > 0) return [...action.chapterIds]
  return props.item.nodeId ? [props.item.nodeId] : []
}

const inlineActions = computed(() =>
  props.item.actions.filter((action) => {
    if (action.kind === 'split_at_line') return false
    if (action.kind === 'attach_previous') {
      return Boolean(props.item.nodeId && (props.item.chapterIndex ?? 0) > 1)
    }
    if (action.kind === 'delete_chapter') {
      const ids = resolveDeleteIds(action)
      if (ids.length === 0) return false
      return props.totalChapters <= 0 || ids.length < props.totalChapters
    }
    if (action.kind === 'switch_rule') {
      return Boolean(action.ruleId)
    }
    return action.kind === 'open_recognition'
  }),
)

const candidateSplitSpec = (cand: DiagnosticCandidate): { title: string; level: HeadingLevel } => {
  const matchedAction = props.item.actions.find(
    (action) => action.kind === 'split_at_line' && action.line === cand.line,
  )
  return {
    title: matchedAction?.title || cand.text,
    level: matchedAction?.level ?? 3,
  }
}

const triggerAction = (action: DiagnosticAction) => {
  if (props.busy) return
  switch (action.kind) {
    case 'attach_previous':
      if (props.item.nodeId) emit('attach-chapter', props.item.nodeId)
      break
    case 'delete_chapter': {
      const ids = resolveDeleteIds(action)
      if (ids.length > 0) emit('delete-chapters', ids)
      break
    }
    case 'switch_rule':
      if (action.ruleId) emit('switch-rule', action.ruleId)
      break
    case 'open_recognition':
      emit('open-recognition')
      break
  }
}
</script>

<template>
  <div class="space-y-1">
    <div class="flex items-center gap-1.5">
      <button
        v-if="item.nodeId && item.chapterIndex !== null"
        type="button"
        :data-testid="`diagnostic-item-${item.code}-${index}`"
        :class="[
          'flex min-w-0 flex-1 cursor-pointer items-center justify-between gap-2 rounded-lg px-2 py-1 text-left text-caption transition-colors',
          item.isActive
            ? 'bg-tone-brand-soft/65 text-foreground ring-1 ring-tone-brand-border/50'
            : 'text-foreground hover:bg-muted/70',
        ]"
        @click="emit('jump-chapter', item.nodeId, item.line)"
      >
        <span class="flex min-w-0 flex-1 items-center gap-1.5">
          <span
            v-if="item.showChapterLabel && item.chapterLabel"
            class="max-w-44 shrink-0 truncate font-medium text-foreground"
          >
            {{ item.chapterLabel }}
          </span>
          <span
            :class="[
              'min-w-0 flex-1 truncate',
              item.showChapterLabel ? 'text-muted-foreground' : 'text-foreground',
            ]"
          >
            {{ item.detail }}
          </span>
        </span>
        <span
          class="flex shrink-0 items-center gap-1.5 font-mono text-micro text-muted-foreground tabular-nums"
        >
          <span v-if="item.line !== null">
            {{ t('diagnostics.lineTag', { line: String(item.line + 1) }) }}
          </span>
          <span>
            {{ t('diagnostics.chapterPosition', { index: String(item.chapterIndex) }) }}
          </span>
        </span>
      </button>

      <div
        v-else
        :data-testid="`diagnostic-static-${item.code}-${index}`"
        class="flex min-w-0 flex-1 items-center justify-between gap-2 rounded-lg px-2 py-1 text-left text-caption text-muted-foreground"
      >
        <span class="min-w-0 flex-1 truncate">{{ item.detail }}</span>
      </div>

      <div v-if="inlineActions.length > 0" class="flex shrink-0 items-center gap-1">
        <AppButton
          v-for="(action, actIdx) in inlineActions"
          :key="`${action.kind}-${action.ruleId ?? ''}-${actIdx}`"
          type="button"
          size="xs"
          variant="outline"
          :disabled="busy"
          :data-testid="`diagnostic-action-${item.code}-${index}-${action.kind}`"
          class="active:scale-[0.96]"
          @click.stop="triggerAction(action)"
        >
          <CornerLeftUp
            v-if="action.kind === 'attach_previous'"
            class="size-3"
            aria-hidden="true"
          />
          <Trash2 v-else-if="action.kind === 'delete_chapter'" class="size-3" aria-hidden="true" />
          <SlidersHorizontal v-else class="size-3" aria-hidden="true" />
          <span>{{ formatDiagnosticActionLabel(action, rules) }}</span>
        </AppButton>
      </div>
    </div>

    <div
      v-if="item.nodeId && item.candidates.length > 0"
      :data-testid="`diagnostic-candidates-${item.code}-${index}`"
      class="ml-2 space-y-1 border-l border-border-subtle pl-2.5"
    >
      <div class="text-micro font-medium text-muted-foreground">
        {{ t('diagnostics.candidatesLabel') }}
      </div>
      <div
        v-for="(cand, cIdx) in item.candidates"
        :key="`${cand.line}-${cIdx}`"
        class="flex items-center justify-between gap-2 rounded-md bg-surface-1 px-2 py-1 text-micro"
      >
        <button
          type="button"
          :data-testid="`diagnostic-candidate-jump-${item.code}-${index}-${cIdx}`"
          class="flex min-w-0 flex-1 cursor-pointer items-center gap-2 text-left text-foreground transition-colors hover:text-tone-brand-fg"
          @click="emit('jump-chapter', item.nodeId, cand.line)"
        >
          <span class="shrink-0 font-mono text-muted-foreground tabular-nums">
            {{ t('diagnostics.lineTag', { line: String(cand.line + 1) }) }}
          </span>
          <span class="min-w-0 flex-1 truncate">{{ cand.text }}</span>
        </button>
        <AppButton
          type="button"
          size="xs"
          variant="ghost"
          :disabled="busy"
          :data-testid="`diagnostic-candidate-split-${item.code}-${index}-${cIdx}`"
          class="h-6 shrink-0 px-1.5 text-micro text-tone-brand-fg active:scale-[0.96]"
          @click.stop="
            emit(
              'split-candidate',
              item.nodeId,
              cand.line,
              candidateSplitSpec(cand).title,
              candidateSplitSpec(cand).level,
            )
          "
        >
          <ScissorsLineDashed class="size-3" aria-hidden="true" />
          <span>{{ t('diagnostics.actions.splitHere') }}</span>
        </AppButton>
      </div>
    </div>
  </div>
</template>
