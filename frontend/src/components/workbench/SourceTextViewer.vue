<script setup lang="ts">
import { ref } from 'vue'
import { Copy, Loader2, ScissorsLineDashed } from '@lucide/vue'
import { useContextMenu, type MenuEntry } from '@/components/base/context-menu'
import ChapterEndNav from '@/components/workbench/ChapterEndNav.vue'
import HighlightedText from '@/components/workbench/HighlightedText.vue'
import SourceTextLine from '@/components/workbench/SourceTextLine.vue'
import SourceWindowBanner from '@/components/workbench/SourceWindowBanner.vue'
import { useSourceViewerModel } from '@/components/workbench/sourceViewerModel'
import { useSourceViewerVirtual } from '@/components/workbench/sourceViewerVirtual'
import { useCopyFeedback } from '@/composables/useCopyFeedback'
import { useDelayedLoading } from '@/composables/useDelayedLoading'
import { t } from '@/lib/i18n'
import type { TextHighlightSpec } from '@/types/search'
import type { ReadingSettings } from '@/types/settings'
import type { ChapterEntry } from '@/types/workbench'

const props = withDefaults(
  defineProps<{
    chapter: ChapterEntry | null
    prevChapter?: ChapterEntry | null
    nextChapter?: ChapterEntry | null
    lines: readonly string[]
    startLine: number
    totalLines?: number
    hasPrev?: boolean
    truncated: boolean
    loading: boolean
    loadingMore?: boolean
    loadMoreError?: boolean
    autoLoadCapped?: boolean
    highlightLine: number | null
    highlightSeq?: number
    restoreLine?: number | null
    restoreSeq?: number
    textHighlight?: TextHighlightSpec | null
    readingSettings?: ReadingSettings | null
    monoFont: boolean
    focusMode?: boolean
    busy?: boolean
  }>(),
  {
    prevChapter: null,
    nextChapter: null,
    totalLines: 0,
    loadingMore: false,
    loadMoreError: false,
    autoLoadCapped: false,
    highlightSeq: 0,
    restoreLine: null,
    restoreSeq: 0,
    textHighlight: null,
    readingSettings: null,
    focusMode: false,
    busy: false,
  },
)

const emit = defineEmits<{
  'load-more': []
  'load-prev': []
  'prev-chapter': []
  'next-chapter': []
  'visible-line-change': [line: number]
  'restore-applied': []
  'request-split': [payload: { line: number; text: string }]
}>()

const scrollRef = ref<HTMLElement | null>(null)
const showSlowLoading = useDelayedLoading(() => props.loading)
const { copy } = useCopyFeedback()
const contextMenu = useContextMenu()
const activeContextLine = ref(-1)

const model = useSourceViewerModel(
  props,
  () => virtualizer.value.getVirtualItems(),
  () => ({ open: contextMenu.isOpen.value, line: activeContextLine.value }),
)

const readViewerSelection = (): string => {
  if (typeof window === 'undefined' || !scrollRef.value) return ''
  const selection = window.getSelection()
  if (!selection || selection.isCollapsed || !selection.anchorNode) return ''
  if (!scrollRef.value.contains(selection.anchorNode)) return ''
  const text = selection.toString()
  return text.trim().length > 0 ? text : ''
}

const openLineContextMenu = (event: MouseEvent, actualLine: number, text: string) => {
  const selectedText = readViewerSelection()
  const canSplit = model.canSplitLine(actualLine)
  const entries: MenuEntry[] = [
    {
      type: 'label',
      key: 'line-label',
      label: t('workbench.preview.diffLine', { line: String(actualLine + 1) }),
      mono: true,
    },
  ]
  if (canSplit) {
    entries.push(
      {
        type: 'item',
        key: 'split',
        label: t('workbench.preview.contextSplitHere'),
        icon: ScissorsLineDashed,
        iconTone: 'brand',
        testId: 'source-context-split-btn',
        onSelect: () => emit('request-split', { line: actualLine, text }),
      },
      { type: 'separator', key: 'sep-split' },
    )
  }
  entries.push({
    type: 'item',
    key: 'copy',
    label: selectedText
      ? t('workbench.preview.contextCopySelection')
      : t('workbench.preview.contextCopyLine'),
    icon: Copy,
    iconTone: 'muted',
    testId: 'source-context-copy-btn',
    onSelect: () => void copy(selectedText || text, 'source-line'),
  })

  activeContextLine.value = actualLine
  contextMenu.open(event, entries, {
    ariaLabel: t('workbench.preview.contextMenuAria'),
    testId: 'source-line-context-menu',
    onClose: () => {
      activeContextLine.value = -1
    },
  })
}

