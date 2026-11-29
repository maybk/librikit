<script setup lang="ts">
import { computed, ref, useTemplateRef } from 'vue'
import { ListChecks } from '@lucide/vue'
import { useVirtualizer, type VirtualItem } from '@tanstack/vue-virtual'
import AppButton from '@/components/base/button/AppButton.vue'
import SearchField from '@/components/common/SearchField.vue'
import OutlineBatchActions from '@/components/workbench/OutlineBatchActions.vue'
import OutlineRow from '@/components/workbench/OutlineRow.vue'
import {
  readOutlineSelectId,
  resolveOutlineKeyAction,
  useOutlineFocus,
} from '@/components/workbench/outlineFocus'
import {
  buildNodeSeverityMap,
  buildSplitBoundaryMap,
  checkMergeSelection,
  computeOutlineSummary,
  getEffectiveDisposition,
  getEffectiveLevel,
  getEffectiveTitle,
} from '@/domain/workbench'
import { t } from '@/lib/i18n'
import { formatCount } from '@/presentation/format'
import type { HeadingLevel } from '@/types/recipe'
import type {
  Diagnostic,
  Disposition,
  Dispositions,
  OutlineNode,
  PlanPreview,
} from '@/types/workbench'

const props = withDefaults(
  defineProps<{
    nodes: readonly OutlineNode[]
    edits: Dispositions
    diagnostics: readonly Diagnostic[]
    selectedNodeId: string | null
    selectedNodeIds: readonly string[]
    batchSelectMode?: boolean
    matchedNodeIds?: ReadonlySet<string> | null
    plan?: PlanPreview | null
  }>(),
  { batchSelectMode: false, matchedNodeIds: null, plan: null },
)

const emit = defineEmits<{
  select: [nodeId: string]
  'toggle-multi': [nodeId: string]
  'range-select': [nodeId: string]
  'clear-multi': []
  'toggle-batch-select': []
  'merge-selected': []
  'set-dispositions': [updates: Record<string, Disposition>]
  'edit-node': [nodeId: string, title: string | null, level: HeadingLevel | null]
  'remove-manual-split': [line: number]
}>()

const query = ref('')
const editingNodeId = ref<string | null>(null)
const scrollRef = useTemplateRef<HTMLElement>('scrollRef')

const severityByNode = computed(() => buildNodeSeverityMap(props.diagnostics))

const filteredNodes = computed(() => {
  const q = query.value.trim().toLowerCase()
  if (!q) return props.nodes
  return props.nodes.filter((node) =>
    getEffectiveTitle(node, props.edits).toLowerCase().includes(q),
  )
})

const summary = computed(() => computeOutlineSummary(props.nodes, props.edits))
const splitBoundaryMap = computed(() => buildSplitBoundaryMap(props.plan))
const mergeCheck = computed(() => checkMergeSelection(props.nodes, props.selectedNodeIds))
const showBatchBar = computed(() => props.batchSelectMode || props.selectedNodeIds.length > 1)
const selectedIdSet = computed(() => new Set(props.selectedNodeIds))

const rowVirtualizer = useVirtualizer(
  computed(() => ({
    count: filteredNodes.value.length,
    getScrollElement: () => scrollRef.value,
    estimateSize: () => 38,
    overscan: 10,
  })),
)

const virtualRows = computed(() => {
  const rows: Array<{ vRow: VirtualItem; node: OutlineNode }> = []
  for (const vRow of rowVirtualizer.value.getVirtualItems()) {
    const node = filteredNodes.value[vRow.index]
    if (node) rows.push({ vRow, node })
  }
  return rows
})

const emitDispositions = (targets: readonly string[], disp: Disposition) => {
  if (targets.length === 0) return
  emit('set-dispositions', Object.fromEntries(targets.map((id) => [id, disp])))
}

const applyBatchDisposition = (disp: Disposition) => {
  if (props.selectedNodeIds.length > 0) {
    emitDispositions(props.selectedNodeIds, disp)
    return
  }
  if (props.selectedNodeId) {
    emitDispositions([props.selectedNodeId], disp)
  }
}

const commitEdit = (nodeId: string, nextTitle: string) => {
  editingNodeId.value = null
  emit('edit-node', nodeId, nextTitle, null)
}

const { focusRow, selectAndFocus } = useOutlineFocus(
  scrollRef,
  rowVirtualizer,
  filteredNodes,
  (id) => emit('select', id),
)

