<script setup lang="ts">
import { computed, ref } from 'vue'
import { AlertTriangle, ArrowLeft, GitCompareArrows, Loader2, RotateCcw } from '@lucide/vue'
import AppButton from '@/components/base/button/AppButton.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import EmptyState from '@/components/common/EmptyState.vue'
import StatusBadge from '@/components/common/StatusBadge.vue'
import { useDelayedLoading } from '@/composables/useDelayedLoading'
import { t } from '@/lib/i18n'
import { formatChapterTitle } from '@/presentation/format'
import type { ChapterDiff, ChapterEntry, DiffHunk, DiffOp } from '@/types/workbench'

const props = defineProps<{
  chapter: ChapterEntry | null
  diff: ChapterDiff | null
  loading: boolean
  reverting: boolean
  revertChapter?: () => Promise<boolean>
}>()

const emit = defineEmits<{
  'revert-hunk': [hunkIndex: number]
  close: []
}>()

const showSlowLoading = useDelayedLoading(() => props.loading)
const revertConfirmOpen = ref(false)
const revertSubmitting = ref(false)

const chapterTitle = computed(() => formatChapterTitle(props.chapter, props.diff?.currentTitle))

const isOversizeBodyDiff = computed(() =>
  Boolean(
    props.diff &&
    props.diff.bodyChanged &&
    props.diff.hunks.length === 0 &&
    props.diff.truncated &&
    props.diff.canRevert,
  ),
)

const hasVisibleDiff = computed(() =>
  Boolean(
    props.diff &&
    (props.diff.titleChanged || props.diff.hunks.length > 0 || isOversizeBodyDiff.value),
  ),
)

const baselineMissing = computed(() =>
  Boolean(
    props.diff &&
    ((props.diff.bodyChanged && props.diff.hunks.length === 0 && !isOversizeBodyDiff.value) ||
      (props.chapter?.edited && !props.diff.canRevert)),
  ),
)

const formatRange = (start: number, lines: number): string => {
  if (lines <= 0) return '—'
  if (lines === 1) return `L${start + 1}`
  return `L${start + 1}-${start + lines}`
}

const hunkRangeLabel = (hunk: DiffHunk): string =>
  t('workbench.diff.hunkRange', {
    oldRange: formatRange(hunk.oldStart, hunk.oldLines),
    newRange: formatRange(hunk.newStart, hunk.newLines),
  })

const lineRowClass = (op: DiffOp): string => {
  if (op === 'delete') return 'bg-tone-danger-soft/35 text-foreground'
  if (op === 'insert') return 'bg-tone-success-soft/35 text-foreground'
  return 'bg-card text-foreground/85'
}

const lineMarkerClass = (op: DiffOp): string => {
  if (op === 'delete') return 'text-tone-danger-fg'
  if (op === 'insert') return 'text-tone-success-fg'
  return 'text-muted-foreground/50'
}

const lineMarker = (op: DiffOp): string => {
  if (op === 'delete') return '-'
  if (op === 'insert') return '+'
  return ' '
}

const spanClass = (op: DiffOp): string => {
  if (op === 'delete') return 'rounded-sm bg-tone-danger-soft text-tone-danger-fg'
  if (op === 'insert') return 'rounded-sm bg-tone-success-soft text-tone-success-fg'
  return ''
}

const confirmRevertAll = async () => {
  if (revertSubmitting.value || props.reverting || !props.revertChapter) return
  revertSubmitting.value = true
  try {
    const ok = await props.revertChapter()
    if (ok) revertConfirmOpen.value = false
  } finally {
    revertSubmitting.value = false
  }
}
</script>