const { virtualizer, measureRow, scrollProgress } = useSourceViewerVirtual({
  scrollRef,
  getChapterId: () => props.chapter?.id ?? '',
  getLines: () => props.lines,
  getStartLine: () => props.startLine,
  getTotalLines: () => model.effectiveTotalLines.value,
  getMonoFont: () => props.monoFont,
  getGutterWidthClass: () => model.gutterWidthClass.value,
  getReadingMetrics: () => model.readingMetrics.value,
  getTypographyKey: () => model.typographyKey.value,
  getLoading: () => props.loading,
  getHighlightLine: () => props.highlightLine,
  getHighlightSeq: () => props.highlightSeq,
  getRestoreLine: () => props.restoreLine,
  getRestoreSeq: () => props.restoreSeq,
  canAutoLoad: () =>
    Boolean(props.chapter) &&
    props.truncated &&
    !props.loading &&
    !props.loadingMore &&
    !props.loadMoreError &&
    !props.autoLoadCapped,
  onContextInvalidate: () => contextMenu.close(),
  onLoadMore: () => emit('load-more'),
  onVisibleLineChange: (line) => emit('visible-line-change', line),
  onRestoreApplied: () => emit('restore-applied'),
})

const triggerSplit = (actualLine: number, text: string) => {
  contextMenu.close()
  emit('request-split', { line: actualLine, text })
}
</script>

