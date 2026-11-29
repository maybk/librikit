import { nextTick } from 'vue'
import { describe, expect, it } from 'vite-plus/test'
import { emitPreviewTaskChanged, emitPreviewTaskProgress } from '@/api/preview/tasks'
import { createDefaultRecipe } from '@/domain/workbench'
import { useSystemStore } from '@/stores/useSystemStore'
import { useTasksStore } from '@/stores/useTasksStore'
import type { TaskRecord } from '@/types/task'

function makeTask(patch: Partial<TaskRecord> = {}): TaskRecord {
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
    recipe: createDefaultRecipe(),
    createdAt: now,
    updatedAt: now,
    ...patch,
  }
}

describe('useTasksStore', () => {
  it('enforces revision, attempt, and monotonic progress guards and syncs runningTaskCount', async () => {
    const systemStore = useSystemStore()
    const tasksStore = useTasksStore()
    tasksStore.startWatching()

    emitPreviewTaskChanged(makeTask({ progress: 30, revision: 2, attempt: 1 }))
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
    emitPreviewTaskChanged(makeTask({ status: 'queued', progress: 0, revision: 1, attempt: 1 }))
    expect(tasksStore.getById('task-1')?.status).toBe('running')

    // Terminal state rejects late progress.
    emitPreviewTaskChanged(
      makeTask({ status: 'completed', progress: 100, revision: 5, attempt: 1 }),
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
    emitPreviewTaskChanged(makeTask({ status: 'queued', progress: 0, revision: 1, attempt: 2 }))
    expect(tasksStore.getById('task-1')?.attempt).toBe(2)
    expect(tasksStore.getById('task-1')?.status).toBe('queued')

    tasksStore.stopWatching()
  })
})
