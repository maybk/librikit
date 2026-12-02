<script setup lang="ts">
import { computed, ref, toRef, useTemplateRef } from 'vue'
import { useVirtualizer, type VirtualItem } from '@tanstack/vue-virtual'
import AppContextMenu from '@/components/base/AppContextMenu.vue'
import AppContextMenuTrigger from '@/components/base/AppContextMenuTrigger.vue'
import OutlineContextMenu from '@/components/workbench/OutlineContextMenu.vue'
import OutlineDialogs from '@/components/workbench/OutlineDialogs.vue'
import OutlineFooterBar from '@/components/workbench/OutlineFooterBar.vue'
import OutlineHeaderBar from '@/components/workbench/OutlineHeaderBar.vue'
import OutlineRow from '@/components/workbench/OutlineRow.vue'
import { useOutlineContextMenu } from '@/components/workbench/outlineContextMenu'
import { useOutlineDialogs } from '@/components/workbench/outlineDialogs'
import { createOutlineKeydownHandler, useOutlineFocus } from '@/components/workbench/outlineFocus'
import {
  buildChapterSeverityMap,
  buildSplitBoundaryMap,
  checkMergeSelection,
  computeOutlineSummary,
} from '@/domain/workbench'
import { t } from '@/lib/i18n'
import { formatChapterTitle } from '@/presentation/format'
import type { HeadingLevel } from '@/types/recipe'
import type {
  AttachDirection,
  ChapterEntry,
  Diagnostic,
  OutlineRevealRequest,
  PlanPreview,
  TrashedChapter,
} from '@/types/workbench'

const props = withDefaults(
  defineProps<{
    chapters: readonly ChapterEntry[]
    trashedChapters?: readonly TrashedChapter[]
    diagnostics: readonly Diagnostic[]
    selectedChapterId: string | null
    selectedChapterIds: readonly string[]
    revealRequest?: OutlineRevealRequest | null
    batchSelectMode?: boolean
    matchedNodeIds?: ReadonlySet<string> | null
    plan?: PlanPreview | null
    busy?: boolean
    deleteChapters?: (chapterIds: string[]) => Promise<boolean> | void
    revertChapter?: (chapterId: string) => Promise<boolean> | void
    restoreChapters?: (chapterIds: string[]) => Promise<boolean> | void
    emptyTrash?: () => Promise<boolean> | void
  }>(),
  {
    trashedChapters: () => [],
    revealRequest: null,
    batchSelectMode: false,
    matchedNodeIds: null,
    plan: null,
    busy: false,
    deleteChapters: undefined,
    revertChapter: undefined,
    restoreChapters: undefined,
    emptyTrash: undefined,
  },
)

const emit = defineEmits<{
  select: [chapterId: string]
  'toggle-multi': [chapterId: string]
  'range-select': [chapterId: string]
  'clear-multi': []
  'toggle-batch-select': []
  'merge-selected': []
  'edit-chapter': [chapterId: string, title: string | null, level: HeadingLevel | null]
  'view-diff': [chapterId: string]
  'attach-chapter': [chapterId: string, direction: AttachDirection]
}>()

const query = ref('')
const editingChapterId = ref<string | null>(null)
const scrollRef = useTemplateRef<HTMLElement>('scrollRef')

const severityByChapter = computed(() => buildChapterSeverityMap(props.diagnostics))
const indexById = computed(() => new Map(props.chapters.map((ch, idx) => [ch.id, idx])))
const filteredChapters = computed(() => {
  const q = query.value.trim().toLowerCase()
  return q
    ? props.chapters.filter((ch) => formatChapterTitle(ch).toLowerCase().includes(q))
    : props.chapters
})
const summary = computed(() => computeOutlineSummary(props.chapters))
const splitBoundaryMap = computed(() => buildSplitBoundaryMap(props.plan))
const mergeCheck = computed(() => checkMergeSelection(props.chapters, props.selectedChapterIds))
const showBatchBar = computed(() => props.batchSelectMode || props.selectedChapterIds.length > 1)
const selectedIdSet = computed(() => new Set(props.selectedChapterIds))

