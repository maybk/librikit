<script setup lang="ts">
import CollapseSection from '@/components/common/CollapseSection.vue'
import DiagnosticsPanel from '@/components/workbench/DiagnosticsPanel.vue'
import FileBar from '@/components/workbench/FileBar.vue'
import FocusOutlineDrawer from '@/components/workbench/FocusOutlineDrawer.vue'
import FocusReadingDock from '@/components/workbench/FocusReadingDock.vue'
import FocusReadingSettingsDrawer from '@/components/workbench/FocusReadingSettingsDrawer.vue'
import OutputPreview from '@/components/workbench/OutputPreview.vue'
import ReRecognizeImpactDialog from '@/components/workbench/ReRecognizeImpactDialog.vue'
import SourcePreview from '@/components/workbench/SourcePreview.vue'
import StepPanel from '@/components/workbench/StepPanel.vue'
import StepPanelToggle from '@/components/workbench/StepPanelToggle.vue'
import WorkbenchLeftPane from '@/components/workbench/WorkbenchLeftPane.vue'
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
  isDiagnosticBusy,
  canExecuteAction,
  activeDiagnostics,
  activeDiagnosticsCount,
  hasActiveDiagnosticErrors,
  blockingMessage,
  canPrevChapter,
  canNextChapter,
  readingSettings,
  focusReadingStore,
  sourceWindowViewState,
  editorFindRequest,
  chapterFindViewState,
  editorViewState,
  chapterDiffViewState,
  outputPreviewViewState,
  reRecognizeDialogOpen,
  reRecognizeDialogMode,
  reRecognizeImpact,
  ...actions
} = useWorkbenchSession()

const { dropTargetAttrs, dropTargetClass } = useFileDropTarget({
  targetName: 'workbench',
  multiple: true,
  onDropPaths: (paths) => void workbenchStore.importBookPaths(paths),
})
</script>

