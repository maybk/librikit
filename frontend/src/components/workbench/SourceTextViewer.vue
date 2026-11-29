<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Loader2 } from '@lucide/vue'
import AppContextMenu from '@/components/base/AppContextMenu.vue'
import AppContextMenuTrigger from '@/components/base/AppContextMenuTrigger.vue'
import AppButton from '@/components/base/button/AppButton.vue'
import SourceLineContextMenu from '@/components/workbench/SourceLineContextMenu.vue'
import SourceTextLine from '@/components/workbench/SourceTextLine.vue'
import {
  estimateSourceLineHeight,
  getLineGutterWidthClass,
} from '@/components/workbench/lineGutter'
import { useSourceLineContextMenu } from '@/components/workbench/sourceLineContextMenu'
import { useDelayedLoading } from '@/composables/useDelayedLoading'
import { useMeasuredVirtualizer } from '@/composables/useMeasuredVirtualizer'
import { t } from '@/lib/i18n'
import type { OutlineNode } from '@/types/workbench'

const props = withDefaults(
  defineProps<{
    node: OutlineNode | null
    lines: readonly string[]
    startLine: number
    hasPrev?: boolean
    truncated: boolean
    loading: boolean
    loadingMore?: boolean
    highlightLine: number | null
    monoFont: boolean
    busy?: boolean
  }>(),
  {
    hasPrev: false,
    loadingMore: false,
    busy: false,
  },
)

const emit = defineEmits<{
  'load-more': []
  'load-prev': []
  'request-split': [payload: { line: number; text: string }]
}>()

const scrollRef = ref<HTMLElement | null>(null)

const canSplitLine = (actualLine: number): boolean => {
  if (!props.node || props.busy) return false
  return actualLine > props.node.range.startLine && actualLine <= props.node.range.endLine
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
  getLineGutterWidthClass(
    Math.max(props.node ? props.node.range.endLine + 1 : 0, props.startLine + props.lines.length),
  ),
)

const showSlowLoading = useDelayedLoading(() => props.loading)
const hasContent = computed(() => Boolean(props.node) && props.lines.length > 0)

const isTitleLine = (actualLine: number): boolean => {
  const node = props.node
  if (!node || props.monoFont) return false
  if (node.kind !== 'heading' && node.kind !== 'special') return false
  return node.title.line >= 0 && actualLine === node.title.line
}

const { virtualizer, measureRow, remeasure } = useMeasuredVirtualizer({
  scrollRef,
  count: () => props.lines.length,
  getItemKey: (index) => `${props.node?.id ?? ''}:${props.startLine + index}`,
  estimateSize: (index) =>
    estimateSourceLineHeight(props.lines[index] ?? '', {
      monoFont: props.monoFont,
      isTitle: isTitleLine(props.startLine + index),
      containerWidth: scrollRef.value?.clientWidth,
    }),
  overscan: 20,
})

watch(
  () => [props.node?.id, props.startLine, props.loading] as const,
  ([nextId, nextStart, nextLoading], [prevId, prevStart]) => {
    if (nextLoading || nextId !== prevId || nextStart !== prevStart) {
      closeContextMenu()
    }
    if (nextId === prevId && nextStart === prevStart) return
    if (props.highlightLine === null) {
      if (scrollRef.value) scrollRef.value.scrollTop = 0
      virtualizer.value.scrollToOffset(0)
    }
  },
)

watch(
  () => [props.lines, props.monoFont, gutterWidthClass.value] as const,
  ([nextLines, nextMono, nextGutter], [prevLines, prevMono, prevGutter]) => {
    if (
      nextMono !== prevMono ||
      nextGutter !== prevGutter ||
      (prevLines &&
        nextLines !== prevLines &&
        (nextLines.length < prevLines.length || nextLines[0] !== prevLines[0]))
    ) {
      remeasure()
    }
  },
  { flush: 'post' },
)

watch(
  () => [props.highlightLine, props.loading, props.startLine, props.lines.length] as const,
  ([line, loading]) => {
    if (line === null || loading || !scrollRef.value) return
    const relIdx = line - props.startLine
    if (relIdx >= 0 && relIdx < props.lines.length) {
      virtualizer.value.scrollToIndex(relIdx, { align: 'center' })
    }
  },
  { flush: 'post' },
)

const visibleRows = computed(() => {
  const ctxOpen = contextMenu.value.open
  const ctxLine = contextMenu.value.line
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
      isTitle: isTitleLine(actualLine),
      canSplit: canSplitLine(actualLine),
      isHighlighted: props.highlightLine === actualLine,
      contextActive: ctxOpen && ctxLine === actualLine,
    }
  })
})

const READING_ROW_BASE_CLASS = 'gap-4 pl-2 pr-5 @[560px]:gap-5'

const getRowLayoutClass = (isBlank: boolean, isTitle: boolean): string => {
  if (props.monoFont) {
    return 'min-h-7 gap-3.5 py-0.5 pl-1.5 pr-3 font-mono text-caption leading-6'
  }
  if (isBlank) return `${READING_ROW_BASE_CLASS} h-2.5 py-0`
  if (isTitle) return `${READING_ROW_BASE_CLASS} pt-1.5 pb-3.5`
  return `${READING_ROW_BASE_CLASS} pt-0.5 pb-2.5`
}

const triggerSplit = (actualLine: number, text: string) => {
  closeContextMenu()
  emit('request-split', { line: actualLine, text })
}
</script>

<template>
  <div v-if="hasContent" class="@container relative flex min-h-0 flex-1 flex-col">
    <div
      ref="scrollRef"
      :class="[
        'min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-1.5 transition-opacity duration-150',
        monoFont ? 'py-2' : 'py-3',
        showSlowLoading && 'opacity-65',
      ]"
    >
      <div
        v-if="hasPrev"
        class="mx-1.5 mb-2 flex items-center justify-between gap-3 rounded-lg border border-border bg-card px-3.5 py-2 text-caption"
      >
        <span class="text-muted-foreground">{{ t('workbench.preview.prevWindowNotice') }}</span>
        <AppButton
          size="xs"
          variant="outline"
          :disabled="loadingMore"
          data-testid="preview-load-prev"
          @click="emit('load-prev')"
        >
          {{ t('workbench.preview.loadPrev') }}
        </AppButton>
      </div>

      <AppContextMenu @update:open="handleContextMenuOpenChange">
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
                getRowLayoutClass(row.isBlank, row.isTitle),
                row.isHighlighted && 'bg-tone-warning-soft/75',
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
                :is-title="row.isTitle"
                :is-blank="row.isBlank"
                :context-active="row.contextActive"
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

      <div
        v-if="truncated"
        class="mx-1.5 mt-3 flex items-center justify-between gap-3 rounded-lg border border-border bg-card px-3.5 py-2 text-caption"
      >
        <span class="text-muted-foreground">{{ t('workbench.preview.truncatedNotice') }}</span>
        <AppButton
          size="xs"
          variant="outline"
          :disabled="loadingMore"
          data-testid="preview-load-more"
          @click="emit('load-more')"
        >
          <Loader2
            v-if="loadingMore"
            class="size-3.5 motion-safe:animate-spin"
            aria-hidden="true"
          />
          <span>{{ t('workbench.preview.loadMore') }}</span>
        </AppButton>
      </div>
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
