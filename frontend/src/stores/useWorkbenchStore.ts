import { computed, ref } from 'vue'
import { defineStore } from 'pinia'
import { workbenchApi } from '@/api/workbench'
import { createWorkbenchBookFlow } from '@/stores/helpers/workbenchBook'
import {
  createWorkbenchChaptersFlow,
  OUTLINE_UNDO_NOTICE_KEY,
} from '@/stores/helpers/workbenchChapters'
import { createChapterDiffFlow } from '@/stores/helpers/workbenchDiff'
import { createChapterEditorFlow } from '@/stores/helpers/workbenchEditor'
import { createLibraryFlow } from '@/stores/helpers/workbenchLibrary'
import { createWorkbenchChapterFindFlow } from '@/stores/helpers/workbenchChapterFind'
import { createChapterPreviewFlow } from '@/stores/helpers/workbenchPreview'
import { createWorkbenchReadingFlow } from '@/stores/helpers/workbenchReading'
import { createWorkbenchBookSearchFlow } from '@/stores/helpers/workbenchSearch'
import { createWorkbenchState } from '@/stores/helpers/workbenchState'
import { useNoticeStore } from '@/stores/useNoticeStore'
import { usePresetsStore } from '@/stores/usePresetsStore'
import { useSettingsStore } from '@/stores/useSettingsStore'
import { useTasksStore } from '@/stores/useTasksStore'
import type { TextHighlightSpec } from '@/types/search'
import type {
  BookMetadataPatch,
  BuiltinCleanDef,
  ChapterEntry,
  ContentViewMode,
  OutputPreviewTarget,
  PreviewViewMode,
  WorkbenchStepKey,
} from '@/types/workbench'

