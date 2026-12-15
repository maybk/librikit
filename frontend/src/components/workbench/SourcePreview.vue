<script setup lang="ts">
import { computed, ref } from 'vue'
import ChapterBreakDialog from '@/components/workbench/ChapterBreakDialog.vue'
import ChapterDiffView from '@/components/workbench/ChapterDiffView.vue'
import ChapterEditor from '@/components/workbench/ChapterEditor.vue'
import ChapterFindBar from '@/components/workbench/ChapterFindBar.vue'
import CleanDiffView from '@/components/workbench/CleanDiffView.vue'
import OutputFilePreview from '@/components/workbench/OutputFilePreview.vue'
import SourcePreviewToolbar from '@/components/workbench/SourcePreviewToolbar.vue'
import SourceTextViewer from '@/components/workbench/SourceTextViewer.vue'
import type { HeadingLevel } from '@/types/recipe'
import type {
  ChapterFindOpenRequest,
  ChapterFindPromotePayload,
  ChapterFindViewState,
  TextHighlightSpec,
} from '@/types/search'
import type { ReadingSettings } from '@/types/settings'
import type {
  BookCleanReport,
  ChapterDiffViewState,
  ChapterEditorViewState,
  ChapterEntry,
  ContentViewMode,
  OutputPreviewTarget,
  OutputPreviewViewState,
  PreviewViewMode,
  SourceWindowViewState,
} from '@/types/workbench'

