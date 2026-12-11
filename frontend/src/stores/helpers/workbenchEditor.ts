import { computed, onScopeDispose, ref } from 'vue'
import { workbenchApi } from '@/api/workbench'
import { readUserError } from '@/domain/error'
import type { ChapterPreviewFlow } from '@/stores/helpers/workbenchPreview'
import type { WorkbenchReadingFlow } from '@/stores/helpers/workbenchReading'
import type { WorkbenchRuntimeState } from '@/stores/helpers/workbenchState'
import type { ChapterEditorStatus, ContentViewMode } from '@/types/workbench'

const AUTOSAVE_DEBOUNCE_MS = 600

type BookEditorCacheEvictor = (bookId: string) => void

let evictBookCacheHandler: BookEditorCacheEvictor | null = null

/** 由按需加载的编辑器引擎注册按书缓存回收回调，避免主包静态引入 CodeMirror。 */
export function registerChapterEditorCacheEvictor(handler: BookEditorCacheEvictor): void {
  evictBookCacheHandler = handler
}

/** 释放指定书籍关联的编辑器撤销历史缓存（未加载编辑器引擎时为零成本空操作）。 */
export function evictChapterEditorCacheForBook(bookId: string): void {
  if (!bookId) return
  evictBookCacheHandler?.(bookId)
}