export const useWorkbenchStore = defineStore('workbench', () => {
  const noticeStore = useNoticeStore()
  const settingsStore = useSettingsStore()
  const presetsStore = usePresetsStore()
  const tasksStore = useTasksStore()

  const activeStep = ref<WorkbenchStepKey>('recognition')
  const stepPanelCollapsed = ref(false)
  const supportedCharsets = ref<string[]>(['UTF-8', 'GB18030'])
  const builtinCleanDefs = ref<BuiltinCleanDef[]>([])
  const metadataLoaded = ref(false)

  // 严格无环装配顺序：library -> state -> reading -> preview -> editor -> diff -> chapters -> book。
  const showError = (err: unknown, fallback?: string) => noticeStore.showError(err, fallback)
  const libraryFlow = createLibraryFlow({
    onError: showError,
    onInfo: (msg) => noticeStore.showInfo(msg),
    onSuccess: (msg) => noticeStore.showSuccess(msg),
  })

  const state = createWorkbenchState(libraryFlow.upsertBookFromManifest)
  const reading = createWorkbenchReadingFlow(state)
  const preview = createChapterPreviewFlow(state, showError, () => activeStep.value === 'clean')
  const editorFlow = createChapterEditorFlow(state, preview, showError, reading)
  const diffFlow = createChapterDiffFlow(state, preview, editorFlow, {
    onError: showError,
    onSuccess: (msg) => noticeStore.showSuccess(msg),
  })
  const chaptersFlow = createWorkbenchChaptersFlow(state, preview, editorFlow, diffFlow, reading, {
    onError: showError,
    onInfo: (msg, options) => noticeStore.showInfo(msg, options),
    onSuccess: (msg) => noticeStore.showSuccess(msg),
    dismissByKey: (replaceKey) => noticeStore.dismissByKey(replaceKey),
  })
  const bookFlow = createWorkbenchBookFlow(state, preview, editorFlow, diffFlow, reading, {
    getSettings: () => settingsStore.settings,
    getPresetById: (id) => presetsStore.getById(id),
    savePresetItem: (item) => presetsStore.saveItem(item),
    upsertTask: (record) => tasksStore.upsertTask(record),
    onError: showError,
    onInfo: (msg) => noticeStore.showInfo(msg),
    onSuccess: (msg, options) => noticeStore.showSuccess(msg, options),
    dismissOutlineUndo: () => noticeStore.dismissByKey(OUTLINE_UNDO_NOTICE_KEY),
  })

  const activeBook = computed(() => state.bookState.value?.book ?? null)
  const activeBookId = computed(() => state.bookState.value?.book.id ?? null)
  const activeBookName = computed(() => state.bookState.value?.book.name ?? '')
  const chapters = computed<ChapterEntry[]>(() => state.bookState.value?.outline.chapters ?? [])
  const trashedChapters = computed(() => state.bookState.value?.outline.trash ?? [])

  const selectedChapter = computed<ChapterEntry | null>(() => {
    const id = state.selectedChapterId.value
    return id ? (chapters.value.find((ch) => ch.id === id) ?? null) : null
  })

  const previewChapter = computed<ChapterEntry | null>(() => {
    const id = preview.previewChapterId.value
    return id ? (chapters.value.find((ch) => ch.id === id) ?? null) : null
  })

  const activeFilterMatchedIds = computed<ReadonlySet<string> | null>(() => {
    const filter = state.recipe.value.filter
    const ids = state.plan.value?.matchedNodeIds
    if (!filter || filter.conditions.length === 0 || !ids) return null
    return new Set(ids)
  })

  const loadMetadata = async (): Promise<void> => {
    try {
      const [booksList, charsets, cleanDefs] = await Promise.all([
        workbenchApi.listBooks(),
        workbenchApi.supportedCharsets(),
        workbenchApi.builtinCleanRules(),
      ])
      libraryFlow.setBooks(booksList)
      supportedCharsets.value = charsets
      builtinCleanDefs.value = cleanDefs
      metadataLoaded.value = true
    } catch (err) {
      noticeStore.showError(err)
    }
  }

  const updateBookMeta = async (bookId: string, patch: BookMetadataPatch): Promise<boolean> => {
    const manifest = await libraryFlow.updateBookMeta(bookId, patch)
    if (!manifest) return false
    if (state.bookState.value && state.bookState.value.book.id === manifest.id) {
      state.bookState.value = { ...state.bookState.value, book: manifest }
    }
    return true
  }

  const deleteBook = async (bookId: string): Promise<boolean> => {
    const ok = await libraryFlow.deleteBook(bookId)
    if (ok && state.isCurrent(bookId)) {
      // 书籍已从书库删除，先丢弃本地未保存草稿与待落盘续读位置，避免 closeBook 向已删书籍落盘报错。
      editorFlow.clearEditor()
      reading.clear()
      await bookFlow.closeBook()
    }
    return ok
  }

  const setPreviewMode = async (mode: PreviewViewMode) => {
    if (
      preview.previewMode.value === 'source' &&
      editorFlow.contentMode.value === 'edit' &&
      mode !== 'source'
    ) {
      await editorFlow.flushPendingEdit()
    }
    if (mode !== 'source') {
      diffFlow.closeChapterDiff()
      chapterFindFlow.closeFind()
    }
    preview.previewMode.value = mode
    if (mode === 'diff' && state.bookState.value) {
      void preview.ensureCleanPreview()
    } else if (mode === 'output' && state.bookState.value) {
      void preview.loadOutputPreview(state.recipe.value)
    }
  }

  const setActiveStep = (step: WorkbenchStepKey) => {
    activeStep.value = step
    if (step === 'clean' && state.bookState.value) {
      void preview.ensureCleanPreview()
    }
  }

  const setContentMode = async (mode: ContentViewMode) => {
    diffFlow.closeChapterDiff()
    if (mode === 'edit') chapterFindFlow.closeFind()
    await editorFlow.setContentMode(mode)
  }

  const openOutputFilePreview = async (target: OutputPreviewTarget) => {
    if (editorFlow.contentMode.value === 'edit') {
      await editorFlow.flushPendingEdit()
    }
    diffFlow.closeChapterDiff()
    preview.previewMode.value = 'output'
    void preview.loadOutputPreview(state.recipe.value, target)
  }

  const jumpToChapterLine = (chapterId: string, line: number | null = null) => {
    diffFlow.closeChapterDiff()
    preview.previewMode.value = 'source'
    if (editorFlow.contentMode.value === 'edit') {
      void editorFlow.setContentMode('raw')
    }
    const targetLine = line !== null && line >= -1 ? line : null
    chaptersFlow.selectChapter(chapterId, targetLine)
    state.requestOutlineReveal(chapterId, { align: 'center', clearSearch: true })
  }

  const highlightSource = ref<'book' | 'chapter'>('book')
  const bookSearchFlow = createWorkbenchBookSearchFlow(state, {
    jumpToChapterLine,
    onFocusHighlight: () => {
      highlightSource.value = 'book'
    },
  })
  const chapterFindFlow = createWorkbenchChapterFindFlow(state, preview, {
    getSelectedChapter: () => selectedChapter.value,
    isHighlightFocused: () => highlightSource.value === 'chapter',
    onFocusHighlight: () => {
      highlightSource.value = 'chapter'
    },
    onCloseHighlight: () => {
      if (highlightSource.value === 'chapter') {
        state.setHighlightLine(null)
        highlightSource.value = 'book'
      }
    },
  })

  const activeTextHighlight = computed<TextHighlightSpec | null>(() =>
    highlightSource.value === 'chapter'
      ? chapterFindFlow.highlight.value
      : bookSearchFlow.highlight.value,
  )

  const promoteChapterFindToBook = () => {
    const q = chapterFindFlow.query.value
    const mc = chapterFindFlow.matchCase.value
    const rx = chapterFindFlow.regex.value
    chapterFindFlow.closeFind()
    bookSearchFlow.applyFromChapterFind(q, mc, rx)
  }

  const ignoreDiagnosticCode = (code: string) => {
    if (!state.ignoredDiagnosticCodes.value.includes(code)) {
      state.ignoredDiagnosticCodes.value = [...state.ignoredDiagnosticCodes.value, code]
    }
  }

  const restoreIgnoredDiagnostics = () => {
    state.ignoredDiagnosticCodes.value = []
  }

  const toggleStepPanel = () => {
    stepPanelCollapsed.value = !stepPanelCollapsed.value
  }

  return {
    bookState: state.bookState,
    activeBook,
    activeBookId,
    activeBookName,
    chapters,
    trashedChapters,
    recipe: state.recipe,
    selectedRecipeId: state.selectedRecipeId,
    selectedChapterId: state.selectedChapterId,
    selectedChapterIds: state.selectedChapterIds,
    selectedChapter,
    previewChapter,
    plan: state.plan,
    planError: state.planError,
    cleanReport: state.cleanReport,
    activeStep,
    stepPanelCollapsed,
    diagnosticsOpen: state.diagnosticsOpen,
    ignoredDiagnosticCodes: state.ignoredDiagnosticCodes,
    previewMode: preview.previewMode,
    contentMode: editorFlow.contentMode,
    editorChapterId: editorFlow.editorChapterId,
    editorHasTitleLine: editorFlow.editorHasTitleLine,
    draftTitle: editorFlow.draftTitle,
    draftBody: editorFlow.draftBody,
    editorStatus: editorFlow.editorStatus,
    editorLoading: editorFlow.editorLoading,
    editorOversize: editorFlow.editorOversize,
    editorError: editorFlow.editorError,
    isEditorDirty: editorFlow.isEditorDirty,
    chapterDiffOpen: diffFlow.chapterDiffOpen,
    chapterDiff: diffFlow.chapterDiff,
    chapterDiffLoading: diffFlow.chapterDiffLoading,
    chapterDiffReverting: diffFlow.chapterDiffReverting,
    highlightLine: state.highlightLine,
    highlightSeq: state.highlightSeq,
    outlineRevealRequest: state.outlineRevealRequest,
    leftTab: bookSearchFlow.leftTab,
    bookSearchQuery: bookSearchFlow.query,
    bookSearchMatchCase: bookSearchFlow.matchCase,
    bookSearchRegex: bookSearchFlow.regex,
    bookSearchLoading: bookSearchFlow.loading,
    bookSearchError: bookSearchFlow.error,
    bookSearchResult: bookSearchFlow.result,
    activeBookSearchMatchKey: bookSearchFlow.activeMatchKey,
    bookSearchCollapsedIds: bookSearchFlow.collapsedChapterIds,
    bookSearchFocusSeq: bookSearchFlow.focusSeq,
    chapterFindOpen: chapterFindFlow.open,
    chapterFindQuery: chapterFindFlow.query,
    chapterFindMatchCase: chapterFindFlow.matchCase,
    chapterFindRegex: chapterFindFlow.regex,
    chapterFindFocusSeq: chapterFindFlow.focusSeq,
    chapterFindIndex: chapterFindFlow.currentIndex,
    chapterFindMatches: chapterFindFlow.matches,
    chapterFindTruncated: chapterFindFlow.truncated,
    chapterFindError: chapterFindFlow.error,
    chapterFindLoading: chapterFindFlow.loading,
    activeTextHighlight,
    batchSelectMode: state.batchSelectMode,
    books: libraryFlow.books,
    isImporting: libraryFlow.isImporting,
    isDeletingBook: libraryFlow.isDeletingBook,
    supportedCharsets,
    builtinCleanDefs,
    metadataLoaded,
    isOpening: state.isOpening,
    isBusy: state.isBusy,
    isExecuting: state.isExecuting,
    previewLines: preview.previewLines,
    previewStartLine: preview.previewStartLine,
    previewEndLine: preview.previewEndLine,
    previewTotalLines: preview.previewTotalLines,
    previewHasPrev: preview.previewHasPrev,
    previewTruncated: preview.previewTruncated,
    previewLoading: preview.previewLoading,
    previewLoadingMore: preview.previewLoadingMore,
    previewLoadMoreError: preview.previewLoadMoreError,
    previewAutoLoadCapped: preview.previewAutoLoadCapped,
    activeOutputTarget: preview.activeOutputTarget,
    outputPreview: preview.outputPreview,
    outputPreviewLoading: preview.outputPreviewLoading,
    blockingReasonKey: state.blockingReasonKey,
    isReadyToExecute: state.isReadyToExecute,
    canExecute: state.canExecute,
    activeFilterMatchedIds,
    loadMetadata,
    refreshBooks: libraryFlow.refreshBooks,
    parseBookFilename: libraryFlow.parseBookFilename,
    importBook: libraryFlow.importBook,
    importBookPaths: libraryFlow.importBookPaths,
    updateBookMeta,
    deleteBook,
    openBook: bookFlow.openBook,
    closeBook: bookFlow.closeBook,
    loadChapterPreview: preview.loadChapterPreview,
    loadMorePreview: preview.loadMorePreview,
    loadPrevPreview: preview.loadPrevPreview,
    setPreviewMode,
    setActiveStep,
    setContentMode,
    updateDraft: editorFlow.updateDraft,
    flushPendingEdit: editorFlow.flushPendingEdit,
    openChapterDiff: diffFlow.openChapterDiff,
    closeChapterDiff: diffFlow.closeChapterDiff,
    toggleChapterDiff: diffFlow.toggleChapterDiff,
    revertChapterHunk: diffFlow.revertChapterHunk,
    revertChapter: diffFlow.revertChapter,
    openOutputFilePreview,
    selectChapter: chaptersFlow.selectChapter,
    toggleChapterSelection: chaptersFlow.toggleChapterSelection,
    selectChapterRange: chaptersFlow.selectChapterRange,
    clearMultiSelection: chaptersFlow.clearMultiSelection,
    selectAdjacentChapter: chaptersFlow.selectAdjacentChapter,
    jumpToChapterLine,
    editChapterMeta: chaptersFlow.editChapterMeta,
    splitChapter: chaptersFlow.splitChapter,
    mergeChapters: chaptersFlow.mergeChapters,
    mergeSelectedChapters: chaptersFlow.mergeSelectedChapters,
    attachChapter: chaptersFlow.attachChapter,
    deleteChapters: chaptersFlow.deleteChapters,
    restoreChapters: chaptersFlow.restoreChapters,
    emptyTrash: chaptersFlow.emptyTrash,
    inspectReRecognizeImpact: bookFlow.inspectReRecognizeImpact,
    reRecognize: bookFlow.reRecognize,
    previewClean: preview.previewClean,
    applyClean: bookFlow.applyClean,
    recomputePlan: preview.recomputePlan,
    saveRecipe: bookFlow.saveRecipe,
    applyPresetRecipe: bookFlow.applyPresetRecipe,
    saveCurrentAsRecipe: bookFlow.saveCurrentAsRecipe,
    executeExport: bookFlow.executeExport,
    ignoreDiagnosticCode,
    restoreIgnoredDiagnostics,
    toggleStepPanel,
    setLeftTab: bookSearchFlow.setLeftTab,
    openBookSearch: bookSearchFlow.openBookSearch,
    setBookSearchQuery: bookSearchFlow.setQuery,
    setBookSearchMatchCase: bookSearchFlow.setMatchCase,
    setBookSearchRegex: bookSearchFlow.setRegex,
    clearBookSearch: bookSearchFlow.clearSearch,
    toggleBookSearchGroup: bookSearchFlow.toggleGroupCollapsed,
    toggleAllBookSearchGroups: bookSearchFlow.toggleAllGroups,
    jumpToBookSearchMatch: bookSearchFlow.jumpToMatch,
    openChapterFind: chapterFindFlow.openFind,
    closeChapterFind: chapterFindFlow.closeFind,
    setChapterFindQuery: chapterFindFlow.setQuery,
    setChapterFindMatchCase: chapterFindFlow.setMatchCase,
    setChapterFindRegex: chapterFindFlow.setRegex,
    stepChapterFind: chapterFindFlow.step,
    promoteChapterFindToBook,
    reading,
  }
})
