import { flushPromises } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vite-plus/test'
import { workbenchApi } from '@/api/workbench'
import { useNoticeStore } from '@/stores/useNoticeStore'
import { usePresetsStore } from '@/stores/usePresetsStore'
import { useTasksStore } from '@/stores/useTasksStore'
import { useWorkbenchStore } from '@/stores/useWorkbenchStore'
import { deepClone } from '@/utils/clone'

describe('useWorkbenchStore', () => {
  it('keeps the previous session available if another file cannot open', async () => {
    const store = useWorkbenchStore()
    await store.openFile('/Users/demo/Books/三国演义_节选.txt')
    const sessionId = store.snapshot!.id
    const close = vi.spyOn(workbenchApi, 'close')
    const open = vi.spyOn(workbenchApi, 'open').mockRejectedValueOnce(new Error('unreadable'))
    try {
      expect(await store.openFile('/unreadable.txt')).toBe(false)
      expect(store.snapshot?.id).toBe(sessionId)
      expect(close).not.toHaveBeenCalledWith(sessionId)
      await store.recomputePlan()
      expect(store.canExecute).toBe(true)
    } finally {
      close.mockRestore()
      open.mockRestore()
    }
  })

  it('rejects late updates from a replaced or closed session', async () => {
    const store = useWorkbenchStore()
    await store.openFile('/Users/demo/Books/三国演义_节选.txt')
    const previous = deepClone(store.snapshot!)
    await store.openFile('/Users/demo/Books/Pride_and_Prejudice.txt')
    const current = store.snapshot!.id
    expect(store.acceptSnapshot({ ...previous, revision: previous.revision + 10 })).toBe(false)
    expect(store.snapshot?.id).toBe(current)
    await store.closeSession()
    expect(store.acceptSnapshot(previous)).toBe(false)
    expect(store.snapshot).toBeNull()
  })

  it('opens a file, enforces monotonic revisions, validates dispositions, and executes into task queue', async () => {
    const presetsStore = usePresetsStore()
    const tasksStore = useTasksStore()
    const store = useWorkbenchStore()
    await presetsStore.loadAll()

    const opened = await store.openFile('/Users/demo/Books/三国演义_节选.txt')
    expect(opened).toBe(true)
    expect(store.snapshot?.source.name).toBe('三国演义_节选')
    expect(store.snapshot?.clean).not.toBeNull()
    expect(store.canExecute).toBe(true)

    // Filter updates matchedNodeIds for outline dimming.
    store.recipe.filter = {
      operator: 'AND',
      conditions: [{ match: 'contains', scope: 'title', keyword: '桃园' }],
    }
    await store.recomputePlan()
    expect(store.activeFilterMatchedIds?.has('node-ch-1')).toBe(true)
    expect(store.activeFilterMatchedIds?.has('node-ch-2')).toBe(false)
    store.recipe.filter = null
    await store.recomputePlan()
    expect(store.activeFilterMatchedIds).toBeNull()

    // Stale revision for the same session is rejected.
    const currentRev = store.snapshot!.revision
    const rejected = store.acceptSnapshot({
      ...deepClone(store.snapshot!),
      revision: currentRev - 1,
    })
    expect(rejected).toBe(false)

    // Dangling attach_previous blocks execution.
    const firstId = store.snapshot!.outline.nodes[0]!.id
    await store.setDispositions({ [firstId]: 'attach_previous' })
    expect(store.blockingReasonKey).toBe('workbench.blocking.danglingAttachPrevious')
    expect(store.canExecute).toBe(false)

    // Restoring include unblocks execution.
    await store.setDispositions({ [firstId]: 'include' })
    expect(store.blockingReasonKey).toBeNull()
    expect(store.canExecute).toBe(true)

    // Execute queues task and syncs to tasksStore.
    const task = await store.execute()
    expect(task).not.toBeNull()
    expect(tasksStore.tasks.some((t) => t.id === task!.id)).toBe(true)

    // Save current settings as a new user recipe.
    const saved = await store.saveCurrentAsRecipe('My Custom Flow')
    expect(saved).toBe(true)
    expect(presetsStore.recipes.some((r) => r.name === 'My Custom Flow')).toBe(true)

    // Manual split, undo, range selection + adjacent merge, and live output preview.
    const initialCount = store.snapshot!.outline.nodes.length
    const splitTargetLine = store.snapshot!.outline.nodes[0]!.range.startLine + 1
    expect(await store.addManualSplit(splitTargetLine, 'Manual Chapter', 3)).toBe(true)
    expect(store.snapshot!.outline.nodes.length).toBe(initialCount + 1)
    expect(store.selectedNode?.title.display).toBe('Manual Chapter')

    expect(await store.removeManualSplit(splitTargetLine)).toBe(true)
    expect(store.snapshot!.outline.nodes.length).toBe(initialCount)

    // Adjacent selection + merge into one chapter.
    const first = store.snapshot!.outline.nodes[0]!.id
    const second = store.snapshot!.outline.nodes[1]!.id
    store.selectNode(first)
    store.selectNodeRange(second)
    expect(store.selectedNodeIds).toEqual([first, second])
    expect(await store.mergeSelectedNodes()).toBe(true)
    expect(store.snapshot!.edits[second]?.disposition).toBe('attach_previous')

    // Switch to live output preview mode and verify rendered text loaded.
    store.recipe.split = { mode: 'per_chapter', level: 3 }
    await store.recomputePlan()
    store.setPreviewMode('output')
    await Promise.resolve()
    await Promise.resolve()
    expect(store.previewMode).toBe('output')
    expect(store.outputPreview?.text.length).toBeGreaterThan(0)
  })

  it('switches chapter previews atomically, deduplicates in-flight loads, and hits session cache on revisit', async () => {
    const store = useWorkbenchStore()
    await store.openFile('/Users/demo/Books/三国演义_节选.txt')
    await flushPromises()

    const nodes = store.snapshot!.outline.nodes
    const first = nodes[0]!
    const second = nodes[1]!
    const third = nodes[2]!
    expect(store.previewNode?.id).toBe(first.id)
    const firstLinesSnapshot = [...store.previewLines]

    const originalReadWindow = workbenchApi.readWindow.bind(workbenchApi)
    let releaseSecond: (() => void) | null = null
    let releaseThird: (() => void) | null = null
    const readSpy = vi
      .spyOn(workbenchApi, 'readWindow')
      .mockImplementation((sessionId, range, fromLine, maxLines, maxBytes) => {
        if (range.startLine === second.range.startLine) {
          const gate = new Promise<void>((resolve) => {
            releaseSecond = resolve
          })
          return gate.then(() => originalReadWindow(sessionId, range, fromLine, maxLines, maxBytes))
        }
        if (range.startLine === third.range.startLine) {
          const gate = new Promise<void>((resolve) => {
            releaseThird = resolve
          })
          return gate.then(() => originalReadWindow(sessionId, range, fromLine, maxLines, maxBytes))
        }
        return originalReadWindow(sessionId, range, fromLine, maxLines, maxBytes)
      })

    try {
      // Switching to chapter 2 updates toolbar selection immediately while keeping chapter 1 content atomic until ready.
      store.selectNode(second.id)
      expect(store.selectedNodeId).toBe(second.id)
      expect(store.previewNode?.id).toBe(first.id)
      expect(store.previewLines).toEqual(firstLinesSnapshot)
      expect(store.previewLoading).toBe(true)

      // Duplicate click on the same in-flight chapter does not issue a second IPC.
      store.selectNode(second.id)
      expect(readSpy).toHaveBeenCalledTimes(1)

      releaseSecond!()
      await flushPromises()
      expect(store.previewLoading).toBe(false)
      expect(store.previewNode?.id).toBe(second.id)

      // Re-clicking the already displayed chapter performs zero IPC.
      store.selectNode(second.id)
      expect(readSpy).toHaveBeenCalledTimes(1)
      expect(store.previewLoading).toBe(false)

      // Returning to chapter 1 hits the bounded session cache synchronously (zero IPC, zero loading state).
      store.selectNode(first.id)
      expect(readSpy).toHaveBeenCalledTimes(1)
      expect(store.previewLoading).toBe(false)
      expect(store.previewNode?.id).toBe(first.id)
      expect(store.previewLines).toEqual(firstLinesSnapshot)

      // Starting slow chapter 3 then immediately switching back to cached chapter 1 supersedes chapter 3.
      store.selectNode(third.id)
      expect(readSpy).toHaveBeenCalledTimes(2)
      store.selectNode(first.id)
      expect(store.previewLoading).toBe(false)
      expect(store.previewNode?.id).toBe(first.id)

      releaseThird!()
      await flushPromises()
      expect(store.previewNode?.id).toBe(first.id)

      // Switching encoding forces cache invalidation and fetches freshly.
      await store.setEncoding('UTF-8')
      await flushPromises()
      expect(readSpy).toHaveBeenCalledTimes(3)
    } finally {
      readSpy.mockRestore()
    }
  })

  it('skips backend recognize and plan calls while manual recognition or filter drafts are incomplete', async () => {
    const store = useWorkbenchStore()
    const noticeStore = useNoticeStore()
    noticeStore.dismiss()
    await store.openFile('/Users/demo/Books/三国演义_节选.txt')

    const recognizeSpy = vi.spyOn(workbenchApi, 'recognize')
    const planSpy = vi.spyOn(workbenchApi, 'previewPlan')
    try {
      // Incomplete manual recognition (no rule or empty custom pattern) blocks execution without error toast.
      store.recipe.recognition = { mode: 'manual', rules: undefined, custom: null }
      await store.recomputeRecognition()
      await store.recomputePlan()
      expect(recognizeSpy).not.toHaveBeenCalled()
      expect(planSpy).not.toHaveBeenCalled()
      expect(store.blockingReasonKey).toBe('workbench.blocking.manualRecognitionEmpty')
      expect(noticeStore.notices).toHaveLength(0)

      // Valid manual recognition rule calls recognize and updates plan cleanly.
      store.recipe.recognition = { mode: 'manual', rules: ['builtin:cn-chapter'], custom: null }
      await store.recomputeRecognition()
      expect(recognizeSpy).toHaveBeenCalledTimes(1)
      expect(planSpy).toHaveBeenCalledTimes(1)
      expect(store.blockingReasonKey).toBeNull()
      expect(noticeStore.notices).toHaveLength(0)

      // Empty filter keyword blocks execution via blockingReasonKey instead of failing previewPlan.
      store.recipe.filter = {
        operator: 'AND',
        conditions: [{ match: 'contains', scope: 'title', keyword: '' }],
      }
      await store.recomputePlan()
      expect(planSpy).toHaveBeenCalledTimes(1)
      expect(store.blockingReasonKey).toBe('workbench.blocking.emptyFilterKeyword')
      expect(noticeStore.notices).toHaveLength(0)

      // Backend preview mock still enforces manual recognition contract if called directly.
      await expect(workbenchApi.recognize(store.snapshot!.id, { mode: 'manual' })).rejects.toThrow()
    } finally {
      recognizeSpy.mockRestore()
      planSpy.mockRestore()
    }
  })

  it('keeps clean previews non-blocking and preserves previous plan atomically across recognition recomputes', async () => {
    const store = useWorkbenchStore()
    await store.openFile('/Users/demo/Books/三国演义_节选.txt')
    const initialPlan = store.snapshot!.plan
    expect(initialPlan?.files.length).toBeGreaterThan(0)

    const origPreviewClean = workbenchApi.previewClean.bind(workbenchApi)
    let releaseClean: (() => void) | null = null
    const cleanSpy = vi.spyOn(workbenchApi, 'previewClean').mockImplementation((id, spec, full) => {
      const gate = new Promise<void>((resolve) => {
        releaseClean = resolve
      })
      return gate.then(() => origPreviewClean(id, spec, full))
    })

    const origRecognize = workbenchApi.recognize.bind(workbenchApi)
    let releaseRec: (() => void) | null = null
    let releasePlan: (() => void) | null = null
    const recognizeSpy = vi.spyOn(workbenchApi, 'recognize').mockImplementation((id, spec) => {
      const gate = new Promise<void>((resolve) => {
        releaseRec = resolve
      })
      return gate.then(async () => {
        const snap = await origRecognize(id, spec)
        // Simulate Go backend clearing planPreview on Recognize before recomputePlan runs.
        return { ...snap, plan: null }
      })
    })
    const origPreviewPlan = workbenchApi.previewPlan.bind(workbenchApi)
    const planSpy = vi.spyOn(workbenchApi, 'previewPlan').mockImplementation((id, recipe) => {
      if (releaseRec) {
        const gate = new Promise<void>((resolve) => {
          releasePlan = resolve
        })
        return gate.then(() => origPreviewPlan(id, recipe))
      }
      return origPreviewPlan(id, recipe)
    })

    try {
      // Clean preview runs in background without flipping isBusy or dimming execute button.
      const cleanPromise = store.previewClean(false)
      expect(store.isBusy).toBe(false)
      expect(store.canExecute).toBe(true)
      expect(store.isReadyToExecute).toBe(true)
      releaseClean!()
      await cleanPromise

      // Recognition recompute guards logical execute while keeping previous plan visible and ready state stable.
      const recPromise = store.recomputeRecognition()
      expect(store.isBusy).toBe(true)
      expect(store.canExecute).toBe(false)
      expect(store.isReadyToExecute).toBe(true)

      releaseRec!()
      await flushPromises()
      expect(store.snapshot?.plan).toEqual(initialPlan)

      releasePlan!()
      await recPromise
      expect(store.isBusy).toBe(false)
      expect(store.canExecute).toBe(true)
      expect(store.isReadyToExecute).toBe(true)
    } finally {
      cleanSpy.mockRestore()
      recognizeSpy.mockRestore()
      planSpy.mockRestore()
    }
  })
})
