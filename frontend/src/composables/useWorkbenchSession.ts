import { computed, onBeforeUnmount, onMounted, ref, watch } from 'vue'
import { onBeforeRouteLeave, useRoute, useRouter } from 'vue-router'
import { useDelayedLoading } from '@/composables/useDelayedLoading'
import { useFocusReadingSession } from '@/composables/useFocusReadingSession'
import { useWorkbenchDiagnosticActions } from '@/composables/useWorkbenchDiagnosticActions'
import { useWorkbenchReadingShortcuts } from '@/composables/useWorkbenchReadingShortcuts'
import { useWorkbenchSearchShortcuts } from '@/composables/useWorkbenchSearchShortcuts'
import { filterActiveDiagnostics } from '@/domain/workbench'
import { t } from '@/lib/i18n'
import { usePresetsStore } from '@/stores/usePresetsStore'
import { useSettingsStore } from '@/stores/useSettingsStore'
import { useSystemStore } from '@/stores/useSystemStore'
import { useWorkbenchStore } from '@/stores/useWorkbenchStore'
import type { RecognitionSpec } from '@/types/recipe'
import type { ChapterFindOpenRequest, ChapterFindViewState } from '@/types/search'
import type {
  ChapterDiffViewState,
  ChapterEditorViewState,
  OutputPreviewViewState,
  ReRecognizeImpact,
  SourceWindowViewState,
} from '@/types/workbench'

