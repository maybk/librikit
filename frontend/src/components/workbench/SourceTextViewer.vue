<script setup lang="ts">
import { computed, ref } from 'vue'
import { Loader2 } from '@lucide/vue'
import AppContextMenu from '@/components/base/AppContextMenu.vue'
import AppContextMenuTrigger from '@/components/base/AppContextMenuTrigger.vue'
import HighlightedText from '@/components/workbench/HighlightedText.vue'
import SourceLineContextMenu from '@/components/workbench/SourceLineContextMenu.vue'
import SourceTextLine from '@/components/workbench/SourceTextLine.vue'
import SourceWindowBanner from '@/components/workbench/SourceWindowBanner.vue'
import { getLineGutterWidthClass } from '@/components/workbench/lineGutter'
import { useSourceLineContextMenu } from '@/components/workbench/sourceLineContextMenu'
import { useSourceViewerVirtual } from '@/components/workbench/sourceViewerVirtual'
import { useDelayedLoading } from '@/composables/useDelayedLoading'
import { compileSearchMatcher } from '@/domain/workbench'
import { t } from '@/lib/i18n'
import type { TextHighlightSpec } from '@/types/search'
import type { ChapterEntry } from '@/types/workbench'

const props = withDefaults(
  defineProps<{
    chapter: ChapterEntry | null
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
    textHighlight?: TextHighlightSpec | null
    monoFont: boolean
    busy?: boolean
  }>(),
  {
    totalLines: 0,
    hasPrev: false,
    loadingMore: false,
    loadMoreError: false,
    autoLoadCapped: false,
    highlightSeq: 0,
    textHighlight: null,
    busy: false,
  },
)

const emit = defineEmits<{
  'load-more': []
  'load-prev': []
  'request-split': [payload: { line: number; text: string }]
}>()

const scrollRef = ref<HTMLElement | null>(null)
const effectiveTotalLines = computed(() =>
  Math.max(props.totalLines, props.chapter?.lines ?? 0, props.startLine + props.lines.length),
)

const canSplitLine = (actualLine: number): boolean => {
  if (!props.chapter || props.busy) return false
  const minLine = props.chapter.hasTitleLine ? 0 : 1
  return actualLine >= minLine && actualLine < effectiveTotalLines.value
}

const {
  contextMenu,
  closeContextMenu,
  prepareLineContextMenu,
  handleContextMenuOpenChange,
  handleContextSplit,
  handleContextCopy,
} = useSourceLineContextMenu({
  scrollRef,
  canSplitLine,
  onSplit: (payload) => emit('request-split', payload),
})

const gutterWidthClass = computed(() =>
  getLineGutterWidthClass(Math.max(1, effectiveTotalLines.value)),
)
const showSlowLoading = useDelayedLoading(() => props.loading)
const showChapterHeading = computed(() =>
  Boolean(props.chapter?.hasTitleLine && props.chapter.title && props.startLine === 0),
)

const highlightMatcher = computed(() => {
  const spec = props.textHighlight
  if (!spec || !spec.query) return null
  const compiled = compileSearchMatcher(spec.query, {
    matchCase: spec.matchCase,
    regex: spec.regex,
  })
  return compiled.ok ? compiled.matcher : null
})

const { virtualizer, measureRow } = useSourceViewerVirtual({
  scrollRef,
  getChapterId: () => props.chapter?.id ?? '',
  getLines: () => props.lines,
  getStartLine: () => props.startLine,
  getMonoFont: () => props.monoFont,
  getGutterWidthClass: () => gutterWidthClass.value,
  getLoading: () => props.loading,
  getHighlightLine: () => props.highlightLine,
  getHighlightSeq: () => props.highlightSeq,
  canAutoLoad: () =>
    Boolean(props.chapter) &&
    props.truncated &&
    !props.loading &&
    !props.loadingMore &&
    !props.loadMoreError &&
    !props.autoLoadCapped,
  onContextInvalidate: closeContextMenu,
  onLoadMore: () => emit('load-more'),
})

const visibleRows = computed(() => {
  const ctxOpen = contextMenu.value.open
  const ctxLine = contextMenu.value.line
  const activeLine = props.textHighlight?.activeLine ?? null
  const activeCol = props.textHighlight?.activeMatchCol ?? null
  return virtualizer.value.getVirtualItems().map((vRow) => {
    const actualLine = props.startLine + vRow.index
    const rawText = props.lines[vRow.index] ?? ''
    return {
      key: String(vRow.key),
      index: vRow.index,
      start: vRow.start,
      actualLine,
      lineNumber: actualLine + 1,
      rawText,
      isBlank: rawText.trim().length === 0,
      canSplit: canSplitLine(actualLine),
      isHighlighted: props.highlightLine === actualLine,
      activeMatchCol: activeLine === actualLine ? activeCol : null,
      contextActive: ctxOpen && ctxLine === actualLine,
    }
  })
})

