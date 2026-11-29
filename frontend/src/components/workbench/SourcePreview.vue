<script setup lang="ts">
import { computed, ref } from 'vue'
import ChapterBreakDialog from '@/components/workbench/ChapterBreakDialog.vue'
import CleanDiffView from '@/components/workbench/CleanDiffView.vue'
import OutputFilePreview from '@/components/workbench/OutputFilePreview.vue'
import SourcePreviewToolbar from '@/components/workbench/SourcePreviewToolbar.vue'
import SourceTextViewer from '@/components/workbench/SourceTextViewer.vue'
import type { MergedHostMeta } from '@/domain/workbench'
import type { OutputPreviewTarget } from '@/stores/helpers/workbenchPreview'
import type { HeadingLevel } from '@/types/recipe'
import type {
  CleanReport,
  OutlineNode,
  OutputPreviewResult,
  PlannedFile,
  PreviewViewMode,
} from '@/types/workbench'

const props = withDefaults(
  defineProps<{
    node: OutlineNode | null
    contentNode?: OutlineNode | null
    nodeTitle?: string
    lines: readonly string[]
    startLine: number
    hasPrev?: boolean
    truncated: boolean
    loading: boolean
    loadingMore?: boolean
    previewMode: PreviewViewMode
    highlightLine: number | null
    canPrevChapter?: boolean
    canNextChapter?: boolean
    mergedMeta?: MergedHostMeta | null
    cleanReport?: CleanReport | null
    plannedFiles?: readonly PlannedFile[]
    activeOutputTarget?: OutputPreviewTarget | null
    outputPreview?: OutputPreviewResult | null
    outputPreviewLoading?: boolean
    blockingMessage?: string | null
    busy?: boolean
  }>(),
  {
    contentNode: undefined,
    nodeTitle: '',
    hasPrev: false,
    loadingMore: false,
    canPrevChapter: false,
    canNextChapter: false,
    mergedMeta: null,
    cleanReport: null,
    plannedFiles: () => [],
    activeOutputTarget: null,
    outputPreview: null,
    outputPreviewLoading: false,
    blockingMessage: null,
    busy: false,
  },
)

const emit = defineEmits<{
  'update:previewMode': [mode: PreviewViewMode]
  'load-more': []
  'load-prev': []
  'jump-line': [line: number]
  'prev-chapter': []
  'next-chapter': []
  'split-at-line': [payload: { line: number; title: string; level: HeadingLevel }]
  'select-output-target': [target: OutputPreviewTarget]
}>()

const viewerNode = computed(() =>
  props.contentNode === undefined ? props.node : props.contentNode,
)

const monoFont = ref(false)
const splitDialogOpen = ref(false)
const splitCandidateLine = ref(0)
const splitCandidateText = ref('')

const openSplitDialog = (payload: { line: number; text: string }) => {
  splitCandidateLine.value = payload.line
  splitCandidateText.value = payload.text
  splitDialogOpen.value = true
}
</script>

<template>
  <section
    data-testid="workbench-source-preview"
    class="flex min-h-0 min-w-0 flex-1 flex-col bg-background"
  >
    <SourcePreviewToolbar
      :node="node"
      :node-title="nodeTitle"
      :preview-mode="previewMode"
      :mono-font="monoFont"
      :can-prev-chapter="canPrevChapter"
      :can-next-chapter="canNextChapter"
      :merged-meta="mergedMeta"
      @update:preview-mode="emit('update:previewMode', $event)"
      @toggle-font="monoFont = !monoFont"
      @prev-chapter="emit('prev-chapter')"
      @next-chapter="emit('next-chapter')"
    />

    <CleanDiffView
      v-if="previewMode === 'diff'"
      :samples="cleanReport?.samples ?? []"
      @jump-line="
        (line) => {
          emit('update:previewMode', 'source')
          emit('jump-line', line)
        }
      "
    />

    <OutputFilePreview
      v-else-if="previewMode === 'output'"
      :files="plannedFiles"
      :active-target="activeOutputTarget"
      :preview="outputPreview"
      :loading="outputPreviewLoading"
      :blocking-message="blockingMessage"
      @select-target="emit('select-output-target', $event)"
    />

    <SourceTextViewer
      v-else
      :node="viewerNode"
      :lines="lines"
      :start-line="startLine"
      :has-prev="hasPrev"
      :truncated="truncated"
      :loading="loading"
      :loading-more="loadingMore"
      :highlight-line="highlightLine"
      :mono-font="monoFont"
      :busy="busy"
      @load-more="emit('load-more')"
      @load-prev="emit('load-prev')"
      @request-split="openSplitDialog"
    />

    <ChapterBreakDialog
      v-model:open="splitDialogOpen"
      :line="splitCandidateLine"
      :line-text="splitCandidateText"
      :busy="busy"
      @confirm="emit('split-at-line', $event)"
    />
  </section>
</template>
