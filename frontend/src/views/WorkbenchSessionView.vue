<script setup lang="ts">
import { computed, onMounted, watch } from 'vue'
import { useRouter } from 'vue-router'
import CollapseSection from '@/components/common/CollapseSection.vue'
import DiagnosticsPanel from '@/components/workbench/DiagnosticsPanel.vue'
import FileBar from '@/components/workbench/FileBar.vue'
import OutlineTree from '@/components/workbench/OutlineTree.vue'
import OutputPreview from '@/components/workbench/OutputPreview.vue'
import SourcePreview from '@/components/workbench/SourcePreview.vue'
import StepPanel from '@/components/workbench/StepPanel.vue'
import StepPanelToggle from '@/components/workbench/StepPanelToggle.vue'
import { useDelayedLoading } from '@/composables/useDelayedLoading'
import { useFileDropTarget } from '@/composables/useFileDropTarget'
import { buildMergedHostMap, getEffectiveTitle, groupDiagnostics } from '@/domain/workbench'
import { t } from '@/lib/i18n'
import { useDesktopWindowStore } from '@/stores/useDesktopWindowStore'
import { usePresetsStore } from '@/stores/usePresetsStore'
import { useSystemStore } from '@/stores/useSystemStore'
import { useWorkbenchStore } from '@/stores/useWorkbenchStore'
import type { Disposition } from '@/types/workbench'

const router = useRouter()
const desktopWindowStore = useDesktopWindowStore()
const systemStore = useSystemStore()
const presetsStore = usePresetsStore()
const workbenchStore = useWorkbenchStore()

const isSlowBusy = useDelayedLoading(() => workbenchStore.isBusy)
const canExecuteAction = computed(() => workbenchStore.isReadyToExecute && !isSlowBusy.value)

onMounted(async () => {
  if (!workbenchStore.metadataLoaded) {
    await workbenchStore.loadMetadata()
  }
  if (!presetsStore.loaded) {
    await presetsStore.loadAll()
  }
})

watch(
  () => workbenchStore.snapshot,
  (snap) => {
    if (!snap) {
      void router.replace({ name: 'workbench' })
    }
  },
  { immediate: true },
)

const activeDiagnosticsCount = computed(() => {
  const snap = workbenchStore.snapshot
  if (!snap) return 0
  return groupDiagnostics(snap.diagnostics, new Set(workbenchStore.ignoredDiagnosticCodes)).reduce(
    (sum, g) => sum + g.items.length,
    0,
  )
})

const blockingMessage = computed(() => {
  const key = workbenchStore.blockingReasonKey
  if (!key) return null
  return key.startsWith('workbench.') ? t(key) : key
})

const mergedHostMap = computed(() => {
  const snap = workbenchStore.snapshot
  if (!snap) return new Map()
  return buildMergedHostMap(snap.outline.nodes, snap.edits)
})

const selectedMergedMeta = computed(() =>
  workbenchStore.selectedNodeId
    ? (mergedHostMap.value.get(workbenchStore.selectedNodeId) ?? null)
    : null,
)

const handleJumpNode = (id: string | undefined, line: number) => {
  if (id) {
    workbenchStore.setPreviewMode('source')
    workbenchStore.selectNode(id, line >= 0 ? line : null)
  } else if (line >= 0) {
    workbenchStore.jumpToLine(line)
  }
}

const selectedNodeTitle = computed(() => {
  const snap = workbenchStore.snapshot
  const node = workbenchStore.selectedNode
  if (!snap || !node) return ''
  return getEffectiveTitle(node, snap.edits)
})

const selectedNodeIndex = computed(() => {
  const nodes = workbenchStore.snapshot?.outline.nodes ?? []
  const id = workbenchStore.selectedNodeId
  return id ? nodes.findIndex((n) => n.id === id) : -1
})

const canPrevChapter = computed(() => selectedNodeIndex.value > 0)
const canNextChapter = computed(() => {
  const total = workbenchStore.snapshot?.outline.nodes.length ?? 0
  return selectedNodeIndex.value >= 0 && selectedNodeIndex.value < total - 1
})

const handleOpenPaths = async (paths: string[]) => {
  const first = paths[0]
  if (!first) return
  await workbenchStore.openFile(first)
}

const handlePickOutputDir = async () => {
  const picked = await systemStore.pickDirectory()
  if (!picked) return
  workbenchStore.recipe = {
    ...workbenchStore.recipe,
    output: {
      ...workbenchStore.recipe.output,
      location: { ...workbenchStore.recipe.output.location, mode: 'custom', path: picked },
    },
  }
  void workbenchStore.recomputePlan()
}

const handleAttachSuspicious = (nodeIds: string[]) => {
  const updates: Record<string, Disposition> = {}
  for (const id of nodeIds) updates[id] = 'attach_previous'
  void workbenchStore.setDispositions(updates)
}

const handleExecute = () => {
  void workbenchStore.execute(() => {
    void router.push({ name: 'tasks' })
  })
}

const { dropTargetAttrs, dropTargetClass } = useFileDropTarget({
  targetName: 'workbench',
  multiple: false,
  onDropPaths: handleOpenPaths,
})
</script>

