<script setup lang="ts">
import CollapseSection from '@/components/common/CollapseSection.vue'
import DiagnosticsPanel from '@/components/workbench/DiagnosticsPanel.vue'
import FileBar from '@/components/workbench/FileBar.vue'
import OutlineTree from '@/components/workbench/OutlineTree.vue'
import OutputPreview from '@/components/workbench/OutputPreview.vue'
import ReRecognizeImpactDialog from '@/components/workbench/ReRecognizeImpactDialog.vue'
import SourcePreview from '@/components/workbench/SourcePreview.vue'
import StepPanel from '@/components/workbench/StepPanel.vue'
import StepPanelToggle from '@/components/workbench/StepPanelToggle.vue'
import { useFileDropTarget } from '@/composables/useFileDropTarget'
import { useWorkbenchSession } from '@/composables/useWorkbenchSession'
import { useDesktopWindowStore } from '@/stores/useDesktopWindowStore'
import { usePresetsStore } from '@/stores/usePresetsStore'
import { useWorkbenchStore } from '@/stores/useWorkbenchStore'

const desktopWindowStore = useDesktopWindowStore()
const presetsStore = usePresetsStore()
const workbenchStore = useWorkbenchStore()

const {
  isSlowBusy,
  canExecuteAction,
  activeDiagnosticsCount,
  blockingMessage,
  canPrevChapter,
  canNextChapter,
  editorViewState,
  chapterDiffViewState,
  reRecognizeDialogOpen,
  reRecognizeDialogMode,
  reRecognizeImpact,
  requestReRecognize,
  requestResetBook,
  handleConfirmReRecognize,
  handleCancelReRecognize,
  handleJumpChapter,
  handleSplitAtLine,
  handleAttachSuspicious,
  handlePickOutputDir,
  handleRecipePlanChange,
  handleCleanChange,
  handleExecute,
} = useWorkbenchSession()

const { dropTargetAttrs, dropTargetClass } = useFileDropTarget({
  targetName: 'workbench',
  multiple: true,
  onDropPaths: async (paths) => {
    await workbenchStore.importBookPaths(paths)
  },
})
</script>