export function createChapterEditorFlow(
  state: WorkbenchRuntimeState,
  preview: ChapterPreviewFlow,
  onError: (err: unknown) => void,
  reading?: Pick<WorkbenchReadingFlow, 'getSessionLine' | 'requestLocalRestore'>,
) {
  const contentMode = ref<ContentViewMode>('reading')
  const editorChapterId = ref<string | null>(null)
  const editorHasTitleLine = ref(true)
  const draftTitle = ref('')
  const draftBody = ref('')
  const savedTitle = ref('')
  const savedBody = ref('')
  const editorStatus = ref<ChapterEditorStatus>('idle')
  const editorLoading = ref(false)
  const editorOversize = ref(false)
  const editorError = ref('')

  let autosaveTimer: ReturnType<typeof setTimeout> | null = null
  let loadSeq = 0
  let inFlightSave: Promise<boolean> | null = null

  const pendingTitle = computed<string | null>(() => {
    if (!editorHasTitleLine.value) return null
    const trimmed = draftTitle.value.trim()
    if (!trimmed || trimmed === savedTitle.value.trim()) return null
    return trimmed
  })

  const isBodyDirty = computed(() => draftBody.value !== savedBody.value)

  const isEditorDirty = computed(
    () => Boolean(editorChapterId.value) && (isBodyDirty.value || pendingTitle.value !== null),
  )

  const clearAutosaveTimer = () => {
    if (autosaveTimer !== null) {
      clearTimeout(autosaveTimer)
      autosaveTimer = null
    }
  }

  onScopeDispose(clearAutosaveTimer)

  const clearEditor = () => {
    clearAutosaveTimer()
    loadSeq += 1
    editorChapterId.value = null
    editorHasTitleLine.value = true
    draftTitle.value = ''
    draftBody.value = ''
    savedTitle.value = ''
    savedBody.value = ''
    editorStatus.value = 'idle'
    editorLoading.value = false
    editorOversize.value = false
    editorError.value = ''
  }

  const scheduleAutosave = () => {
    clearAutosaveTimer()
    autosaveTimer = setTimeout(() => {
      autosaveTimer = null
      void flushPendingEdit()
    }, AUTOSAVE_DEBOUNCE_MS)
  }

  const flushPendingEdit = async (): Promise<boolean> => {
    clearAutosaveTimer()
    if (inFlightSave) {
      await inFlightSave
    }
    const current = state.bookState.value
    const chapterId = editorChapterId.value
    if (!current || !chapterId || !isEditorDirty.value) return true
    if (!current.outline.chapters.some((c) => c.id === chapterId)) return true

    const bookId = current.book.id
    const prevRevision = current.book.revision
    const bodySnapshot = draftBody.value
    const titleArg = pendingTitle.value

    editorStatus.value = 'saving'
    editorError.value = ''

    const run = (async () => {
      try {
        const mutated = await workbenchApi.saveChapterContent(
          bookId,
          chapterId,
          titleArg,
          bodySnapshot,
        )
        if (!state.isCurrent(bookId)) return true
        state.acceptChapterMutation(mutated)
        if (editorChapterId.value === chapterId) {
          savedBody.value = bodySnapshot
          if (titleArg) savedTitle.value = titleArg
          if (isEditorDirty.value) {
            editorStatus.value = 'dirty'
            scheduleAutosave()
          } else {
            editorStatus.value = 'saved'
          }
        }
        if (mutated.book.revision !== prevRevision) {
          preview.markCleanStale()
          void preview.recomputePlan()
        }
        return true
      } catch (err) {
        if (editorChapterId.value === chapterId) {
          editorStatus.value = 'error'
          editorError.value = readUserError(err)?.message ?? ''
        }
        onError(err)
        return false
      } finally {
        inFlightSave = null
      }
    })()

    inFlightSave = run
    return run
  }

  const loadChapterForEdit = async (chapterId: string, force = false): Promise<void> => {
    const current = state.bookState.value
    if (!current) return
    if (editorChapterId.value && editorChapterId.value !== chapterId) {
      await flushPendingEdit()
    }
    if (
      !force &&
      editorChapterId.value === chapterId &&
      !editorLoading.value &&
      !editorOversize.value
    ) {
      return
    }
    const req = ++loadSeq
    const bookId = current.book.id
    const isInPlaceRefresh = editorChapterId.value === chapterId && !editorOversize.value
    if (!isInPlaceRefresh) editorLoading.value = true
    editorOversize.value = false
    editorError.value = ''
    try {
      const content = await workbenchApi.readChapterForEdit(bookId, chapterId)
      if (req !== loadSeq || !state.isCurrent(bookId)) return
      editorChapterId.value = content.chapter.id
      editorHasTitleLine.value = content.chapter.hasTitleLine
      draftTitle.value = content.chapter.title
      savedTitle.value = content.chapter.title
      draftBody.value = content.text
      savedBody.value = content.text
      editorStatus.value = 'idle'
      editorOversize.value = false
    } catch (err) {
      if (req !== loadSeq || !state.isCurrent(bookId)) return
      const parsed = readUserError(err)
      if (parsed?.code === 'book.chapter_too_large') {
        editorChapterId.value = chapterId
        editorOversize.value = true
        editorStatus.value = 'idle'
        draftBody.value = ''
        savedBody.value = ''
      } else {
        editorStatus.value = 'error'
        editorError.value = parsed?.message ?? ''
        onError(err)
      }
    } finally {
      if (req === loadSeq) editorLoading.value = false
    }
  }

  const updateDraft = (patch: { title?: string; body?: string }) => {
    if (!editorChapterId.value || editorOversize.value) return
    if (patch.title !== undefined) draftTitle.value = patch.title
    if (patch.body !== undefined) draftBody.value = patch.body
    editorError.value = ''
    if (isEditorDirty.value) {
      editorStatus.value = 'dirty'
      scheduleAutosave()
    } else {
      clearAutosaveTimer()
      const titleMatchesSaved =
        !editorHasTitleLine.value || draftTitle.value.trim() === savedTitle.value.trim()
      editorStatus.value = titleMatchesSaved ? 'saved' : 'idle'
    }
  }

  const setContentMode = async (mode: ContentViewMode): Promise<void> => {
    if (contentMode.value === mode && preview.previewMode.value === 'source') return
    if (contentMode.value === 'edit' && mode !== 'edit') {
      await flushPendingEdit()
      const chId = state.selectedChapterId.value
      contentMode.value = mode
      if (chId) {
        const savedLine = reading?.getSessionLine(chId) ?? 0
        if (savedLine > 0) reading?.requestLocalRestore(chId, savedLine)
        void preview.loadChapterPreview(chId, {
          targetLine: savedLine > 0 ? savedLine : null,
          force: true,
        })
      }
      return
    }
    contentMode.value = mode
    preview.previewMode.value = 'source'
    if (mode === 'edit' && state.selectedChapterId.value) {
      await loadChapterForEdit(state.selectedChapterId.value, true)
    } else if (mode !== 'edit' && state.selectedChapterId.value) {
      void preview.loadChapterPreview(state.selectedChapterId.value)
    }
  }

  const syncTitleFromOutline = (chapterId: string, newTitle: string) => {
    if (editorChapterId.value !== chapterId) return
    if (draftTitle.value.trim() === savedTitle.value.trim()) {
      draftTitle.value = newTitle
    }
    savedTitle.value = newTitle
  }

  return {
    contentMode,
    editorChapterId,
    editorHasTitleLine,
    draftTitle,
    draftBody,
    editorStatus,
    editorLoading,
    editorOversize,
    editorError,
    isEditorDirty,
    cancelPendingAutosave: clearAutosaveTimer,
    clearEditor,
    loadChapterForEdit,
    updateDraft,
    flushPendingEdit,
    setContentMode,
    syncTitleFromOutline,
  }
}

export type ChapterEditorFlow = ReturnType<typeof createChapterEditorFlow>