<template>
  <div
    v-if="workbenchStore.snapshot"
    v-bind="dropTargetAttrs"
    :class="['flex h-full w-full flex-col overflow-hidden', dropTargetClass]"
  >
    <FileBar
      :snapshot="workbenchStore.snapshot"
      :supported-charsets="workbenchStore.supportedCharsets"
      :recipes="presetsStore.recipes"
      :selected-recipe-id="workbenchStore.selectedRecipeId"
      :diagnostics-count="activeDiagnosticsCount"
      :diagnostics-open="workbenchStore.diagnosticsOpen"
      @change-encoding="workbenchStore.setEncoding($event)"
      @select-recipe="workbenchStore.applyPresetRecipe($event)"
      @toggle-diagnostics="workbenchStore.diagnosticsOpen = !workbenchStore.diagnosticsOpen"
    />

    <CollapseSection :open="workbenchStore.diagnosticsOpen">
      <DiagnosticsPanel
        :diagnostics="workbenchStore.snapshot.diagnostics"
        :ignored-codes="workbenchStore.ignoredDiagnosticCodes"
        @jump-node="handleJumpNode"
        @ignore-code="workbenchStore.ignoreDiagnosticCode($event)"
        @attach-all-suspicious="handleAttachSuspicious"
        @close="workbenchStore.diagnosticsOpen = false"
      />
    </CollapseSection>

    <div class="flex min-h-0 flex-1 overflow-hidden">
      <OutlineTree
        class="w-(--layout-list-width) shrink-0"
        :nodes="workbenchStore.snapshot.outline.nodes"
        :edits="workbenchStore.snapshot.edits"
        :diagnostics="workbenchStore.snapshot.diagnostics"
        :selected-node-id="workbenchStore.selectedNodeId"
        :selected-node-ids="workbenchStore.selectedNodeIds"
        :batch-select-mode="workbenchStore.batchSelectMode"
        :matched-node-ids="workbenchStore.activeFilterMatchedIds"
        :plan="workbenchStore.snapshot.plan"
        @select="workbenchStore.selectNode($event)"
        @toggle-multi="workbenchStore.toggleNodeSelection($event)"
        @range-select="workbenchStore.selectNodeRange($event)"
        @clear-multi="workbenchStore.clearMultiSelection()"
        @toggle-batch-select="workbenchStore.batchSelectMode = !workbenchStore.batchSelectMode"
        @merge-selected="workbenchStore.mergeSelectedNodes()"
        @set-dispositions="workbenchStore.setDispositions($event)"
        @edit-node="(id, title, level) => workbenchStore.editNode(id, title, level)"
        @remove-manual-split="workbenchStore.removeManualSplit($event)"
      />

      <SourcePreview
        :node="workbenchStore.selectedNode"
        :content-node="workbenchStore.previewNode"
        :node-title="selectedNodeTitle"
        :lines="workbenchStore.previewLines"
        :start-line="workbenchStore.previewStartLine"
        :has-prev="workbenchStore.previewHasPrev"
        :truncated="workbenchStore.previewTruncated"
        :loading="workbenchStore.previewLoading"
        :loading-more="workbenchStore.previewLoadingMore"
        :preview-mode="workbenchStore.previewMode"
        :highlight-line="workbenchStore.highlightLine"
        :can-prev-chapter="canPrevChapter"
        :can-next-chapter="canNextChapter"
        :merged-meta="selectedMergedMeta"
        :clean-report="workbenchStore.snapshot.clean"
        :planned-files="workbenchStore.snapshot.plan?.files ?? []"
        :active-output-target="workbenchStore.activeOutputTarget"
        :output-preview="workbenchStore.outputPreview"
        :output-preview-loading="workbenchStore.outputPreviewLoading"
        :blocking-message="blockingMessage"
        :busy="isSlowBusy"
        @update:preview-mode="workbenchStore.setPreviewMode($event)"
        @load-more="workbenchStore.loadMorePreview()"
        @load-prev="workbenchStore.loadPrevPreview()"
        @jump-line="workbenchStore.jumpToLine($event)"
        @prev-chapter="workbenchStore.selectAdjacentNode(-1)"
        @next-chapter="workbenchStore.selectAdjacentNode(1)"
        @split-at-line="
          (payload) => workbenchStore.addManualSplit(payload.line, payload.title, payload.level)
        "
        @select-output-target="workbenchStore.openOutputFilePreview($event)"
      />

      <StepPanelToggle
        :collapsed="workbenchStore.stepPanelCollapsed"
        :shortcut-modifier="desktopWindowStore.platform === 'macos' ? '⌘' : 'Ctrl+'"
        @toggle="workbenchStore.toggleStepPanel()"
      />

      <StepPanel
        v-show="!workbenchStore.stepPanelCollapsed"
        :active-step="workbenchStore.activeStep"
        :recipe="workbenchStore.recipe"
        :snapshot="workbenchStore.snapshot"
        :rules="presetsStore.rules"
        :cleansets="presetsStore.cleansets"
        :naming-presets="presetsStore.naming"
        :builtin-clean-defs="workbenchStore.builtinCleanDefs"
        @update:active-step="workbenchStore.activeStep = $event"
        @update:recipe="workbenchStore.recipe = $event"
        @recognition-change="workbenchStore.recomputeRecognition()"
        @clean-change="workbenchStore.previewClean(false)"
        @filter-change="workbenchStore.recomputePlan()"
        @split-change="workbenchStore.recomputePlan()"
        @output-change="workbenchStore.recomputePlan()"
        @jump-line="workbenchStore.jumpToLine($event)"
        @full-scan="workbenchStore.previewClean(true)"
        @pick-directory="handlePickOutputDir"
      />
    </div>

    <OutputPreview
      :plan="workbenchStore.snapshot.plan"
      :blocking-message="blockingMessage"
      :can-execute="canExecuteAction"
      :executing="workbenchStore.isExecuting"
      :default-recipe-name="workbenchStore.activeBookName"
      @execute="handleExecute"
      @save-recipe="workbenchStore.saveCurrentAsRecipe($event)"
      @preview-file="workbenchStore.openOutputFilePreview($event)"
    />
  </div>
</template>