const dialogs = useOutlineDialogs({
  chapters: toRef(props, 'chapters'),
  onDelete: (targets) => props.deleteChapters?.(targets),
  onRevert: (id) => props.revertChapter?.(id),
})

const commitEdit = (chapterId: string, nextTitle: string) => {
  editingChapterId.value = null
  emit('edit-chapter', chapterId, nextTitle, null)
}

const ctxMenu = useOutlineContextMenu({
  chapters: toRef(props, 'chapters'),
  selectedChapterIds: toRef(props, 'selectedChapterIds'),
  onRename: (id) => {
    editingChapterId.value = id
  },
  onViewDiff: (id) => emit('view-diff', id),
  onRevert: dialogs.requestRevert,
  onAttach: (id, dir) => emit('attach-chapter', id, dir),
  onSetLevel: (id, level) => emit('edit-chapter', id, null, level),
  onMerge: () => emit('merge-selected'),
  onDelete: dialogs.requestDelete,
})

const rowVirtualizer = useVirtualizer(
  computed(() => ({
    count: filteredChapters.value.length,
    getScrollElement: () => scrollRef.value,
    estimateSize: () => 38,
    overscan: 10,
  })),
)

const virtualRows = computed(() => {
  const rows: Array<{ vRow: VirtualItem; chapter: ChapterEntry }> = []
  for (const vRow of rowVirtualizer.value.getVirtualItems()) {
    const chapter = filteredChapters.value[vRow.index]
    if (chapter) rows.push({ vRow, chapter })
  }
  return rows
})

const { focusRow, selectAndFocus } = useOutlineFocus(
  scrollRef,
  rowVirtualizer,
  filteredChapters,
  (id) => emit('select', id),
  {
    allChapters: toRef(props, 'chapters'),
    selectedChapterId: toRef(props, 'selectedChapterId'),
    revealRequest: toRef(props, 'revealRequest'),
    query,
  },
)

const handleKeydown = createOutlineKeydownHandler({
  scrollRef,
  isEditing: () => Boolean(editingChapterId.value),
  getContext: (buttonChapterId) => ({
    allChapters: props.chapters,
    visibleChapters: filteredChapters.value,
    diagnostics: props.diagnostics,
    buttonChapterId,
    selectedChapterId: props.selectedChapterId,
    selectedChapterIds: props.selectedChapterIds,
    batchSelectMode: props.batchSelectMode,
    showBatchBar: showBatchBar.value,
  }),
  handlers: {
    selectAndFocus,
    focusRow,
    rangeSelect: (id) => emit('range-select', id),
    toggleMulti: (id) => emit('toggle-multi', id),
    clearMulti: () => emit('clear-multi'),
    startEdit: (id) => {
      if (id !== props.selectedChapterId) emit('select', id)
      editingChapterId.value = id
    },
    requestDelete: dialogs.requestDelete,
  },
})
</script>

