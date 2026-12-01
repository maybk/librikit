import { computed, onScopeDispose, ref, watch } from 'vue'
import { defineStore } from 'pinia'
import { taskApi } from '@/api/tasks'
import { t } from '@/lib/i18n'
import { useNoticeStore } from '@/stores/useNoticeStore'
import { useSystemStore } from '@/stores/useSystemStore'
import type { BatchSubmitRequest, TaskProgressEvent, TaskRecord, TaskStatus } from '@/types/task'

const TERMINAL_STATUSES = new Set<TaskStatus>(['completed', 'failed', 'cancelled'])

function sortTasks(list: readonly TaskRecord[]): TaskRecord[] {
  return [...list].sort((a, b) => b.createdAt.localeCompare(a.createdAt))
}

const TASKS_ACTION_NOTICE_KEY = 'tasks:action'

export const useTasksStore = defineStore('tasks', () => {
  const noticeStore = useNoticeStore()
  const systemStore = useSystemStore()

  const tasks = ref<TaskRecord[]>([])
  const loading = ref(false)
  const loaded = ref(false)

  let unsubChanged: (() => void) | null = null
  let unsubProgress: (() => void) | null = null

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

  const upsertTask = (next: TaskRecord) => {
    const idx = tasks.value.findIndex((item) => item.id === next.id)
    if (idx < 0) {
      tasks.value = sortTasks([next, ...tasks.value])
      return
    }
    const existing = tasks.value[idx]!
    if (next.attempt < existing.attempt) return
    if (next.attempt === existing.attempt && next.revision < existing.revision) return
    const copy = [...tasks.value]
    copy[idx] = next
    tasks.value = sortTasks(copy)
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

  const getById = (id: string): TaskRecord | undefined => tasks.value.find((item) => item.id === id)

  const loadTasks = async (options?: { notify?: boolean }): Promise<void> => {
    loading.value = true
    try {
      const list = await taskApi.list()
      tasks.value = sortTasks(list)
      loaded.value = true
    } catch (err) {
      if (options?.notify !== false) {
        noticeStore.showError(err, t('tasks.notices.loadFailed'))
      }
    } finally {
      loading.value = false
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

  const submitBatch = async (req: BatchSubmitRequest): Promise<TaskRecord[] | null> => {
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
    activeCount,
    finishedCount,
    getById,
    upsertTask,
    applyProgress,
    loadTasks,
    startWatching,
    stopWatching,
    submitBatch,
    cancelTask,
    retryTask,
    deleteTask,
    clearFinished,
  }
})
