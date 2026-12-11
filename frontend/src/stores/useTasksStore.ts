import { computed, onScopeDispose, ref, watch } from 'vue'
import { defineStore } from 'pinia'
import { taskApi } from '@/api/tasks'
import { resolvedLocale, t } from '@/lib/i18n'
import { useNoticeStore } from '@/stores/useNoticeStore'
import { useSystemStore } from '@/stores/useSystemStore'
import type {
  BatchSubmitRequest,
  TaskProgressEvent,
  TaskRecord,
  TaskStatus,
  TaskSummary,
} from '@/types/task'

const TERMINAL_STATUSES = new Set<TaskStatus>(['completed', 'failed', 'cancelled'])

function sortTasks(list: readonly TaskSummary[]): TaskSummary[] {
  return [...list].sort((a, b) => b.createdAt.localeCompare(a.createdAt))
}

const TASKS_ACTION_NOTICE_KEY = 'tasks:action'

export const useTasksStore = defineStore('tasks', () => {
  const noticeStore = useNoticeStore()
  const systemStore = useSystemStore()

  const tasks = ref<TaskSummary[]>([])
  const loading = ref(false)
  const loaded = ref(false)
  let loadedLocale = ''

  const selectedDetailId = ref<string | undefined>(undefined)
  const selectedDetail = ref<TaskRecord | null>(null)
  const detailLoading = ref(false)
  const detailError = ref(false)

  let unsubChanged: (() => void) | null = null
  let unsubProgress: (() => void) | null = null
  let detailReqSeq = 0
  let loadedDetailRevision = -1
  let loadedDetailAttempt = -1

  const activeCount = computed(
    () =>
      tasks.value.filter((item) => item.status === 'queued' || item.status === 'running').length,
  )

  const finishedCount = computed(
    () => tasks.value.filter((item) => TERMINAL_STATUSES.has(item.status)).length,
  )

  watch(activeCount, (count) => {
    systemStore.runningTaskCount = count
  })

  const getById = (id: string): TaskSummary | undefined =>
    tasks.value.find((item) => item.id === id)

  const clearDetailState = () => {
    detailReqSeq += 1
    selectedDetailId.value = undefined
    selectedDetail.value = null
    detailLoading.value = false
    detailError.value = false
    loadedDetailRevision = -1
    loadedDetailAttempt = -1
  }

  const selectTaskDetail = async (id: string | undefined, force = false): Promise<void> => {
    if (!id) {
      clearDetailState()
      return
    }
    const summary = getById(id)
    const targetRev = summary?.revision ?? -1
    const targetAttempt = summary?.attempt ?? -1
    if (
      !force &&
      selectedDetailId.value === id &&
      selectedDetail.value &&
      !detailError.value &&
      loadedDetailRevision === targetRev &&
      loadedDetailAttempt === targetAttempt
    ) {
      return
    }
    const switchedTask = selectedDetailId.value !== id
    selectedDetailId.value = id
    if (switchedTask) {
      selectedDetail.value = null
      loadedDetailRevision = -1
      loadedDetailAttempt = -1
    }
    detailError.value = false
    detailLoading.value = true
    const req = ++detailReqSeq
    try {
      const detail = await taskApi.get(id)
      if (req !== detailReqSeq || selectedDetailId.value !== id) return
      selectedDetail.value = detail
      loadedDetailRevision = detail.revision
      loadedDetailAttempt = detail.attempt
      detailError.value = false
    } catch {
      if (req !== detailReqSeq || selectedDetailId.value !== id) return
      selectedDetail.value = null
      loadedDetailRevision = -1
      loadedDetailAttempt = -1
      detailError.value = true
    } finally {
      if (req === detailReqSeq) {
        detailLoading.value = false
      }
    }
  }

  const upsertTask = (next: TaskSummary) => {
    const idx = tasks.value.findIndex((item) => item.id === next.id)
    let prev: TaskSummary | undefined
    if (idx < 0) {
      tasks.value = sortTasks([next, ...tasks.value])
    } else {
      const existing = tasks.value[idx]!
      if (next.attempt < existing.attempt) return
      if (next.attempt === existing.attempt && next.revision < existing.revision) return
      prev = existing
      const copy = [...tasks.value]
      copy[idx] = next
      tasks.value = sortTasks(copy)
    }

    if (selectedDetailId.value !== next.id) return
    if (next.status === 'queued' && (next.fileCount ?? 0) === 0) {
      detailReqSeq += 1
      detailLoading.value = false
      selectedDetail.value = null
      detailError.value = false
      loadedDetailRevision = -1
      loadedDetailAttempt = -1
      return
    }
    const statusChanged = !prev || prev.status !== next.status
    const fileCountChanged = (prev?.fileCount ?? 0) !== (next.fileCount ?? 0)
    const attemptChanged = !prev || prev.attempt !== next.attempt
    if (statusChanged || fileCountChanged || attemptChanged) {
      void selectTaskDetail(next.id, true)
    }
  }

  const applyProgress = (ev: TaskProgressEvent) => {
    const idx = tasks.value.findIndex((item) => item.id === ev.taskId)
    if (idx < 0) return
    const existing = tasks.value[idx]!
    if (TERMINAL_STATUSES.has(existing.status)) return
    if (ev.attempt !== existing.attempt) return
    if (ev.revision < existing.revision) return
    if (ev.progress < existing.progress) return
    const copy = [...tasks.value]
    copy[idx] = {
      ...existing,
      stage: ev.stage || existing.stage,
      progress: ev.progress,
      revision: ev.revision,
    }
    tasks.value = copy
  }

  const loadTasks = async (options?: { notify?: boolean }): Promise<void> => {
    loading.value = true
    try {
      const list = await taskApi.list()
      tasks.value = sortTasks(list)
      loaded.value = true
      loadedLocale = resolvedLocale.value
      if (selectedDetailId.value && !getById(selectedDetailId.value)) {
        clearDetailState()
      }
    } catch (err) {
      if (options?.notify !== false) {
        noticeStore.showError(err, t('tasks.notices.loadFailed'))
      }
    } finally {
      loading.value = false
    }
  }

  const ensureLoaded = async (): Promise<void> => {
    if (!loaded.value) {
      await loadTasks()
      return
    }
    if (loadedLocale !== resolvedLocale.value) {
      await loadTasks({ notify: false })
    }
  }

  const startWatching = () => {
    if (!unsubChanged) {
      unsubChanged = taskApi.subscribeTaskChanged(upsertTask)
    }
    if (!unsubProgress) {
      unsubProgress = taskApi.subscribeTaskProgress(applyProgress)
    }
  }

  const stopWatching = () => {
    unsubChanged?.()
    unsubChanged = null
    unsubProgress?.()
    unsubProgress = null
  }

  onScopeDispose(stopWatching)

  const submitBatch = async (req: BatchSubmitRequest): Promise<TaskSummary[] | null> => {
    try {
      const created = await taskApi.submitBatch(req)
      for (const rec of created) upsertTask(rec)
      return created
    } catch (err) {
      noticeStore.showError(err, t('tasks.notices.submitFailed'))
      return null
    }
  }

  const cancelTask = async (id: string): Promise<void> => {
    try {
      const updated = await taskApi.cancel(id)
      upsertTask(updated)
    } catch (err) {
      noticeStore.showError(err, {
        title: t('tasks.notices.cancelFailed'),
        replaceKey: TASKS_ACTION_NOTICE_KEY,
      })
    }
  }

  const retryTask = async (id: string): Promise<void> => {
    try {
      const updated = await taskApi.retry(id)
      upsertTask(updated)
      noticeStore.showInfo(t('tasks.notices.requeued'), {
        replaceKey: TASKS_ACTION_NOTICE_KEY,
      })
    } catch (err) {
      noticeStore.showError(err, {
        title: t('tasks.notices.retryFailed'),
        replaceKey: TASKS_ACTION_NOTICE_KEY,
      })
    }
  }

  const deleteTask = async (id: string): Promise<void> => {
    try {
      await taskApi.delete(id)
      tasks.value = tasks.value.filter((item) => item.id !== id)
      if (selectedDetailId.value === id) {
        clearDetailState()
      }
    } catch (err) {
      noticeStore.showError(err, {
        title: t('tasks.notices.deleteFailed'),
        replaceKey: TASKS_ACTION_NOTICE_KEY,
      })
    }
  }

  const clearFinished = async (): Promise<number> => {
    try {
      const removed = await taskApi.clearFinished()
      tasks.value = tasks.value.filter((item) => !TERMINAL_STATUSES.has(item.status))
      if (selectedDetailId.value && !getById(selectedDetailId.value)) {
        clearDetailState()
      }
      if (removed > 0) {
        noticeStore.showSuccess(t('tasks.notices.clearedFinished', { count: String(removed) }), {
          replaceKey: TASKS_ACTION_NOTICE_KEY,
        })
      }
      return removed
    } catch (err) {
      noticeStore.showError(err, {
        title: t('tasks.notices.clearFailed'),
        replaceKey: TASKS_ACTION_NOTICE_KEY,
      })
      return 0
    }
  }

  return {
    tasks,
    loading,
    loaded,
    selectedDetailId,
    selectedDetail,
    detailLoading,
    detailError,
    activeCount,
    finishedCount,
    getById,
    selectTaskDetail,
    upsertTask,
    applyProgress,
    loadTasks,
    ensureLoaded,
    startWatching,
    stopWatching,
    submitBatch,
    cancelTask,
    retryTask,
    deleteTask,
    clearFinished,
  }
})