const footerNotice = computed(() => {
  if (props.loadMoreError) {
    return {
      message: t('workbench.preview.loadMoreErrorNotice'),
      button: t('workbench.preview.retryLoadMore'),
    }
  }
  if (props.autoLoadCapped) {
    return {
      message: t('workbench.preview.autoLoadCappedNotice'),
      button: t('workbench.preview.loadNextSegment'),
    }
  }
  return {
    message: t('workbench.preview.truncatedNotice'),
    button: t('workbench.preview.loadMore'),
  }
})

const getRowLayoutClass = (isBlank: boolean): string =>
  props.monoFont
    ? 'min-h-7 gap-3.5 py-0.5 pl-1.5 pr-3 font-mono text-caption leading-6'
    : isBlank
      ? 'gap-4 pl-2 pr-5 @[560px]:gap-5 h-2.5 py-0'
      : 'gap-4 pl-2 pr-5 @[560px]:gap-5 py-1.5'

const triggerSplit = (actualLine: number, text: string) => {
  closeContextMenu()
  emit('request-split', { line: actualLine, text })
}
</script>

<template>
  <div v-if="chapter" class="@container relative flex min-h-0 flex-1 flex-col">
    <div
      ref="scrollRef"
      :class="[
        'min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-1.5 transition-opacity duration-150',
        monoFont ? 'py-2' : 'py-3',
        showSlowLoading && 'opacity-65',
      ]"
    >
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
        v-if="showChapterHeading"
        data-testid="source-chapter-heading"
        :class="[
          'break-words text-foreground',
          highlightLine === -1 &&
            (highlightMatcher ? 'rounded-sm bg-muted/55' : 'rounded-sm bg-tone-warning-soft/75'),
          monoFont
            ? 'mb-2 border-b border-border-subtle px-3 pb-2 font-mono text-caption font-semibold'
            : 'px-4 pt-1 pb-4 text-reading-title font-semibold tracking-tight @[560px]:px-6',
        ]"
      >
        <HighlightedText
          :text="chapter.title"
          :matcher="highlightMatcher"
          :active-match-col="textHighlight?.activeInTitle ? textHighlight.activeMatchCol : null"
        />
      </h2>

      <div
        v-if="lines.length === 0 && !loading"
        data-testid="source-empty-chapter-body"
        class="px-6 py-10 text-center text-caption text-muted-foreground"
      >
        {{ t('workbench.preview.emptyChapterBody') }}
      </div>

      <AppContextMenu v-else-if="lines.length > 0" @update:open="handleContextMenuOpenChange">
        <AppContextMenuTrigger as-child>
          <div class="relative w-full" :style="{ height: `${virtualizer.getTotalSize()}px` }">
            <div
              v-for="row in visibleRows"
              :key="row.key"
              :ref="measureRow"
              :data-index="row.index"
              :data-source-line="row.lineNumber"
              :class="[
                'group absolute top-0 left-0 flex w-full items-start rounded-sm hover:bg-muted/35',
                getRowLayoutClass(row.isBlank),
                row.isHighlighted && (highlightMatcher ? 'bg-muted/55' : 'bg-tone-warning-soft/75'),
                row.contextActive && !row.isHighlighted && 'bg-muted/55',
              ]"
              :style="{ transform: `translateY(${row.start}px)` }"
              @contextmenu="prepareLineContextMenu(row.actualLine, row.rawText)"
            >
              <SourceTextLine
                :line-number="row.lineNumber"
                :raw-text="row.rawText"
                :gutter-width-class="gutterWidthClass"
                :mono-font="monoFont"
                :can-split="row.canSplit"
                :is-title="false"
                :is-blank="row.isBlank"
                :context-active="row.contextActive"
                :highlight-matcher="highlightMatcher"
                :active-match-col="row.activeMatchCol"
                @split="triggerSplit(row.actualLine, row.rawText)"
              />
            </div>
          </div>
        </AppContextMenuTrigger>
        <SourceLineContextMenu
          v-if="contextMenu.line >= 0"
          :line="contextMenu.line"
          :can-split="contextMenu.canSplit"
          :has-selection="Boolean(contextMenu.selectedText)"
          @split="handleContextSplit"
          @copy="handleContextCopy"
        />
      </AppContextMenu>

      <SourceWindowBanner
        v-if="truncated"
        class="mt-3"
        :message="footerNotice.message"
        :button-label="footerNotice.button"
        :loading="loadingMore"
        show-spinner
        test-id="preview-load-more"
        @action="emit('load-more')"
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