<template>
  <div data-testid="chapter-diff-view" class="flex min-h-0 flex-1 flex-col bg-background">
    <div
      class="flex shrink-0 items-center justify-between gap-2 border-b border-border bg-surface-2/60 px-4 py-2"
    >
      <div class="flex min-w-0 items-center gap-2">
        <GitCompareArrows class="size-3.5 shrink-0 text-tone-brand-fg" aria-hidden="true" />
        <span class="truncate text-caption font-medium text-foreground">
          {{ t('workbench.diff.headerTitle') }}
        </span>
        <StatusBadge v-if="diff?.titleChanged" tone="info" variant="soft" size="xs">
          {{ t('workbench.diff.titleChangedBadge') }}
        </StatusBadge>
        <StatusBadge
          v-if="diff?.addedLines"
          tone="success"
          variant="soft"
          size="xs"
          mono
          data-testid="chapter-diff-added-count"
        >
          +{{ diff.addedLines }}
        </StatusBadge>
        <StatusBadge
          v-if="diff?.deletedLines"
          tone="danger"
          variant="soft"
          size="xs"
          mono
          data-testid="chapter-diff-deleted-count"
        >
          -{{ diff.deletedLines }}
        </StatusBadge>
      </div>

      <div class="flex shrink-0 items-center gap-1.5">
        <AppButton
          v-if="diff?.canRevert"
          type="button"
          size="xs"
          variant="outline"
          :disabled="reverting || loading"
          data-testid="chapter-diff-revert-all-btn"
          class="h-7 px-2 text-micro"
          @click="revertConfirmOpen = true"
        >
          <RotateCcw class="size-3" aria-hidden="true" />
          <span>{{ t('workbench.diff.revertAllBtn') }}</span>
        </AppButton>
        <AppButton
          type="button"
          size="xs"
          variant="ghost"
          data-testid="chapter-diff-close-btn"
          class="h-7 px-2 text-micro"
          @click="emit('close')"
        >
          <ArrowLeft class="size-3" aria-hidden="true" />
          <span>{{ t('workbench.diff.closeBtn') }}</span>
        </AppButton>
      </div>
    </div>

    <div
      v-if="loading && !diff"
      class="flex min-h-0 flex-1 items-center justify-center text-muted-foreground"
    >
      <Loader2 v-if="showSlowLoading" class="size-5 motion-safe:animate-spin" aria-hidden="true" />
    </div>

    <div
      v-else-if="!diff || !hasVisibleDiff"
      class="flex min-h-0 flex-1 items-center justify-center p-6"
    >
      <EmptyState
        :icon="GitCompareArrows"
        :title="
          baselineMissing ? t('workbench.diff.baselineUnavailable') : t('workbench.diff.noChanges')
        "
      >
        <template #actions>
          <AppButton size="sm" variant="outline" @click="emit('close')">
            {{ t('workbench.diff.closeBtn') }}
          </AppButton>
        </template>
      </EmptyState>
    </div>

    <div v-else class="min-h-0 flex-1 space-y-3 overflow-y-auto p-4">
      <div
        v-if="isOversizeBodyDiff"
        data-testid="chapter-diff-oversize-banner"
        class="flex items-center gap-2 rounded-lg border border-tone-warning-border bg-tone-warning-soft/50 px-3 py-2 text-caption text-tone-warning-fg"
      >
        <AlertTriangle class="size-4 shrink-0" aria-hidden="true" />
        <span>{{ t('workbench.diff.oversizeNotice') }}</span>
      </div>

      <div
        v-else-if="diff.truncated"
        class="flex items-center gap-2 rounded-lg border border-tone-warning-border bg-tone-warning-soft/50 px-3 py-2 text-caption text-tone-warning-fg"
      >
        <AlertTriangle class="size-4 shrink-0" aria-hidden="true" />
        <span>{{ t('workbench.diff.truncatedNotice') }}</span>
      </div>

      <div
        v-if="diff.bodyChanged && diff.hunks.length === 0 && !isOversizeBodyDiff"
        data-testid="chapter-diff-missing-baseline-banner"
        class="flex items-center gap-2 rounded-lg border border-tone-warning-border bg-tone-warning-soft/50 px-3 py-2 text-caption text-tone-warning-fg"
      >
        <AlertTriangle class="size-4 shrink-0" aria-hidden="true" />
        <span>{{ t('workbench.diff.baselineUnavailable') }}</span>
      </div>

      <div
        v-if="diff.titleChanged"
        data-testid="chapter-diff-title-card"
        class="overflow-hidden rounded-lg border border-border bg-card"
      >
        <div
          class="border-b border-border-subtle bg-surface-2/60 px-3 py-1.5 text-micro font-medium text-muted-foreground"
        >
          {{ t('workbench.diff.titleSection') }}
        </div>
        <div class="divide-y divide-border-subtle font-mono text-caption">
          <div class="flex gap-2 bg-tone-danger-soft/35 px-3 py-1.5">
            <span class="w-3 shrink-0 select-none text-tone-danger-fg">-</span>
            <span class="min-w-0 flex-1 break-all text-foreground">{{ diff.originalTitle }}</span>
          </div>
          <div class="flex gap-2 bg-tone-success-soft/35 px-3 py-1.5">
            <span class="w-3 shrink-0 select-none text-tone-success-fg">+</span>
            <span class="min-w-0 flex-1 break-all text-foreground">{{ diff.currentTitle }}</span>
          </div>
        </div>
      </div>

      <div
        v-for="hunk in diff.hunks"
        :key="`${diff.bookRevision}-${hunk.index}`"
        :data-testid="`chapter-diff-hunk-${hunk.index}`"
        class="overflow-hidden rounded-lg border border-border bg-card"
      >
        <div
          class="flex items-center justify-between gap-2 border-b border-border-subtle bg-surface-2/60 px-3 py-1.5"
        >
          <span class="font-mono text-micro text-muted-foreground tabular-nums">
            {{ hunkRangeLabel(hunk) }}
          </span>
          <AppButton
            type="button"
            size="xs"
            variant="ghost"
            :disabled="reverting"
            :data-testid="`chapter-diff-revert-hunk-${hunk.index}`"
            class="h-6 px-2 text-micro text-tone-brand-fg hover:bg-tone-brand-soft/70"
            @click="emit('revert-hunk', hunk.index)"
          >
            <RotateCcw class="size-3" aria-hidden="true" />
            <span>{{ t('workbench.diff.revertHunkBtn') }}</span>
          </AppButton>
        </div>

        <div class="overflow-x-auto font-mono text-caption leading-6">
          <div
            v-for="(line, lineIdx) in hunk.lines"
            :key="`${hunk.index}-${lineIdx}`"
            :class="['flex items-start px-2 py-0.5', lineRowClass(line.op)]"
          >
            <span
              class="w-10 shrink-0 pr-2 text-right text-micro text-muted-foreground/70 select-none tabular-nums"
            >
              {{ line.oldLine >= 0 ? line.oldLine + 1 : '' }}
            </span>
            <span
              class="w-10 shrink-0 pr-2 text-right text-micro text-muted-foreground/70 select-none tabular-nums"
            >
              {{ line.newLine >= 0 ? line.newLine + 1 : '' }}
            </span>
            <span
              :class="[
                'w-4 shrink-0 text-center font-semibold select-none',
                lineMarkerClass(line.op),
              ]"
            >
              {{ lineMarker(line.op) }}
            </span>
            <div class="min-w-0 flex-1 break-words whitespace-pre-wrap">
              <template v-if="line.spans && line.spans.length > 0">
                <span v-for="(span, sIdx) in line.spans" :key="sIdx" :class="spanClass(span.op)">{{
                  span.text
                }}</span>
              </template>
              <template v-else>{{ line.text || ' ' }}</template>
            </div>
          </div>
        </div>
      </div>
    </div>

    <ConfirmDialog
      v-model:open="revertConfirmOpen"
      :title="t('workbench.diff.revertConfirmTitle')"
      :description="t('workbench.diff.revertConfirmDesc', { title: chapterTitle })"
      :confirm-text="t('workbench.diff.revertConfirmBtn')"
      variant="destructive"
      :busy="revertSubmitting || reverting"
      :close-on-confirm="false"
      confirm-test-id="chapter-diff-revert-confirm-btn"
      @confirm="confirmRevertAll"
    />
  </div>
</template>