<template>
  <div
    v-if="workbenchStore.activeBook"
    v-bind="dropTargetAttrs"
    :class="['flex h-full w-full flex-col overflow-hidden', dropTargetClass]"
  >
    <FileBar
      v-if="!focusReadingStore.active"
      :book="workbenchStore.activeBook"
      :supported-charsets="workbenchStore.supportedCharsets"
      :recipes="presetsStore.recipes"
      :selected-recipe-id="workbenchStore.selectedRecipeId"
      :diagnostics-count="activeDiagnosticsCount"
      :has-diagnostic-errors="hasActiveDiagnosticErrors"
      :diagnostics-open="workbenchStore.diagnosticsOpen"
      :busy="isSlowBusy"
      @change-encoding="actions.requestReRecognize($event, workbenchStore.recipe.recognition)"
      @select-recipe="workbenchStore.applyPresetRecipe($event)"
      @toggle-diagnostics="workbenchStore.diagnosticsOpen = !workbenchStore.diagnosticsOpen"
      @reset-book="actions.requestResetBook"
    />

    <CollapseSection v-if="!focusReadingStore.active" :open="workbenchStore.diagnosticsOpen">
      <DiagnosticsPanel
        :key="workbenchStore.activeBook.id"
        :diagnostics="workbenchStore.activeBook.diagnostics"
        :ignored-codes="workbenchStore.ignoredDiagnosticCodes"
        :chapters="workbenchStore.chapters"
        :rules="presetsStore.rules"
        :selected-chapter-id="workbenchStore.selectedChapterId"
        :busy="isDiagnosticBusy"
        @jump-chapter="actions.handleJumpChapter"
        @split-candidate="actions.handleSplitCandidate"
        @attach-chapter="actions.handleAttachSingleChapter"
        @delete-chapters="actions.handleDeleteChapters"
        @switch-rule="actions.handleSwitchDiagnosticRule"
        @open-recognition="actions.handleOpenRecognitionStep"
        @ignore-code="workbenchStore.ignoreDiagnosticCode($event)"
        @restore-ignored="workbenchStore.restoreIgnoredDiagnostics()"
        @attach-all-suspicious="actions.handleAttachSuspicious"
        @close="workbenchStore.diagnosticsOpen = false"
      />
    </CollapseSection>

    <div class="relative flex min-h-0 flex-1 overflow-hidden">
      <FocusOutlineDrawer
        v-if="focusReadingStore.active"
        :chapters="workbenchStore.chapters"
        :selected-chapter-id="workbenchStore.selectedChapterId"
        :hovered="focusReadingStore.outlineHovered"
        :pinned="focusReadingStore.outlinePinned"
        @select="workbenchStore.selectChapter($event)"
        @update:hovered="focusReadingStore.setOutlineHovered($event)"
        @update:pinned="actions.setFocusOutlinePinned($event)"
      />

      <WorkbenchLeftPane
        v-else
        :active-tab="workbenchStore.leftTab"
        :chapters="workbenchStore.chapters"
        :trashed-chapters="workbenchStore.trashedChapters"
        :diagnostics="activeDiagnostics"
        :selected-chapter-id="workbenchStore.selectedChapterId"
        :selected-chapter-ids="workbenchStore.selectedChapterIds"
        :reveal-request="workbenchStore.outlineRevealRequest"
        :batch-select-mode="workbenchStore.batchSelectMode"
        :matched-node-ids="workbenchStore.activeFilterMatchedIds"
        :plan="workbenchStore.plan"
        :busy="isSlowBusy"
        :search-state="workbenchStore.bookSearch.viewState"
        :delete-chapters="(ids) => workbenchStore.deleteChapters(ids)"
        :revert-chapter="(id) => workbenchStore.revertChapter(id)"
        :restore-chapters="(ids) => workbenchStore.restoreChapters(ids)"
        :empty-trash="() => workbenchStore.emptyTrash()"
        :replace-book-all="() => workbenchStore.bookSearch.replaceAllInBook()"
        @update:active-tab="workbenchStore.setLeftTab($event)"
        @select="workbenchStore.selectChapter($event)"
        @toggle-multi="workbenchStore.toggleChapterSelection($event)"
        @range-select="workbenchStore.selectChapterRange($event)"
        @clear-multi="workbenchStore.clearMultiSelection()"
        @toggle-batch-select="workbenchStore.batchSelectMode = !workbenchStore.batchSelectMode"
        @merge-selected="workbenchStore.mergeSelectedChapters()"
        @edit-chapter="(id, title, level) => workbenchStore.editChapterMeta(id, title, level)"
        @view-diff="workbenchStore.openChapterDiff($event)"
        @attach-chapter="(id, dir) => workbenchStore.attachChapter(id, dir)"
        @update:search-query="workbenchStore.bookSearch.setQuery($event)"
        @update:search-match-case="workbenchStore.bookSearch.setMatchCase($event)"
        @update:search-regex="workbenchStore.bookSearch.setRegex($event)"
        @update:search-replace-open="workbenchStore.bookSearch.setReplaceOpen($event)"
        @update:search-replace-text="workbenchStore.bookSearch.setReplaceText($event)"
        @toggle-search-group="workbenchStore.bookSearch.toggleGroupCollapsed($event)"
        @toggle-all-search-groups="workbenchStore.bookSearch.toggleAllGroups()"
        @select-search-match="workbenchStore.bookSearch.jumpToMatch($event)"
        @replace-search-chapter="workbenchStore.bookSearch.replaceInChapter($event)"
        @replace-search-match="workbenchStore.bookSearch.replaceSingleMatch($event)"
      />

      <div class="relative flex min-h-0 min-w-0 flex-1 flex-col">
        <SourcePreview
          :book-id="workbenchStore.activeBook.id"
          :chapters="workbenchStore.chapters"
          :chapter="workbenchStore.selectedChapter"
          :preview-mode="workbenchStore.previewMode"
          :content-mode="workbenchStore.contentMode"
          :source-window="sourceWindowViewState"
          :chapter-find="chapterFindViewState"
          :text-highlight="workbenchStore.activeTextHighlight"
          :editor="editorViewState"
          :editor-find-request="editorFindRequest"
          :chapter-diff="chapterDiffViewState"
          :output-preview="outputPreviewViewState"
          :can-prev-chapter="canPrevChapter"
          :can-next-chapter="canNextChapter"
          :reading-settings="readingSettings"
          :focus-mode="focusReadingStore.active"
          :clean-report="workbenchStore.cleanReport"
          :blocking-message="blockingMessage"
          :busy="isSlowBusy"
          :revert-chapter="() => workbenchStore.revertChapter()"
          :split-at-line="actions.handleSplitAtLine"
          @update:preview-mode="workbenchStore.setPreviewMode($event)"
          @update:content-mode="workbenchStore.setContentMode($event)"
          @update:draft-title="workbenchStore.updateDraft({ title: $event })"
          @update:draft-body="workbenchStore.updateDraft({ body: $event })"
          @save-edit="workbenchStore.flushPendingEdit()"
          @toggle-chapter-diff="workbenchStore.toggleChapterDiff()"
          @revert-hunk="workbenchStore.revertChapterHunk($event)"
          @load-more="workbenchStore.loadMorePreview()"
          @load-prev="workbenchStore.loadPrevPreview()"
          @visible-line-change="workbenchStore.reading.reportVisibleLine($event)"
          @restore-applied="workbenchStore.reading.markRestoreApplied()"
          @jump-hit="(hit) => workbenchStore.jumpToChapterLine(hit.chapterId, hit.line)"
          @prev-chapter="workbenchStore.selectAdjacentChapter(-1)"
          @next-chapter="workbenchStore.selectAdjacentChapter(1)"
          @select-output-target="workbenchStore.openOutputFilePreview($event)"
          @close-chapter-find="workbenchStore.closeChapterFind()"
          @update:chapter-find-query="workbenchStore.setChapterFindQuery($event)"
          @update:chapter-find-match-case="workbenchStore.setChapterFindMatchCase($event)"
          @update:chapter-find-regex="workbenchStore.setChapterFindRegex($event)"
          @chapter-find-prev="workbenchStore.stepChapterFind(-1)"
          @chapter-find-next="workbenchStore.stepChapterFind(1)"
          @promote-chapter-find="actions.handlePromoteChapterFind"
          @promote-editor-find="workbenchStore.promoteEditorFindToBook($event)"
        />

        <FocusReadingDock
          v-if="focusReadingStore.active"
          :outline-open="focusReadingStore.isOutlineVisible"
          :settings-open="focusReadingStore.isSettingsVisible"
          :chapter-find-open="workbenchStore.chapterFindOpen"
          :hide-for-overlay="focusReadingStore.settingsOpen && !focusReadingStore.settingsPinned"
          @toggle-outline="actions.toggleFocusOutline()"
          @toggle-settings="focusReadingStore.toggleSettingsPanel()"
          @open-find="workbenchStore.openChapterFind()"
          @exit-focus="actions.exitFocusReading()"
        />
      </div>

      <FocusReadingSettingsDrawer
        v-if="focusReadingStore.active"
        :reading="readingSettings"
        :open="focusReadingStore.settingsOpen"
        :pinned="focusReadingStore.settingsPinned"
        @update:reading="actions.updateReadingSettings($event)"
        @update:pinned="focusReadingStore.setSettingsPinned($event)"
        @close="focusReadingStore.setSettingsOpen(false)"
      />

      <StepPanelToggle
        v-if="!focusReadingStore.active"
        :collapsed="workbenchStore.stepPanelCollapsed"
        :shortcut-modifier="desktopWindowStore.platform === 'macos' ? '⌘' : 'Ctrl+'"
        @toggle="workbenchStore.toggleStepPanel()"
      />

      <StepPanel
        v-if="!focusReadingStore.active"
        v-show="!workbenchStore.stepPanelCollapsed"
        :active-step="workbenchStore.activeStep"
        :recipe="workbenchStore.recipe"
        :book="workbenchStore.activeBook"
        :supported-charsets="workbenchStore.supportedCharsets"
        :chapters="workbenchStore.chapters"
        :clean-report="workbenchStore.cleanReport"
        :rules="presetsStore.rules"
        :cleansets="presetsStore.cleansets"
        :naming-presets="presetsStore.naming"
        :builtin-clean-defs="workbenchStore.builtinCleanDefs"
        :busy="isSlowBusy"
        :apply-clean="() => workbenchStore.applyClean()"
        @update:active-step="workbenchStore.setActiveStep($event)"
        @update:recipe="workbenchStore.recipe = $event"
        @change-encoding="actions.requestReRecognize($event, workbenchStore.recipe.recognition)"
        @recognition-change="
          actions.requestReRecognize(workbenchStore.activeBook.source.encoding.charset, $event)
        "
        @clean-change="actions.handleCleanChange"
        @filter-change="actions.handleRecipePlanChange"
        @split-change="actions.handleRecipePlanChange"
        @output-change="actions.handleRecipePlanChange"
        @jump-hit="(hit) => workbenchStore.jumpToChapterLine(hit.chapterId, hit.line)"
        @pick-directory="actions.handlePickOutputDir"
      />
    </div>

    <OutputPreview
      v-if="!focusReadingStore.active"
      :plan="workbenchStore.plan"
      :blocking-message="blockingMessage"
      :can-execute="canExecuteAction"
      :executing="workbenchStore.isExecuting"
      :default-recipe-name="workbenchStore.activeBookName"
      :save-recipe="(name) => workbenchStore.saveCurrentAsRecipe(name)"
      @execute="actions.handleExecute"
      @preview-file="workbenchStore.openOutputFilePreview($event)"
    />

    <ReRecognizeImpactDialog
      v-model:open="reRecognizeDialogOpen"
      :mode="reRecognizeDialogMode"
      :impact="reRecognizeImpact"
      :busy="workbenchStore.isBusy"
      @confirm="actions.handleConfirmReRecognize"
      @cancel="actions.handleCancelReRecognize"
    />
  </div>
</template>
