import { nextTick } from 'vue'
import { afterEach, describe, expect, it, vi } from 'vite-plus/test'
import { emitPreviewTaskChanged, emitPreviewTaskProgress } from '@/api/preview/tasks'
import { taskApi } from '@/api/tasks'
import { createDefaultRecipe } from '@/domain/workbench'
import { useSystemStore } from '@/stores/useSystemStore'
import { useTasksStore } from '@/stores/useTasksStore'
import type { TaskRecord, TaskSummary } from '@/types/task'

function makeSummary(patch: Partial<TaskSummary> = {}): TaskSummary {
  const now = new Date().toISOString()
  return {
    id: 'task-1',
    kind: 'single',
    name: 'Book A',
    status: 'running',
    stage: 'clean',
    progress: 30,
    revision: 2,
    attempt: 1,
    outputFormat: 'txt',
    splitMode: 'per-chapter',
    fileCount: 0,
    totalSize: 0,
    createdAt: now,
    updatedAt: now,
    ...patch,
  }
}

function makeRecord(patch: Partial<TaskRecord> = {}): TaskRecord {
  const summary = makeSummary(patch)
  return {
    ...summary,
    recipe: createDefaultRecipe(),
    files: [],
    ...patch,
  }
}

describe('useTasksStore', () => {
  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('enforces revision, attempt, and monotonic progress guards and syncs runningTaskCount', async () => {
    const systemStore = useSystemStore()
    const tasksStore = useTasksStore()
    tasksStore.startWatching()

    emitPreviewTaskChanged(makeSummary({ progress: 30, revision: 2, attempt: 1 }))
    await nextTick()
    expect(tasksStore.activeCount).toBe(1)
    expect(systemStore.runningTaskCount).toBe(1)

    // Monotonic progress accepted.
    emitPreviewTaskProgress({
      taskId: 'task-1',
      attempt: 1,
      revision: 3,
      stage: 'split',
      progress: 65,
    })
    expect(tasksStore.getById('task-1')?.progress).toBe(65)

    // Out-of-order / regressive progress rejected.
    emitPreviewTaskProgress({
      taskId: 'task-1',
      attempt: 1,
      revision: 4,
      stage: 'clean',
      progress: 40,
    })
    expect(tasksStore.getById('task-1')?.progress).toBe(65)

    // Stale snapshot revision rejected.
    emitPreviewTaskChanged(makeSummary({ status: 'queued', progress: 0, revision: 1, attempt: 1 }))
    expect(tasksStore.getById('task-1')?.status).toBe('running')

    // Terminal state rejects late progress.
    emitPreviewTaskChanged(
      makeSummary({ status: 'completed', progress: 100, revision: 5, attempt: 1 }),
    )
    await nextTick()
    expect(systemStore.runningTaskCount).toBe(0)
    emitPreviewTaskProgress({
      taskId: 'task-1',
      attempt: 1,
      revision: 6,
      stage: 'write',
      progress: 90,
    })
    expect(tasksStore.getById('task-1')?.progress).toBe(100)

    // Newer attempt overrides terminal snapshot.
    emitPreviewTaskChanged(makeSummary({ status: 'queued', progress: 0, revision: 1, attempt: 2 }))
    expect(tasksStore.getById('task-1')?.attempt).toBe(2)
    expect(tasksStore.getById('task-1')?.status).toBe('queued')

    tasksStore.stopWatching()
  })

  it('guards rapid task detail switching against out-of-order responses', async () => {
    const tasksStore = useTasksStore()
    tasksStore.upsertTask(
      makeSummary({ id: 'task-a', name: 'A', status: 'completed', fileCount: 1 }),
    )
    tasksStore.upsertTask(
      makeSummary({ id: 'task-b', name: 'B', status: 'completed', fileCount: 1 }),
    )

    let resolveA!: (rec: TaskRecord) => void
    const promiseA = new Promise<TaskRecord>((resolve) => {
      resolveA = resolve
    })
    const recB = makeRecord({
      id: 'task-b',
      name: 'B',
      status: 'completed',
      files: [{ path: '/out/b.txt', fileName: 'b.txt', size: 128, segmentIndex: 1 }],
      fileCount: 1,
    })
    vi.spyOn(taskApi, 'get').mockImplementation((id) => {
      if (id === 'task-a') return promiseA
      return Promise.resolve(recB)
    })

    const loadA = tasksStore.selectTaskDetail('task-a')
    await tasksStore.selectTaskDetail('task-b')
    expect(tasksStore.selectedDetail?.id).toBe('task-b')
    expect(tasksStore.selectedDetail?.files?.[0]?.fileName).toBe('b.txt')

    // Late task-a response must be discarded without overwriting task-b.
    resolveA(
      makeRecord({
        id: 'task-a',
        name: 'A',
        status: 'completed',
        files: [{ path: '/out/a.txt', fileName: 'a.txt', size: 64, segmentIndex: 1 }],
        fileCount: 1,
      }),
    )
    await loadA
    expect(tasksStore.selectedDetail?.id).toBe('task-b')
    expect(tasksStore.selectedDetail?.files?.[0]?.fileName).toBe('b.txt')
  })

  it('refreshes open task detail on status completion, ignores progress spam, and degrades gracefully on error', async () => {
    const tasksStore = useTasksStore()
    tasksStore.startWatching()

    const runningRec = makeRecord({ id: 'task-live', status: 'running', revision: 2, files: [] })
    const doneRec = makeRecord({
      id: 'task-live',
      status: 'completed',
      revision: 3,
      fileCount: 2,
      files: [
        { path: '/out/01.txt', fileName: '01.txt', size: 100, segmentIndex: 1 },
        { path: '/out/02.txt', fileName: '02.txt', size: 200, segmentIndex: 2 },
      ],
    })
    let callCount = 0
    const getSpy = vi.spyOn(taskApi, 'get').mockImplementation(async () => {
      callCount += 1
      return callCount === 1 ? runningRec : doneRec
    })

    emitPreviewTaskChanged(makeSummary({ id: 'task-live', status: 'running', revision: 2 }))
    await tasksStore.selectTaskDetail('task-live')
    expect(getSpy).toHaveBeenCalledTimes(1)

    // Progress ticks must never trigger redundant detail IPC fetches.
    emitPreviewTaskProgress({
      taskId: 'task-live',
      attempt: 1,
      revision: 2,
      stage: 'write',
      progress: 80,
    })
    await nextTick()
    expect(getSpy).toHaveBeenCalledTimes(1)

    // Transition to completed triggers automatic detail refresh.
    emitPreviewTaskChanged(
      makeSummary({
        id: 'task-live',
        status: 'completed',
        revision: 3,
        progress: 100,
        fileCount: 2,
      }),
    )
    await nextTick()
    await Promise.resolve()
    expect(getSpy).toHaveBeenCalledTimes(2)
    expect(tasksStore.selectedDetail?.files).toHaveLength(2)

    // Retrying back to queued clears stale files without fetching detail.
    emitPreviewTaskChanged(
      makeSummary({
        id: 'task-live',
        status: 'queued',
        attempt: 2,
        revision: 1,
        progress: 0,
        fileCount: 0,
      }),
    )
    expect(tasksStore.selectedDetail).toBeNull()
    expect(getSpy).toHaveBeenCalledTimes(2)

    // Missing/corrupt detail sets detailError while preserving summary in list.
    getSpy.mockRejectedValueOnce(new Error(JSON.stringify({ code: 'task.storage' })))
    await tasksStore.selectTaskDetail('task-live', true)
    expect(tasksStore.detailError).toBe(true)
    expect(tasksStore.selectedDetail).toBeNull()
    expect(tasksStore.getById('task-live')?.id).toBe('task-live')

    tasksStore.stopWatching()
  })
})