<template>
  <aside
    data-testid="workbench-outline-tree"
    class="flex min-h-0 flex-col border-r border-border bg-surface-0"
  >
    <OutlineHeaderBar
      v-model:query="query"
      :batch-select-mode="batchSelectMode"
      :selected-count="selectedChapterIds.length"
      :total-chapters="chapters.length"
      :merge-check="mergeCheck"
      @toggle-batch-select="emit('toggle-batch-select')"
      @clear-multi="emit('clear-multi')"
      @merge-selected="emit('merge-selected')"
      @delete-selected="dialogs.requestDelete(selectedChapterIds)"
    />

    <div
      ref="scrollRef"
      role="region"
      :aria-label="t('workbench.outline.title')"
      tabindex="0"
      class="min-h-0 flex-1 overflow-y-auto p-1.5 outline-none focus-visible:ring-2 focus-visible:ring-ring/60 focus-visible:ring-inset"
      @keydown="handleKeydown"
    >
      <div
        v-if="filteredChapters.length === 0"
        class="px-3 py-8 text-center text-caption text-muted-foreground"
      >
        {{ t('workbench.outline.empty') }}
      </div>

      <AppContextMenu v-else @update:open="ctxMenu.handleContextMenuOpenChange">
        <AppContextMenuTrigger as-child>
          <ul
            role="list"
            class="relative w-full"
            :style="{ height: `${rowVirtualizer.getTotalSize()}px` }"
          >
            <li
              v-for="{ vRow, chapter } in virtualRows"
              :key="chapter.id"
              class="absolute top-0 left-0 w-full"
              :style="{ transform: `translateY(${vRow.start}px)` }"
            >
              <OutlineRow
                :chapter="chapter"
                :chapter-index="indexById.get(chapter.id) ?? -1"
                :total-chapters="chapters.length"
                :selected="selectedChapterId === chapter.id"
                :multi-selected="selectedIdSet.has(chapter.id)"
                :context-active="
                  ctxMenu.contextMenu.value.open &&
                  ctxMenu.contextMenu.value.chapterId === chapter.id
                "
                :batch-select-mode="batchSelectMode"
                :filtered-out="Boolean(matchedNodeIds && !matchedNodeIds.has(chapter.id))"
                :diagnostic-severity="severityByChapter.get(chapter.id) ?? null"
                :split-boundary="splitBoundaryMap.get(chapter.id) ?? null"
                :editing="editingChapterId === chapter.id"
                @select="emit('select', chapter.id)"
                @toggle-multi="emit('toggle-multi', chapter.id)"
                @range-select="emit('range-select', chapter.id)"
                @view-diff="emit('view-diff', chapter.id)"
                @revert="dialogs.requestRevert(chapter.id)"
                @attach-previous="emit('attach-chapter', chapter.id, 'previous')"
                @attach-next="emit('attach-chapter', chapter.id, 'next')"
                @set-level="emit('edit-chapter', chapter.id, null, $event)"
                @delete="dialogs.requestDelete([chapter.id])"
                @start-edit="editingChapterId = chapter.id"
                @commit-edit="commitEdit(chapter.id, $event)"
                @cancel-edit="editingChapterId = null"
                @restore-focus="focusRow(chapter.id)"
                @contextmenu="ctxMenu.prepareChapterContextMenu(chapter.id)"
              />
            </li>
          </ul>
        </AppContextMenuTrigger>

        <OutlineContextMenu
          v-if="ctxMenu.contextMenu.value.chapterId"
          :mode="ctxMenu.contextMenu.value.mode"
          :chapter="ctxMenu.activeContextChapter.value"
          :chapter-index="ctxMenu.activeContextIndex.value"
          :total-chapters="chapters.length"
          :target-count="ctxMenu.contextMenu.value.targetIds.length"
          :can-merge="mergeCheck.canMerge"
          @rename="ctxMenu.handleRename"
          @view-diff="ctxMenu.handleViewDiff"
          @revert="ctxMenu.handleRevert"
          @attach-previous="ctxMenu.handleAttach('previous')"
          @attach-next="ctxMenu.handleAttach('next')"
          @set-level="ctxMenu.handleSetLevel"
          @merge-selected="ctxMenu.handleMerge"
          @delete="ctxMenu.handleDelete"
        />
      </AppContextMenu>
    </div>

    <OutlineFooterBar
      :summary="summary"
      :trashed-chapters="trashedChapters"
      :busy="busy"
      :restore-chapters="restoreChapters"
      :empty-trash="emptyTrash"
    />

    <OutlineDialogs
      v-model:batch-delete-open="dialogs.batchDeleteOpen.value"
      v-model:revert-open="dialogs.revertOpen.value"
      :batch-delete-count="dialogs.pendingDeleteIds.value.length"
      :batch-delete-busy="dialogs.batchDeleteBusy.value"
      :revert-title="formatChapterTitle(dialogs.pendingRevertChapter.value)"
      :revert-busy="dialogs.revertBusy.value"
      @confirm-batch-delete="dialogs.confirmBatchDelete"
      @cancel-batch-delete="dialogs.cancelBatchDelete"
      @confirm-revert="dialogs.confirmRevert"
      @cancel-revert="dialogs.cancelRevert"
    />
  </aside>
</template>