<template>
  <div v-if="chapter" class="@container relative flex min-h-0 flex-1 flex-col">
    <div
      v-if="focusMode"
      data-testid="focus-reading-progress-bar"
      aria-hidden="true"
      class="pointer-events-none absolute inset-x-0 top-0 z-10 h-0.5 bg-border-subtle/50"
    >
      <div
        class="h-full w-full origin-left bg-tone-brand-solid/65 transition-transform duration-150 ease-out"
        :style="{ transform: `scaleX(${scrollProgress})` }"
      />
    </div>

    <div
      ref="scrollRef"
      data-testid="source-text-scroll"
      :data-reading-mode="monoFont ? 'raw' : 'reading'"
      :class="[
        'min-h-0 flex-1 overflow-x-hidden overflow-y-auto transition-opacity duration-150',
        monoFont ? 'px-1.5 py-2' : focusMode ? 'px-4 py-8 @[560px]:px-8' : 'px-1.5 py-3',
        showSlowLoading && 'opacity-65',
      ]"
    >
      <div :class="!monoFont && focusMode && 'reading-measure'">
        <SourceWindowBanner
          v-if="hasPrev"
          class="mb-2"
          :message="t('workbench.preview.prevWindowNotice')"
          :button-label="t('workbench.preview.loadPrev')"
          :loading="loadingMore"
          test-id="preview-load-prev"
          @action="emit('load-prev')"
        />

        <h2
          v-if="model.showChapterHeading.value"
          data-testid="source-chapter-heading"
          :class="[
            'break-words rounded-sm text-foreground',
            highlightLine === -1 &&
              (model.isHeadingSearchFocus.value ? 'bg-muted/55' : 'bg-tone-warning-soft/75'),
            monoFont
              ? 'mb-2 border-b border-border-subtle px-3 pb-2 font-mono text-caption font-semibold'
              : 'reading-surface px-4 pt-1 pb-5 text-reading-title font-semibold tracking-tight [text-wrap:balance] @[560px]:px-6',
          ]"
        >
          <HighlightedText
            :text="chapter.title"
            :matcher="model.highlightMatcher.value"
            :spans="model.highlightSpansByLine.value?.get(-1) ?? null"
            :active-match-col="
              model.isHeadingSearchFocus.value ? textHighlight?.activeMatchCol : null
            "
          />
        </h2>

        <div
          v-if="lines.length === 0 && !loading"
          data-testid="source-empty-chapter-body"
          class="px-6 py-10 text-center text-caption text-muted-foreground"
        >
          {{ t('workbench.preview.emptyChapterBody') }}
        </div>

        <div
          v-else-if="lines.length > 0"
          class="relative w-full"
          :style="{ height: `${virtualizer.getTotalSize()}px` }"
          @contextmenu.prevent
        >
          <div
            v-for="row in model.visibleRows.value"
            :key="row.key"
            :ref="measureRow"
            :data-index="row.index"
            :data-source-line="row.lineNumber"
            :class="[
              'absolute top-0 left-0 flex w-full items-start rounded-sm transition-colors duration-150',
              monoFont
                ? 'min-h-7 gap-3.5 py-0.5 pr-3 pl-1.5 font-mono text-caption leading-6'
                : row.isBlank
                  ? 'h-2.5 px-4 py-0 @[560px]:px-6'
                  : 'reading-paragraph px-4 @[560px]:px-6',
              row.isHighlighted
                ? row.isSearchFocus
                  ? 'bg-muted/55'
                  : 'bg-tone-warning-soft/75'
                : row.contextActive
                  ? 'bg-muted/55'
                  : monoFont && 'has-[>[data-split-trigger]:is(:hover,:focus-visible)]:bg-muted/35',
            ]"
            :style="{ transform: `translateY(${row.start}px)` }"
            @contextmenu="openLineContextMenu($event, row.actualLine, row.rawText)"
          >
            <SourceTextLine
              :line-number="row.lineNumber"
              :raw-text="row.rawText"
              :gutter-width-class="model.gutterWidthClass.value"
              :mono-font="monoFont"
              :show-gutter="model.showGutter.value"
              :first-line-indent="model.firstLineIndent.value"
              :can-split="row.canSplit"
              :is-title="false"
              :is-blank="row.isBlank"
              :highlight-matcher="model.highlightMatcher.value"
              :highlight-spans="row.highlightSpans"
              :active-match-col="row.activeMatchCol"
              @split="triggerSplit(row.actualLine, row.rawText)"
            />
          </div>
        </div>

        <SourceWindowBanner
          v-if="truncated"
          class="mt-3"
          :message="model.footerNotice.value.message"
          :button-label="model.footerNotice.value.button"
          :loading="loadingMore"
          show-spinner
          test-id="preview-load-more"
          @action="emit('load-more')"
        />
      </div>

      <ChapterEndNav
        v-if="model.showChapterEndNav.value"
        :prev-chapter="prevChapter"
        :next-chapter="nextChapter"
        @prev-chapter="emit('prev-chapter')"
        @next-chapter="emit('next-chapter')"
      />
    </div>

    <div
      v-if="showSlowLoading"
      data-testid="source-preview-loading-overlay"
      class="pointer-events-none absolute top-3 right-3 flex items-center justify-center rounded-md border border-border bg-card/90 p-1.5 text-muted-foreground shadow-sm backdrop-blur-xs"
    >
      <Loader2 class="size-3.5 motion-safe:animate-spin" aria-hidden="true" />
    </div>
  </div>
  <div
    v-else-if="loading"
    class="flex min-h-0 flex-1 items-center justify-center text-muted-foreground"
  >
    <Loader2 v-if="showSlowLoading" class="size-5 motion-safe:animate-spin" aria-hidden="true" />
  </div>
  <div
    v-else
    class="flex min-h-0 flex-1 items-center justify-center px-6 text-center text-caption text-muted-foreground"
  >
    {{ t('workbench.preview.empty') }}
  </div>
</template>