<template>
  <div
    v-if="workbenchStore.activeBook"
    v-bind="dropTargetAttrs"
    :class="['flex h-full w-full flex-col overflow-hidden', dropTargetClass]"
  >
    <FileBar
      :book="workbenchStore.activeBook"
      :supported-charsets="workbenchStore.supportedCharsets"
      :recipes="presetsStore.recipes"
      :selected-recipe-id="workbenchStore.selectedRecipeId"
      :diagnostics-count="activeDiagnosticsCount"
      :diagnostics-open="workbenchStore.diagnosticsOpen"
      :busy="isSlowBusy"
      @change-encoding="requestReRecognize($event, workbenchStore.recipe.recognition)"
      @select-recipe="workbenchStore.applyPresetRecipe($event)"
      @toggle-diagnostics="workbenchStore.diagnosticsOpen = !workbenchStore.diagnosticsOpen"
      @reset-book="requestResetBook"
    />

    <CollapseSection :open="workbenchStore.diagnosticsOpen">
      <DiagnosticsPanel
        :diagnostics="workbenchStore.activeBook.diagnostics"
        :ignored-codes="workbenchStore.ignoredDiagnosticCodes"
        @jump-chapter="handleJumpChapter"
        @ignore-code="workbenchStore.ignoreDiagnosticCode($event)"
        @attach-all-suspicious="handleAttachSuspicious"
        @close="workbenchStore.diagnosticsOpen = false"
      />
    </CollapseSection>

    <div class="flex min-h-0 flex-1 overflow-hidden">
      <OutlineTree
        class="w-(--layout-list-width) shrink-0"
        :chapters="workbenchStore.chapters"
        :trashed-chapters="workbenchStore.trashedChapters"
        :diagnostics="workbenchStore.activeBook.diagnostics"
        :selected-chapter-id="workbenchStore.selectedChapterId"
        :selected-chapter-ids="workbenchStore.selectedChapterIds"
        :batch-select-mode="workbenchStore.batchSelectMode"
        :matched-node-ids="workbenchStore.activeFilterMatchedIds"
        :plan="workbenchStore.plan"
        :busy="isSlowBusy"
        @select="workbenchStore.selectChapter($event)"
        @toggle-multi="workbenchStore.toggleChapterSelection($event)"
        @range-select="workbenchStore.selectChapterRange($event)"
        @clear-multi="workbenchStore.clearMultiSelection()"
        @toggle-batch-select="workbenchStore.batchSelectMode = !workbenchStore.batchSelectMode"
        @merge-selected="workbenchStore.mergeSelectedChapters()"
        @edit-chapter="(id, title, level) => workbenchStore.editChapterMeta(id, title, level)"
        @view-diff="workbenchStore.openChapterDiff($event)"
        @revert-chapter="workbenchStore.revertChapter($event)"
        @attach-chapter="(id, dir) => workbenchStore.attachChapter(id, dir)"
        @delete-chapters="workbenchStore.deleteChapters($event)"
        @restore-chapters="workbenchStore.restoreChapters($event)"
        @empty-trash="workbenchStore.emptyTrash()"
      />

      <SourcePreview
        :book-id="workbenchStore.activeBook.id"
        :chapters="workbenchStore.chapters"
        :chapter="workbenchStore.selectedChapter"
        :content-chapter="workbenchStore.previewChapter"
        :lines="workbenchStore.previewLines"
        :start-line="workbenchStore.previewStartLine"
        :total-lines="workbenchStore.previewTotalLines"
        :has-prev="workbenchStore.previewHasPrev"
        :truncated="workbenchStore.previewTruncated"
        :loading="workbenchStore.previewLoading"
        :loading-more="workbenchStore.previewLoadingMore"
        :preview-mode="workbenchStore.previewMode"
        :content-mode="workbenchStore.contentMode"
        :editor="editorViewState"
        :chapter-diff="chapterDiffViewState"
        :highlight-line="workbenchStore.highlightLine"
        :can-prev-chapter="canPrevChapter"
        :can-next-chapter="canNextChapter"
        :clean-report="workbenchStore.cleanReport"
        :planned-files="workbenchStore.plan?.files ?? []"
        :active-output-target="workbenchStore.activeOutputTarget"
        :output-preview="workbenchStore.outputPreview"
        :output-preview-loading="workbenchStore.outputPreviewLoading"
        :blocking-message="blockingMessage"
        :busy="isSlowBusy"
        @update:preview-mode="workbenchStore.setPreviewMode($event)"
        @update:content-mode="workbenchStore.setContentMode($event)"
        @update:draft-title="workbenchStore.updateDraft({ title: $event })"
        @update:draft-body="workbenchStore.updateDraft({ body: $event })"
        @save-edit="workbenchStore.flushPendingEdit()"
        @toggle-chapter-diff="workbenchStore.toggleChapterDiff()"
        @revert-hunk="workbenchStore.revertChapterHunk($event)"
        @revert-chapter="workbenchStore.revertChapter()"
        @load-more="workbenchStore.loadMorePreview()"
        @load-prev="workbenchStore.loadPrevPreview()"
        @jump-hit="(hit) => workbenchStore.jumpToChapterLine(hit.chapterId, hit.line)"
        @prev-chapter="workbenchStore.selectAdjacentChapter(-1)"
        @next-chapter="workbenchStore.selectAdjacentChapter(1)"
        @split-at-line="handleSplitAtLine"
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
        :book="workbenchStore.activeBook"
        :chapters="workbenchStore.chapters"
        :clean-report="workbenchStore.cleanReport"
        :rules="presetsStore.rules"
        :cleansets="presetsStore.cleansets"
        :naming-presets="presetsStore.naming"
        :builtin-clean-defs="workbenchStore.builtinCleanDefs"
        :busy="isSlowBusy"
        @update:active-step="workbenchStore.setActiveStep($event)"
        @update:recipe="workbenchStore.recipe = $event"
        @recognition-change="
          requestReRecognize(workbenchStore.activeBook.source.encoding.charset, $event)
        "
        @clean-change="handleCleanChange"
        @apply-clean="workbenchStore.applyClean()"
        @filter-change="handleRecipePlanChange"
        @split-change="handleRecipePlanChange"
        @output-change="handleRecipePlanChange"
        @jump-hit="(hit) => workbenchStore.jumpToChapterLine(hit.chapterId, hit.line)"
        @pick-directory="handlePickOutputDir"
      />
    </div>

    <OutputPreview
      :plan="workbenchStore.plan"
      :blocking-message="blockingMessage"
      :can-execute="canExecuteAction"
      :executing="workbenchStore.isExecuting"
      :default-recipe-name="workbenchStore.activeBookName"
      @execute="handleExecute"
      @save-recipe="workbenchStore.saveCurrentAsRecipe($event)"
      @preview-file="workbenchStore.openOutputFilePreview($event)"
    />

    <ReRecognizeImpactDialog
      v-model:open="reRecognizeDialogOpen"
      :mode="reRecognizeDialogMode"
      :impact="reRecognizeImpact"
      :busy="workbenchStore.isBusy"
      @confirm="handleConfirmReRecognize"
      @cancel="handleCancelReRecognize"
    />
  </div>
</template>
