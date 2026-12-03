<script setup lang="ts">
import { computed } from 'vue'
import { BookOpen, ChevronLeft, ChevronRight, GitCompareArrows, Pencil, Pilcrow } from '@lucide/vue'
import AppButton from '@/components/base/button/AppButton.vue'
import SegmentedControl from '@/components/common/SegmentedControl.vue'
import StatusBadge from '@/components/common/StatusBadge.vue'
import { t } from '@/lib/i18n'
import { formatChapterTitle, formatCount } from '@/presentation/format'
import type {
  ChapterEditorStatus,
  ChapterEntry,
  ContentViewMode,
  PreviewViewMode,
} from '@/types/workbench'

const props = withDefaults(
  defineProps<{
    chapter: ChapterEntry | null
    previewMode: PreviewViewMode
    contentMode: ContentViewMode
    editorStatus?: ChapterEditorStatus
    chapterDiffOpen?: boolean
    canPrevChapter?: boolean
    canNextChapter?: boolean
  }>(),
  {
    editorStatus: 'idle',
    chapterDiffOpen: false,
    canPrevChapter: false,
    canNextChapter: false,
  },
)

const emit = defineEmits<{
  'update:previewMode': [mode: PreviewViewMode]
  'update:contentMode': [mode: ContentViewMode]
  'toggle-chapter-diff': []
  'prev-chapter': []
  'next-chapter': []
}>()

const modeOptions = computed(() => [
  {
    value: 'source' as const,
    label: t('workbench.preview.modeSource'),
    testId: 'preview-mode-source',
  },
  {
    value: 'diff' as const,
    label: t('workbench.preview.modeDiff'),
    testId: 'preview-toggle-diff',
  },
  {
    value: 'output' as const,
    label: t('workbench.preview.modeOutput'),
    testId: 'preview-mode-output',
  },
])

const contentOptions = computed(() => [
  {
    value: 'reading' as const,
    label: t('workbench.preview.modeReading'),
    testId: 'content-mode-reading',
  },
  {
    value: 'raw' as const,
    label: t('workbench.preview.modeRaw'),
    testId: 'content-mode-raw',
  },
  {
    value: 'edit' as const,
    label: t('workbench.preview.modeEdit'),
    testId: 'content-mode-edit',
  },
])

const headingLabel = computed(() => (props.chapter ? formatChapterTitle(props.chapter) : ''))

const lineCountLabel = computed(() =>
  props.chapter
    ? t('workbench.preview.lineCount', { count: formatCount(props.chapter.lines) })
    : '',
)

const headingTooltip = computed(() => {
  if (!headingLabel.value) return undefined
  return lineCountLabel.value
    ? `${headingLabel.value} · ${lineCountLabel.value}`
    : headingLabel.value
})

const editorBadge = computed(() => {
  if (props.previewMode !== 'source' || props.contentMode !== 'edit') return null
  switch (props.editorStatus) {
    case 'dirty':
      return { tone: 'warning' as const, label: t('workbench.editor.statusDirty') }
    case 'saving':
      return { tone: 'info' as const, label: t('workbench.editor.statusSaving') }
    case 'saved':
      return { tone: 'success' as const, label: t('workbench.editor.statusSaved') }
    case 'error':
      return { tone: 'danger' as const, label: t('workbench.editor.statusError') }
    default:
      return null
  }
})
</script>

<template>
  <div
    class="@container flex h-11 shrink-0 items-center justify-between gap-2 border-b border-border bg-card/85 px-3"
  >
    <div class="flex min-w-0 flex-1 items-center gap-2 overflow-hidden">
      <div v-if="previewMode === 'source' && chapter" class="flex shrink-0 items-center gap-0.5">
        <AppButton
          type="button"
          variant="ghost"
          size="icon-xs"
          :disabled="!canPrevChapter"
          :aria-label="t('workbench.preview.prevChapterAria')"
          :title="t('workbench.preview.prevChapterAria')"
          data-testid="preview-prev-chapter"
          @click="emit('prev-chapter')"
        >
          <ChevronLeft class="size-3.5" aria-hidden="true" />
        </AppButton>
        <AppButton
          type="button"
          variant="ghost"
          size="icon-xs"
          :disabled="!canNextChapter"
          :aria-label="t('workbench.preview.nextChapterAria')"
          :title="t('workbench.preview.nextChapterAria')"
          data-testid="preview-next-chapter"
          @click="emit('next-chapter')"
        >
          <ChevronRight class="size-3.5" aria-hidden="true" />
        </AppButton>
      </div>

      <span
        class="min-w-0 truncate text-caption font-semibold text-foreground"
        :title="headingTooltip"
      >
        {{
          previewMode === 'source'
            ? headingLabel || t('workbench.preview.title')
            : previewMode === 'diff'
              ? t('workbench.preview.modeDiff')
              : t('workbench.preview.modeOutput')
        }}
      </span>

      <span
        v-if="previewMode === 'source' && lineCountLabel"
        data-testid="preview-line-count"
        class="hidden shrink-0 text-micro text-muted-foreground tabular-nums @[640px]:inline"
      >
        {{ lineCountLabel }}
      </span>

      <StatusBadge
        v-if="editorBadge"
        :tone="editorBadge.tone"
        variant="soft"
        size="xs"
        data-testid="toolbar-editor-status"
        class="hidden shrink-0 @[480px]:inline-flex"
      >
        {{ editorBadge.label }}
      </StatusBadge>
    </div>

    <div class="flex shrink-0 items-center gap-1.5">
      <AppButton
        v-if="previewMode === 'source' && (chapter?.edited || chapterDiffOpen)"
        type="button"
        size="xs"
        :variant="chapterDiffOpen ? 'secondary' : 'ghost'"
        :aria-pressed="chapterDiffOpen"
        data-testid="preview-toggle-chapter-diff"
        class="h-7 px-2 text-micro"
        @click="emit('toggle-chapter-diff')"
      >
        <GitCompareArrows class="size-3.5" aria-hidden="true" />
        <span class="hidden @[520px]:inline">{{ t('workbench.diff.toggleBtn') }}</span>
      </AppButton>

      <SegmentedControl
        v-if="previewMode === 'source'"
        size="xs"
        :model-value="contentMode"
        :options="contentOptions"
        :aria-label="t('workbench.preview.contentModeAria')"
        @update:model-value="emit('update:contentMode', $event)"
      >
        <template #option="{ option }">
          <BookOpen v-if="option.value === 'reading'" class="size-3" aria-hidden="true" />
          <Pilcrow v-else-if="option.value === 'raw'" class="size-3" aria-hidden="true" />
          <Pencil v-else class="size-3" aria-hidden="true" />
          <span class="hidden @[500px]:inline">{{ option.label }}</span>
        </template>
      </SegmentedControl>

      <SegmentedControl
        size="xs"
        :model-value="previewMode"
        :options="modeOptions"
        :aria-label="t('workbench.preview.modeAria')"
        @update:model-value="emit('update:previewMode', $event)"
      />
    </div>
  </div>
</template>
