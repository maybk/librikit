import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it } from 'vite-plus/test'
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
    expect(router.currentRoute.value.name).toBe('workbench-book')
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
    const tasksWrapper = mount(TasksView)
    await flushPromises()
    expect(tasksWrapper.find('[data-testid="tasks-list"]').exists()).toBe(true)

    await tasksWrapper.find('[data-testid="tasks-clear-finished-btn"]').trigger('click')
    await flushPromises()
    expect(tasksStore.tasks.length).toBe(0)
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
  })
})