const handleKeydown = (ev: KeyboardEvent) => {
  if (editingNodeId.value) return
  const target = ev.target instanceof HTMLElement ? ev.target : null
  const buttonNodeId = readOutlineSelectId(target)
  if (target !== scrollRef.value && !buttonNodeId) return

  const action = resolveOutlineKeyAction(ev, {
    allNodes: props.nodes,
    visibleNodes: filteredNodes.value,
    diagnostics: props.diagnostics,
    buttonNodeId,
    selectedNodeId: props.selectedNodeId,
    selectedNodeIds: props.selectedNodeIds,
    batchSelectMode: props.batchSelectMode,
    showBatchBar: showBatchBar.value,
  })
  if (!action) return

  ev.preventDefault()
  switch (action.type) {
    case 'select':
      selectAndFocus(action.id)
      return
    case 'focus':
      void focusRow(action.id)
      return
    case 'range-select':
      emit('range-select', action.id)
      void focusRow(action.id)
      return
    case 'toggle-multi':
      if (!ev.repeat) emit('toggle-multi', action.id)
      return
    case 'clear-multi':
      emit('clear-multi')
      return
    case 'edit':
      if (action.id !== props.selectedNodeId) emit('select', action.id)
      editingNodeId.value = action.id
      return
    case 'exclude':
      emitDispositions(action.targets, 'exclude')
      return
  }
}
</script>

<template>
  <aside
    data-testid="workbench-outline-tree"
    class="flex min-h-0 flex-col border-r border-border bg-surface-0"
  >
    <div class="space-y-2 border-b border-border p-2.5">
      <div class="flex items-center justify-between gap-2 px-1">
        <span class="text-caption font-semibold text-foreground">{{
          t('workbench.outline.title')
        }}</span>
        <div class="flex items-center gap-1.5">
          <span class="text-micro text-muted-foreground">{{
            t('workbench.outline.renameHint')
          }}</span>
          <AppButton
            size="xs"
            :variant="batchSelectMode ? 'secondary' : 'ghost'"
            :aria-pressed="batchSelectMode"
            :aria-label="t('workbench.outline.batchSelectAria')"
            :title="t('workbench.outline.batchSelectAria')"
            data-testid="outline-batch-select-toggle"
            class="h-6 px-1.5"
            @click="emit('toggle-batch-select')"
          >
            <ListChecks class="size-3.5" aria-hidden="true" />
            <span>{{ t('workbench.outline.batchSelectBtn') }}</span>
          </AppButton>
        </div>
      </div>

      <SearchField
        v-model="query"
        :placeholder="t('workbench.outline.searchPlaceholder')"
        test-id="outline-search-input"
      />

      <OutlineBatchActions
        v-if="showBatchBar"
        :selected-count="selectedNodeIds.length"
        :merge-check="mergeCheck"
        @clear="emit('clear-multi')"
        @merge="emit('merge-selected')"
        @include="applyBatchDisposition('include')"
        @exclude="applyBatchDisposition('exclude')"
      />
    </div>

    <div
      ref="scrollRef"
      role="region"
      :aria-label="t('workbench.outline.title')"
      tabindex="0"
      class="min-h-0 flex-1 overflow-y-auto p-1.5 outline-none focus-visible:ring-2 focus-visible:ring-ring/60 focus-visible:ring-inset"
      @keydown="handleKeydown"
    >
      <div
        v-if="filteredNodes.length === 0"
        class="px-3 py-8 text-center text-caption text-muted-foreground"
      >
        {{ t('workbench.outline.empty') }}
      </div>

      <ul
        v-else
        role="list"
        class="relative w-full"
        :style="{ height: `${rowVirtualizer.getTotalSize()}px` }"
      >
        <li
          v-for="{ vRow, node } in virtualRows"
          :key="node.id"
          class="absolute top-0 left-0 w-full"
          :style="{ transform: `translateY(${vRow.start}px)` }"
        >
          <OutlineRow
            :node="node"
            :title="getEffectiveTitle(node, edits)"
            :disposition="getEffectiveDisposition(node, edits)"
            :level="getEffectiveLevel(node, edits)"
            :selected="selectedNodeId === node.id"
            :multi-selected="selectedIdSet.has(node.id)"
            :batch-select-mode="batchSelectMode"
            :filtered-out="Boolean(matchedNodeIds && !matchedNodeIds.has(node.id))"
            :diagnostic-severity="severityByNode.get(node.id) ?? null"
            :split-boundary="splitBoundaryMap.get(node.id) ?? null"
            :editing="editingNodeId === node.id"
            @select="emit('select', node.id)"
            @toggle-multi="emit('toggle-multi', node.id)"
            @range-select="emit('range-select', node.id)"
            @set-disposition="emit('set-dispositions', { [node.id]: $event })"
            @set-level="emit('edit-node', node.id, null, $event)"
            @remove-manual-split="emit('remove-manual-split', node.range.startLine)"
            @start-edit="editingNodeId = node.id"
            @commit-edit="commitEdit(node.id, $event)"
            @cancel-edit="editingNodeId = null"
            @restore-focus="focusRow(node.id)"
          />
        </li>
      </ul>
    </div>

    <div
      data-testid="outline-summary-bar"
      class="flex h-9 shrink-0 items-center justify-between gap-2 border-t border-border bg-card/70 px-3 text-micro text-muted-foreground tabular-nums"
    >
      <span>
        {{
          t('workbench.outline.summaryStats', {
            included: formatCount(summary.includedChapters),
            total: formatCount(summary.totalNodes),
          })
        }}
      </span>
      <span>
        {{ t('workbench.outline.averageRunes', { avg: formatCount(summary.averageRunes) }) }}
      </span>
    </div>
  </aside>
</template>