const props = withDefaults(
  defineProps<{
    bookId?: string
    chapters?: readonly ChapterEntry[]
    chapter: ChapterEntry | null
    previewMode: PreviewViewMode
    contentMode: ContentViewMode
    sourceWindow: SourceWindowViewState
    chapterFind?: ChapterFindViewState
    textHighlight?: TextHighlightSpec | null
    editor?: ChapterEditorViewState
    editorFindRequest?: ChapterFindOpenRequest | null
    chapterDiff?: ChapterDiffViewState
    outputPreview?: OutputPreviewViewState
    canPrevChapter?: boolean
    canNextChapter?: boolean
    readingSettings?: ReadingSettings | null
    focusMode?: boolean
    cleanReport?: BookCleanReport | null
    blockingMessage?: string | null
    busy?: boolean
    revertChapter?: () => Promise<boolean>
    splitAtLine?: (payload: {
      line: number
      title: string
      level: HeadingLevel
    }) => Promise<boolean>
  }>(),
  {
    bookId: '',
    chapters: () => [],
    chapterFind: () => ({
      open: false,
      query: '',
      matchCase: false,
      regex: false,
      loading: false,
      error: '',
      currentIndex: -1,
      totalCount: 0,
      truncated: false,
      focusSeq: 0,
    }),
    textHighlight: null,
    editor: () => ({
      hasTitleLine: true,
      draftTitle: '',
      draftBody: '',
      status: 'idle',
      loading: false,
      oversize: false,
      error: '',
    }),
    editorFindRequest: null,
    chapterDiff: () => ({
      open: false,
      data: null,
      loading: false,
      reverting: false,
    }),
    outputPreview: () => ({
      files: [],
      activeTarget: null,
      preview: null,
      loading: false,
    }),
    canPrevChapter: false,
    canNextChapter: false,
    readingSettings: null,
    focusMode: false,
    cleanReport: null,
    blockingMessage: null,
    busy: false,
    revertChapter: undefined,
    splitAtLine: undefined,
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
  'load-more': []
  'load-prev': []
  'visible-line-change': [line: number]
  'restore-applied': []
  'jump-hit': [payload: { chapterId: string; line: number }]
  'prev-chapter': []
  'next-chapter': []
  'select-output-target': [target: OutputPreviewTarget]
  'close-chapter-find': []
  'update:chapterFindQuery': [value: string]
  'update:chapterFindMatchCase': [value: boolean]
  'update:chapterFindRegex': [value: boolean]
  'chapter-find-prev': []
  'chapter-find-next': []
  'promote-chapter-find': []
  'promote-editor-find': [payload: ChapterFindPromotePayload]
}>()

const viewerChapter = computed(() =>
  props.sourceWindow.chapter === undefined ? props.chapter : props.sourceWindow.chapter,
)

const activeChapterIndex = computed(() => {
  const id = props.chapter?.id
  return id ? props.chapters.findIndex((c) => c.id === id) : -1
})
const prevChapterEntry = computed<ChapterEntry | null>(() =>
  activeChapterIndex.value > 0 ? (props.chapters[activeChapterIndex.value - 1] ?? null) : null,
)
const nextChapterEntry = computed<ChapterEntry | null>(() =>
  activeChapterIndex.value >= 0 && activeChapterIndex.value < props.chapters.length - 1
    ? (props.chapters[activeChapterIndex.value + 1] ?? null)
    : null,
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
      v-if="!focusMode"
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
      :files="outputPreview.files"
      :active-target="outputPreview.activeTarget"
      :preview="outputPreview.preview"
      :loading="outputPreview.loading"
      :blocking-message="blockingMessage"
      @select-target="emit('select-output-target', $event)"
    />

    <ChapterDiffView
      v-else-if="chapterDiff.open"
      :chapter="chapter"
      :diff="chapterDiff.data"
      :loading="chapterDiff.loading"
      :reverting="chapterDiff.reverting"
      :revert-chapter="revertChapter"
      @revert-hunk="emit('revert-hunk', $event)"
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
      :cache-epoch="editor.cacheEpoch"
      :find-request="editorFindRequest"
      :seed-find-query="
        chapterFind.query || (textHighlight?.mode === 'literal' ? textHighlight.query : '')
      "
      :busy="busy"
      @update:title="emit('update:draftTitle', $event)"
      @update:body="emit('update:draftBody', $event)"
      @save-now="emit('save-edit')"
      @switch-to-raw="emit('update:contentMode', 'raw')"
      @promote-book-search="emit('promote-editor-find', $event)"
      @request-split="openSplitDialog"
    />

    <div v-else class="relative flex min-h-0 flex-1 flex-col">
      <ChapterFindBar
        :find="chapterFind"
        @update:query="emit('update:chapterFindQuery', $event)"
        @update:match-case="emit('update:chapterFindMatchCase', $event)"
        @update:regex="emit('update:chapterFindRegex', $event)"
        @prev="emit('chapter-find-prev')"
        @next="emit('chapter-find-next')"
        @promote-book-search="emit('promote-chapter-find')"
        @close="emit('close-chapter-find')"
      />

      <SourceTextViewer
        :chapter="viewerChapter"
        :prev-chapter="prevChapterEntry"
        :next-chapter="nextChapterEntry"
        :lines="sourceWindow.lines"
        :start-line="sourceWindow.startLine"
        :total-lines="sourceWindow.totalLines ?? 0"
        :has-prev="sourceWindow.hasPrev ?? false"
        :truncated="sourceWindow.truncated"
        :loading="sourceWindow.loading"
        :loading-more="sourceWindow.loadingMore ?? false"
        :load-more-error="sourceWindow.loadMoreError ?? false"
        :auto-load-capped="sourceWindow.autoLoadCapped ?? false"
        :highlight-line="sourceWindow.highlightLine"
        :highlight-seq="sourceWindow.highlightSeq ?? 0"
        :restore-line="sourceWindow.restoreLine ?? null"
        :restore-seq="sourceWindow.restoreSeq ?? 0"
        :text-highlight="textHighlight"
        :reading-settings="readingSettings"
        :mono-font="contentMode === 'raw'"
        :focus-mode="focusMode"
        :busy="busy"
        @load-more="emit('load-more')"
        @load-prev="emit('load-prev')"
        @prev-chapter="emit('prev-chapter')"
        @next-chapter="emit('next-chapter')"
        @visible-line-change="emit('visible-line-change', $event)"
        @restore-applied="emit('restore-applied')"
        @request-split="openSplitDialog"
      />
    </div>

    <ChapterBreakDialog
      v-model:open="splitDialogOpen"
      :line="splitCandidateLine"
      :line-text="splitCandidateText"
      :busy="busy"
      :split-at-line="splitAtLine"
    />
  </section>
</template>
