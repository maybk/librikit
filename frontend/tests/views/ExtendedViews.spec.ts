import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vite-plus/test'
import { presetApi } from '@/api/presets'
import { router } from '@/router'
import { useBatchStore } from '@/stores/useBatchStore'
import { useMergeStore } from '@/stores/useMergeStore'
import { usePresetsStore } from '@/stores/usePresetsStore'
import { useTasksStore } from '@/stores/useTasksStore'
import { useWorkbenchStore } from '@/stores/useWorkbenchStore'
import BatchView from '@/views/BatchView.vue'
import MergeView from '@/views/MergeView.vue'
import PresetsView from '@/views/PresetsView.vue'
import TasksView from '@/views/TasksView.vue'

describe('Merge, Batch, Tasks, and Presets views', () => {
  it('merges scanned files and opens a merge session in Workbench', async () => {
    const mergeStore = useMergeStore()
    const workbenchStore = useWorkbenchStore()

    // Empty state renders a single set of add buttons inside EmptyState (no duplicated toolbar CTA).
    const emptyWrapper = mount(MergeView)
    await flushPromises()
    expect(emptyWrapper.findAll('[data-testid="merge-add-files-btn"]')).toHaveLength(1)
    emptyWrapper.unmount()

    await mergeStore.addPaths(['/books/10.txt', '/books/2.txt'])

    const wrapper = mount(MergeView)
    await flushPromises()
    expect(wrapper.find('[data-testid="merge-input-list"]').exists()).toBe(true)
    expect(wrapper.findAll('[data-testid="merge-add-files-btn"]')).toHaveLength(1)

    await wrapper.find('[data-testid="merge-natural-sort-btn"]').trigger('click')
    expect(mergeStore.files[0]?.name).toBe('2.txt')

    // Keyboard reorder via unified DragHandle updates merge order immediately while preserving keyed DOM identity.
    const mergeHandles = wrapper.findAll('[data-testid="merge-drag-handle"]')
    expect(mergeHandles).toHaveLength(2)
    await mergeHandles[0]!.trigger('keydown', { key: 'ArrowDown' })
    expect(mergeStore.files.map((f) => f.name)).toEqual(['10.txt', '2.txt'])
    // Keyed DOM element for 2.txt moved to index 1, so triggering ArrowUp on the same handle moves it back to index 0.
    await mergeHandles[0]!.trigger('keydown', { key: 'ArrowUp' })
    expect(mergeStore.files.map((f) => f.name)).toEqual(['2.txt', '10.txt'])

    // Per-file encoding override, heading sample preview, and quick file preview.
    await mergeStore.setFileEncoding('/books/2.txt', 'GB18030')
    expect(mergeStore.files[0]?.encoding.charset).toBe('GB18030')
    mergeStore.headingMode = 'chapter'
    await flushPromises()
    expect(wrapper.find('[data-testid="merge-heading-sample"]').exists()).toBe(true)

    await wrapper.find('[data-testid="merge-preview-file-btn-0"]').trigger('click')
    await flushPromises()
    expect(mergeStore.filePreview?.name).toBe('2.txt')
    mergeStore.closeFilePreview()

    await wrapper.find('[data-testid="merge-preview-btn"]').trigger('click')
    await flushPromises()
    expect(workbenchStore.activeBook?.source.isMerged).toBe(true)
    await vi.waitFor(() => expect(router.currentRoute.value.name).toBe('workbench-book'))
  })

  it('submits batch tasks and filters them on TasksView', async () => {
    const presetsStore = usePresetsStore()
    await presetsStore.loadAll()

    const batchStore = useBatchStore()
    const emptyBatch = mount(BatchView)
    await flushPromises()
    expect(emptyBatch.findAll('[data-testid="batch-add-files-btn"]')).toHaveLength(1)
    emptyBatch.unmount()

    await batchStore.addPaths(['/books/a.txt', '/books/b.txt'])

    const batchWrapper = mount(BatchView)
    await flushPromises()
    await batchWrapper.find('[data-testid="batch-start-btn"]').trigger('click')
    await flushPromises()

    const tasksStore = useTasksStore()
    expect(tasksStore.tasks.length).toBe(2)

    await router.push({ name: 'tasks', query: { batch: tasksStore.tasks[0]?.batchId } })
    const widthSpy = vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(640)
    const heightSpy = vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(400)
    const tasksWrapper = mount(TasksView, { attachTo: document.body })
    try {
      await flushPromises()
      expect(tasksWrapper.find('[data-testid="tasks-list"]').exists()).toBe(true)

      // 点击首行按需拉取任务详情，验证摘要格式与输出文件列表均正确渲染。
      const firstId = tasksStore.tasks[0]!.id
      await tasksWrapper.find(`[data-testid="task-row-${firstId}"]`).trigger('click')
      await flushPromises()
      expect(tasksWrapper.find('[data-testid="task-detail-sheet"]').exists()).toBe(true)
      const detailText = tasksWrapper.find('[data-testid="task-detail-sheet"]').text()
      expect(detailText).toContain(tasksStore.tasks[0]!.name)
      expect(detailText).toContain('不切分')
      expect(detailText).not.toContain('per_chapter')
      expect(detailText).not.toContain('none')

      // 详情文件不可用时保留摘要与输出目录入口并展示降级提示。
      const { taskApi } = await import('@/api/tasks')
      const failSpy = vi
        .spyOn(taskApi, 'get')
        .mockRejectedValueOnce(new Error(JSON.stringify({ code: 'task.storage' })))
      const secondId = tasksStore.tasks[1]!.id
      await tasksWrapper.find(`[data-testid="task-row-${secondId}"]`).trigger('click')
      await flushPromises()
      expect(tasksWrapper.find('[data-testid="task-detail-files-error"]').exists()).toBe(true)
      expect(tasksWrapper.find('[data-testid="task-detail-sheet"]').text()).toContain('txt')
      failSpy.mockRestore()

      await tasksWrapper.find('[data-testid="tasks-clear-finished-btn"]').trigger('click')
      await flushPromises()
      expect(tasksStore.tasks.length).toBe(0)
    } finally {
      tasksWrapper.unmount()
      widthSpy.mockRestore()
      heightSpy.mockRestore()
    }
  })

  it('renders PresetsView tabs, reorders via keyboard handle without losing active item, and duplicates a builtin rule', async () => {
    await router.push({ name: 'presets', params: { tab: 'rules' } })
    const wrapper = mount(PresetsView)
    await flushPromises()

    const presetsStore = usePresetsStore()
    expect(wrapper.find('[data-testid="preset-list"]').exists()).toBe(true)

    const initialFirstId = presetsStore.rules[0]!.id
    const initialSecondId = presetsStore.rules[1]!.id
    const handles = wrapper.findAll('[data-testid="preset-drag-handle"]')
    expect(handles.length).toBeGreaterThanOrEqual(2)

    // 首次未显式点击行时，键盘调序应钉住当前展示项，不让右侧编辑器跳变。
    await handles[0]!.trigger('keydown', { key: 'ArrowDown' })
    await flushPromises()
    expect(presetsStore.rules[0]?.id).toBe(initialSecondId)
    expect(presetsStore.rules[1]?.id).toBe(initialFirstId)
    expect(
      wrapper.find(`[data-testid="preset-item-${initialFirstId}"]`).attributes('data-selected'),
    ).toBe('true')

    const before = presetsStore.rules.length
    await wrapper.find('[data-testid="preset-duplicate-btn"]').trigger('click')
    await flushPromises()
    expect(presetsStore.rules.length).toBe(before + 1)
    const duplicated = presetsStore.rules.find((item) => !item.builtin)
    expect(duplicated?.name).toContain('副本')
    expect(duplicated?.name).not.toContain('(Copy)')
    expect(duplicated?.name).not.toContain('cn-chapter')

    wrapper.unmount()
  })

  it('shows inline reason when BatchView custom output path is empty and clears it once filled', async () => {
    const presetsStore = usePresetsStore()
    await presetsStore.loadAll()
    const batchStore = useBatchStore()
    batchStore.clear()
    await batchStore.addPaths(['/books/a.txt'])
    batchStore.useCustomOutput = true
    batchStore.outputMode = 'custom'
    batchStore.outputPath = ''

    const wrapper = mount(BatchView)
    await flushPromises()
    try {
      expect(wrapper.find('[data-testid="batch-custom-output-hint"]').exists()).toBe(true)
      expect(
        wrapper.get<HTMLButtonElement>('[data-testid="batch-start-btn"]').element.disabled,
      ).toBe(true)

      batchStore.outputPath = '/exports/custom'
      await flushPromises()
      expect(wrapper.find('[data-testid="batch-custom-output-hint"]').exists()).toBe(false)
      expect(
        wrapper.get<HTMLButtonElement>('[data-testid="batch-start-btn"]').element.disabled,
      ).toBe(false)
    } finally {
      wrapper.unmount()
      batchStore.useCustomOutput = false
      batchStore.outputPath = ''
      batchStore.clear()
    }
  })

  it('locks PresetsView delete and restore confirm dialogs during async work and keeps delete open on failure', async () => {
    await router.push({ name: 'presets', params: { tab: 'rules' } })
    const presetsStore = usePresetsStore()
    await presetsStore.loadAll()
    const created = await presetsStore.duplicateItem(presetsStore.rules[0]!.id)
    expect(created).not.toBeNull()

    const wrapper = mount(PresetsView, { attachTo: document.body })
    await flushPromises()

    let resolveDelete!: () => void
    let rejectDelete!: (err: Error) => void
    const deleteSpy = vi
      .spyOn(presetApi, 'delete')
      .mockImplementationOnce(
        () =>
          new Promise<void>((_, reject) => {
            rejectDelete = reject
          }),
      )
      .mockImplementationOnce(
        () =>
          new Promise<void>((resolve) => {
            resolveDelete = resolve
          }),
      )

    let resolveRestore!: () => void
    const restoreSpy = vi.spyOn(presetApi, 'restoreDefaults').mockImplementationOnce(
      () =>
        new Promise<void>((resolve) => {
          resolveRestore = resolve
        }),
    )

    try {
      const deleteRowBtn = wrapper.get(
        `[data-testid="preset-item-${created!.id}"] [data-testid="preset-delete-btn"]`,
      )
      await deleteRowBtn.trigger('click')
      await flushPromises()

      const deleteConfirmBtn = document.body.querySelector<HTMLButtonElement>(
        '[data-testid="presets-delete-confirm"]',
      )!
      expect(deleteConfirmBtn.textContent?.trim()).toBe('删除预设')
      deleteConfirmBtn.click()
      await wrapper.vm.$nextTick()
      expect(deleteConfirmBtn.disabled).toBe(true)

      // Deletion failure keeps confirmation dialog open so user keeps context.
      rejectDelete(new Error('in use'))
      await flushPromises()
      expect(document.body.querySelector('[data-testid="presets-delete-confirm"]')).not.toBeNull()
      expect(deleteConfirmBtn.disabled).toBe(false)

      // Retry succeeds and closes dialog.
      deleteConfirmBtn.click()
      await wrapper.vm.$nextTick()
      resolveDelete()
      await flushPromises()
      expect(document.body.querySelector('[data-testid="presets-delete-confirm"]')).toBeNull()

      // Restore defaults confirmation locks while in flight and closes on success.
      await wrapper.get('[data-testid="presets-restore-btn"]').trigger('click')
      await flushPromises()
      const restoreConfirmBtn = document.body.querySelector<HTMLButtonElement>(
        '[data-testid="presets-restore-confirm"]',
      )!
      restoreConfirmBtn.click()
      await wrapper.vm.$nextTick()
      expect(restoreConfirmBtn.disabled).toBe(true)

      resolveRestore()
      await flushPromises()
      expect(document.body.querySelector('[data-testid="presets-restore-confirm"]')).toBeNull()

      // ImportPreviewDialog invalidates stale preview entries if raw JSON is edited after parsing.
      await wrapper.get('[data-testid="presets-import-btn"]').trigger('click')
      await flushPromises()
      const textarea = document.body.querySelector<HTMLTextAreaElement>(
        '[data-testid="preset-import-textarea"]',
      )!
      const sampleJson = JSON.stringify({
        schema: 'librikit/preset',
        version: 1,
        kind: 'rule',
        id: 'custom:test-import',
        name: 'Test Import Rule',
        enabled: true,
        pattern: '^Chapter \\d+',
      })
      textarea.value = sampleJson
      textarea.dispatchEvent(new Event('input', { bubbles: true }))
      await wrapper.vm.$nextTick()

      document.body
        .querySelector<HTMLButtonElement>('[data-testid="preset-import-parse-btn"]')!
        .click()
      await flushPromises()
      const importConfirmBtn = document.body.querySelector<HTMLButtonElement>(
        '[data-testid="preset-import-confirm-btn"]',
      )!
      expect(importConfirmBtn.disabled).toBe(false)

      // Editing JSON after preview clears stale preview and disables confirm until re-parsed.
      textarea.value = `${sampleJson} `
      textarea.dispatchEvent(new Event('input', { bubbles: true }))
      await wrapper.vm.$nextTick()
      expect(importConfirmBtn.disabled).toBe(true)
      expect(document.body.querySelector('[data-testid="preset-import-preview-list"]')).toBeNull()

      // ImportPreviewDialog resolves built-in nameKey and renders backend-localized warning text.
      const previewSpy = vi.spyOn(presetApi, 'previewImport').mockResolvedValueOnce([
        {
          item: {
            schema: 'librikit/preset',
            version: 1,
            kind: 'rule',
            id: 'builtin:cn-chapter',
            nameKey: 'rules.builtin.cnChapter',
            enabled: false,
          },
          status: 'new',
          sourceKind: 'legado',
          warning: '示例标题未匹配当前规则，已默认禁用。',
        },
      ])
      textarea.value = '[{"name":"","rule":"^第.+章"}]'
      textarea.dispatchEvent(new Event('input', { bubbles: true }))
      await wrapper.vm.$nextTick()
      document.body
        .querySelector<HTMLButtonElement>('[data-testid="preset-import-parse-btn"]')!
        .click()
      await flushPromises()
      const previewListText =
        document.body.querySelector('[data-testid="preset-import-preview-list"]')?.textContent ?? ''
      expect(previewListText).toContain('中文章节（第X章）')
      expect(previewListText).toContain('示例标题未匹配当前规则')
      expect(previewListText).not.toContain('builtin:cn-chapter')
      previewSpy.mockRestore()
    } finally {
      deleteSpy.mockRestore()
      restoreSpy.mockRestore()
      wrapper.unmount()
      document.body.innerHTML = ''
    }
  })
})
