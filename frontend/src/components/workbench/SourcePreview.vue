<script setup lang="ts">
import { computed, ref } from 'vue'
import ChapterBreakDialog from '@/components/workbench/ChapterBreakDialog.vue'
import ChapterDiffView from '@/components/workbench/ChapterDiffView.vue'
import ChapterEditor from '@/components/workbench/ChapterEditor.vue'
import CleanDiffView from '@/components/workbench/CleanDiffView.vue'
import OutputFilePreview from '@/components/workbench/OutputFilePreview.vue'
import SourcePreviewToolbar from '@/components/workbench/SourcePreviewToolbar.vue'
import SourceTextViewer from '@/components/workbench/SourceTextViewer.vue'
import type { OutputPreviewTarget } from '@/stores/helpers/workbenchPreview'
import type { HeadingLevel } from '@/types/recipe'
import type {
  BookCleanReport,
  ChapterDiffViewState,
  ChapterEditorViewState,
  ChapterEntry,
  ContentViewMode,
  OutputPreviewResult,
  PlannedFile,
  PreviewViewMode,
} from '@/types/workbench'

const props = withDefaults(
  defineProps<{
    bookId?: string
    chapters?: readonly ChapterEntry[]
    chapter: ChapterEntry | null
    contentChapter?: ChapterEntry | null
    lines: readonly string[]
    startLine: number
    totalLines?: number
    hasPrev?: boolean
    truncated: boolean
    loading: boolean
    loadingMore?: boolean
    previewMode: PreviewViewMode
    contentMode: ContentViewMode
    editor?: ChapterEditorViewState
    chapterDiff?: ChapterDiffViewState
    highlightLine: number | null
    canPrevChapter?: boolean
    canNextChapter?: boolean
    cleanReport?: BookCleanReport | null
    plannedFiles?: readonly PlannedFile[]
    activeOutputTarget?: OutputPreviewTarget | null
    outputPreview?: OutputPreviewResult | null
    outputPreviewLoading?: boolean
    blockingMessage?: string | null
    busy?: boolean
  }>(),
  {
    bookId: '',
    chapters: () => [],
    contentChapter: undefined,
    totalLines: 0,
    hasPrev: false,
    loadingMore: false,
    editor: () => ({
      hasTitleLine: true,
      draftTitle: '',
      draftBody: '',
      status: 'idle',
      loading: false,
      oversize: false,
      error: '',
    }),
    chapterDiff: () => ({
      open: false,
      data: null,
      loading: false,
      reverting: false,
    }),
    canPrevChapter: false,
    canNextChapter: false,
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
  'update:contentMode': [mode: ContentViewMode]
  'update:draftTitle': [title: string]
  'update:draftBody': [body: string]
  'save-edit': []
  'toggle-chapter-diff': []
  'revert-hunk': [hunkIndex: number]
  'revert-chapter': []
  'load-more': []
  'load-prev': []
  'jump-hit': [payload: { chapterId: string; line: number }]
  'prev-chapter': []
  'next-chapter': []
  'split-at-line': [payload: { line: number; title: string; level: HeadingLevel }]
  'select-output-target': [target: OutputPreviewTarget]
}>()

const viewerChapter = computed(() =>
  props.contentChapter === undefined ? props.chapter : props.contentChapter,
)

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
      :chapter="chapter"
      :preview-mode="previewMode"
      :content-mode="contentMode"
      :editor-status="editor.status"
      :chapter-diff-open="chapterDiff.open"
      :can-prev-chapter="canPrevChapter"
      :can-next-chapter="canNextChapter"
      @update:preview-mode="emit('update:previewMode', $event)"
      @update:content-mode="emit('update:contentMode', $event)"
      @toggle-chapter-diff="emit('toggle-chapter-diff')"
      @prev-chapter="emit('prev-chapter')"
      @next-chapter="emit('next-chapter')"
    />

    <CleanDiffView
      v-if="previewMode === 'diff'"
      :samples="cleanReport?.samples ?? []"
      :chapters="chapters"
      @jump-hit="emit('jump-hit', $event)"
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

    <ChapterDiffView
      v-else-if="chapterDiff.open"
      :chapter="chapter"
      :diff="chapterDiff.data"
      :loading="chapterDiff.loading"
      :reverting="chapterDiff.reverting"
      @revert-hunk="emit('revert-hunk', $event)"
      @revert-chapter="emit('revert-chapter')"
      @close="emit('toggle-chapter-diff')"
    />

    <ChapterEditor
      v-else-if="contentMode === 'edit'"
      :book-id="bookId"
      :chapter="chapter"
      :has-title-line="editor.hasTitleLine"
      :title="editor.draftTitle"
      :body="editor.draftBody"
      :status="editor.status"
      :loading="editor.loading"
      :oversize="editor.oversize"
      :error="editor.error"
      @update:title="emit('update:draftTitle', $event)"
      @update:body="emit('update:draftBody', $event)"
      @save-now="emit('save-edit')"
      @switch-to-raw="emit('update:contentMode', 'raw')"
    />

    <SourceTextViewer
      v-else
      :chapter="viewerChapter"
      :lines="lines"
      :start-line="startLine"
      :total-lines="totalLines"
      :has-prev="hasPrev"
      :truncated="truncated"
      :loading="loading"
      :loading-more="loadingMore"
      :highlight-line="highlightLine"
      :mono-font="contentMode === 'raw'"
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