/** 编排单书工作台页面的路由同步、离开保存、重切影响确认与批处理动作。 */
export function useWorkbenchSession() {
  const route = useRoute()
  const router = useRouter()
  const systemStore = useSystemStore()
  const settingsStore = useSettingsStore()
  const presetsStore = usePresetsStore()
  const workbenchStore = useWorkbenchStore()

  const focusSession = useFocusReadingSession()
  const { focusReadingStore, exitFocusReading } = focusSession

  const isInspectingImpact = ref(false)
  const isSlowBusy = useDelayedLoading(() => workbenchStore.isBusy || isInspectingImpact.value)
  const canExecuteAction = computed(() => workbenchStore.isReadyToExecute && !isSlowBusy.value)
  const routeBookId = computed(() => String(route.params.bookId ?? '').trim())

  const reRecognizeDialogOpen = ref(false)
  const reRecognizeDialogMode = ref<'re-recognize' | 'reset'>('re-recognize')
  const reRecognizeImpact = ref<ReRecognizeImpact | null>(null)
  const pendingReRecognize = ref<{ encoding: string; spec: RecognitionSpec } | null>(null)
  const editorFindRequest = ref<ChapterFindOpenRequest | null>(null)

  const openEditorFind = (replaceMode: boolean, initialQuery?: string) => {
    editorFindRequest.value = {
      seq: (editorFindRequest.value?.seq ?? 0) + 1,
      replaceMode,
      initialQuery,
    }
  }

  const handleBeforeUnload = () => {
    if (workbenchStore.isEditorDirty) void workbenchStore.flushPendingEdit()
    void workbenchStore.reading.flush()
  }

  const handleVisibilityChange = () => {
    if (typeof document !== 'undefined' && document.visibilityState === 'hidden') {
      void workbenchStore.reading.flush()
    }
  }

  const isSourceActive = () =>
    workbenchStore.previewMode === 'source' && !workbenchStore.chapterDiffOpen

  const revealLeftPane = (run: () => void) => {
    if (focusReadingStore.active) exitFocusReading()
    run()
  }
  const handlePromoteChapterFind = () =>
    revealLeftPane(() => workbenchStore.promoteChapterFindToBook())

  useWorkbenchSearchShortcuts({
    isActiveBookOpen: () => Boolean(workbenchStore.activeBook),
    isEditingChapter: () => isSourceActive() && workbenchStore.contentMode === 'edit',
    canOpenChapterFind: () =>
      Boolean(workbenchStore.selectedChapter) &&
      isSourceActive() &&
      workbenchStore.contentMode !== 'edit',
    openBookSearch: (q) => revealLeftPane(() => workbenchStore.bookSearch.openBookSearch(q)),
    openBookReplace: (q) => revealLeftPane(() => workbenchStore.bookSearch.openBookReplace(q)),
    openChapterFind: (initialQuery) => workbenchStore.openChapterFind(initialQuery),
    openEditorFind,
  })

  useWorkbenchReadingShortcuts({
    isActiveBookOpen: () => Boolean(workbenchStore.activeBook),
    isFocusReading: () => focusReadingStore.active,
    isReadingMode: () => isSourceActive() && workbenchStore.contentMode === 'reading',
    isSourceViewerActive: () => isSourceActive() && workbenchStore.contentMode !== 'edit',
    isChapterFindOpen: () => workbenchStore.chapterFindOpen,
    toggleFocusReading: focusSession.toggleFocusReading,
    closeChapterFind: () => workbenchStore.closeChapterFind(),
    dismissFocusTransientPanels: () => focusReadingStore.dismissTransientPanels(),
    exitFocusReading,
    prevChapter: () => workbenchStore.selectAdjacentChapter(-1),
    nextChapter: () => workbenchStore.selectAdjacentChapter(1),
    stepFontSize: focusSession.stepReadingFontSize,
    resetFontSize: focusSession.resetReadingFontSize,
  })

  onMounted(async () => {
    window.addEventListener('beforeunload', handleBeforeUnload)
    document.addEventListener('visibilitychange', handleVisibilityChange)
    if (!workbenchStore.metadataLoaded) await workbenchStore.loadMetadata()
    if (!presetsStore.loaded) await presetsStore.loadAll()
  })

  onBeforeUnmount(() => {
    window.removeEventListener('beforeunload', handleBeforeUnload)
    document.removeEventListener('visibilitychange', handleVisibilityChange)
    void workbenchStore.reading.flush()
    exitFocusReading()
  })

  onBeforeRouteLeave(async () => {
    await workbenchStore.flushPendingEdit()
    await workbenchStore.reading.flush()
    exitFocusReading()
  })

  watch(
    routeBookId,
    async (bookId) => {
      if (!bookId) {
        void router.replace({ name: 'workbench' })
        return
      }
      if (workbenchStore.activeBookId === bookId) return
      const ok = await workbenchStore.openBook(bookId)
      if (!ok && routeBookId.value === bookId) {
        void router.replace({ name: 'workbench' })
      }
    },
    { immediate: true },
  )

  watch(
    () => workbenchStore.activeBookId,
    (nextId, prevId) => {
      if (nextId !== prevId) {
        reRecognizeDialogOpen.value = false
        pendingReRecognize.value = null
        reRecognizeImpact.value = null
      }
      if (prevId && !nextId) void router.replace({ name: 'workbench' })
    },
  )

  const activeDiagnostics = computed(() => {
    const book = workbenchStore.activeBook
    if (!book) return []
    return filterActiveDiagnostics(book.diagnostics, new Set(workbenchStore.ignoredDiagnosticCodes))
  })

  const activeDiagnosticsCount = computed(() => activeDiagnostics.value.length)
  const hasActiveDiagnosticErrors = computed(() =>
    activeDiagnostics.value.some((diag) => diag.severity === 'error'),
  )

  const blockingMessage = computed(() => {
    const key = workbenchStore.blockingReasonKey
    if (!key) return null
    return key.startsWith('workbench.') ? t(key) : key
  })

  const selectedChapterIndex = computed(() => {
    const id = workbenchStore.selectedChapterId
    return id ? workbenchStore.chapters.findIndex((c) => c.id === id) : -1
  })
  const canPrevChapter = computed(() => selectedChapterIndex.value > 0)
  const canNextChapter = computed(
    () =>
      selectedChapterIndex.value >= 0 &&
      selectedChapterIndex.value < workbenchStore.chapters.length - 1,
  )

  const sourceWindowViewState = computed<SourceWindowViewState>(() => ({
    chapter: workbenchStore.previewChapter,
    lines: workbenchStore.previewLines,
    startLine: workbenchStore.previewStartLine,
    totalLines: workbenchStore.previewTotalLines,
    hasPrev: workbenchStore.previewHasPrev,
    truncated: workbenchStore.previewTruncated,
    loading: workbenchStore.previewLoading,
    loadingMore: workbenchStore.previewLoadingMore,
    loadMoreError: workbenchStore.previewLoadMoreError,
    autoLoadCapped: workbenchStore.previewAutoLoadCapped,
    highlightLine: workbenchStore.highlightLine,
    highlightSeq: workbenchStore.highlightSeq,
    restoreLine: workbenchStore.reading.restoreLine,
    restoreSeq: workbenchStore.reading.restoreSeq,
  }))

  const chapterFindViewState = computed<ChapterFindViewState>(() => ({
    open: workbenchStore.chapterFindOpen,
    query: workbenchStore.chapterFindQuery,
    matchCase: workbenchStore.chapterFindMatchCase,
    regex: workbenchStore.chapterFindRegex,
    loading: workbenchStore.chapterFindLoading,
    error: workbenchStore.chapterFindError,
    currentIndex: workbenchStore.chapterFindIndex,
    totalCount: workbenchStore.chapterFindMatches.length,
    truncated: workbenchStore.chapterFindTruncated,
    focusSeq: workbenchStore.chapterFindFocusSeq,
  }))

  const editorViewState = computed<ChapterEditorViewState>(() => ({
    hasTitleLine: workbenchStore.editorHasTitleLine,
    draftTitle: workbenchStore.draftTitle,
    draftBody: workbenchStore.draftBody,
    status: workbenchStore.editorStatus,
    loading: workbenchStore.editorLoading,
    oversize: workbenchStore.editorOversize,
    error: workbenchStore.editorError,
    cacheEpoch: workbenchStore.editorCacheEpoch,
  }))

  const chapterDiffViewState = computed<ChapterDiffViewState>(() => ({
    open: workbenchStore.chapterDiffOpen,
    data: workbenchStore.chapterDiff,
    loading: workbenchStore.chapterDiffLoading,
    reverting: workbenchStore.chapterDiffReverting,
  }))

  const outputPreviewViewState = computed<OutputPreviewViewState>(() => ({
    files: workbenchStore.plan?.files ?? [],
    activeTarget: workbenchStore.activeOutputTarget,
    preview: workbenchStore.outputPreview,
    loading: workbenchStore.outputPreviewLoading,
  }))

  const requestReRecognize = async (encoding: string, spec: RecognitionSpec) => {
    const bookId = workbenchStore.activeBookId
    if (!bookId || isInspectingImpact.value || workbenchStore.isBusy) return
    isInspectingImpact.value = true
    try {
      const impact = await workbenchStore.inspectReRecognizeImpact()
      if (!impact || workbenchStore.activeBookId !== bookId) return
      if (impact.editedChapters > 0 || impact.trashedChapters > 0 || impact.cleanAppliedCount > 0) {
        reRecognizeDialogMode.value = 're-recognize'
        pendingReRecognize.value = { encoding, spec }
        reRecognizeImpact.value = impact
        reRecognizeDialogOpen.value = true
        return
      }
      await workbenchStore.reRecognize(encoding, spec, false)
    } finally {
      isInspectingImpact.value = false
    }
  }

  const requestResetBook = async () => {
    const book = workbenchStore.activeBook
    if (!book || isInspectingImpact.value || workbenchStore.isBusy) return
    const bookId = book.id
    isInspectingImpact.value = true
    try {
      const impact = await workbenchStore.inspectReRecognizeImpact()
      if (!impact || workbenchStore.activeBookId !== bookId) return
      reRecognizeDialogMode.value = 'reset'
      pendingReRecognize.value = {
        encoding: book.source.encoding.charset,
        spec: { mode: 'auto' },
      }
      reRecognizeImpact.value = impact
      reRecognizeDialogOpen.value = true
    } finally {
      isInspectingImpact.value = false
    }
  }

  const handleConfirmReRecognize = async () => {
    const pending = pendingReRecognize.value
    if (!pending || workbenchStore.isBusy) return
    const notice =
      reRecognizeDialogMode.value === 'reset' ? t('workbench.notices.bookRestored') : undefined
    const ok = await workbenchStore.reRecognize(pending.encoding, pending.spec, true, notice)
    if (ok) {
      reRecognizeDialogOpen.value = false
      pendingReRecognize.value = null
      reRecognizeImpact.value = null
    }
  }

  const handleCancelReRecognize = () => {
    pendingReRecognize.value = null
    reRecognizeImpact.value = null
  }

  const {
    isDiagnosticBusy,
    handleJumpChapter,
    handleSplitAtLine,
    handleSplitCandidate,
    handleAttachSingleChapter,
    handleDeleteChapters,
    handleAttachSuspicious,
    handleSwitchDiagnosticRule,
    handleOpenRecognitionStep,
  } = useWorkbenchDiagnosticActions({
    activeBook: () => workbenchStore.activeBook,
    activeBookId: () => workbenchStore.activeBookId,
    selectedChapterId: () => workbenchStore.selectedChapterId,
    chapters: () => workbenchStore.chapters,
    jumpToChapterLine: (id, line) => workbenchStore.jumpToChapterLine(id, line),
    splitChapter: (id, line, title, level) => workbenchStore.splitChapter(id, line, title, level),
    attachChapter: (id, dir) => workbenchStore.attachChapter(id, dir),
    deleteChapters: (ids) => workbenchStore.deleteChapters(ids),
    requestReRecognize,
    openRecognitionStep: () => {
      workbenchStore.stepPanelCollapsed = false
      workbenchStore.setActiveStep('recognition')
    },
    isBusy: computed(() => workbenchStore.isBusy),
  })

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
    void workbenchStore.saveRecipe()
    void workbenchStore.recomputePlan()
  }

  const handleRecipePlanChange = () => {
    void workbenchStore.saveRecipe()
    void workbenchStore.recomputePlan()
  }

  const handleCleanChange = () => {
    void workbenchStore.saveRecipe()
    void workbenchStore.previewClean()
  }

  const handleExecute = () => {
    void workbenchStore.executeExport(() => {
      void router.push({ name: 'tasks' })
    })
  }

  return {
    isSlowBusy,
    isDiagnosticBusy,
    canExecuteAction,
    activeDiagnostics,
    activeDiagnosticsCount,
    hasActiveDiagnosticErrors,
    blockingMessage,
    canPrevChapter,
    canNextChapter,
    readingSettings: computed(() => settingsStore.settings.reading),
    focusReadingStore,
    exitFocusReading,
    updateReadingSettings: focusSession.updateReadingSettings,
    setFocusOutlinePinned: focusSession.setFocusOutlinePinned,
    toggleFocusOutline: focusSession.toggleFocusOutline,
    sourceWindowViewState,
    editorFindRequest,
    chapterFindViewState,
    editorViewState,
    chapterDiffViewState,
    outputPreviewViewState,
    reRecognizeDialogOpen,
    reRecognizeDialogMode,
    reRecognizeImpact,
    requestReRecognize,
    requestResetBook,
    handleConfirmReRecognize,
    handleCancelReRecognize,
    handleJumpChapter,
    handleSplitAtLine,
    handleSplitCandidate,
    handleAttachSingleChapter,
    handleDeleteChapters,
    handleAttachSuspicious,
    handleSwitchDiagnosticRule,
    handleOpenRecognitionStep,
    handlePickOutputDir,
    handlePromoteChapterFind,
    handleRecipePlanChange,
    handleCleanChange,
    handleExecute,
  }
}
