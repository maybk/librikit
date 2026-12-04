import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vite-plus/test'
import { resetPreviewWorkbench } from '@/api/preview/workbench'
import { workbenchApi } from '@/api/workbench'
import WorkbenchLayout from '@/layouts/WorkbenchLayout.vue'
import { router } from '@/router'
import { useSystemStore } from '@/stores/useSystemStore'
import { useTasksStore } from '@/stores/useTasksStore'
import { useWorkbenchStore } from '@/stores/useWorkbenchStore'
import type { ReRecognizeImpact } from '@/types/workbench'

describe('Workbench managed library hub, outline delete, editor, and workflow', () => {
  it('supports hub search/edit/add/drop/confirm-delete, outline right-click delete across modes, 3-mode editor, clean apply, and export', async () => {
    vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(320)
    vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(500)
    resetPreviewWorkbench()
    const systemStore = useSystemStore()
    const workbenchStore = useWorkbenchStore()
    await workbenchStore.closeBook()
    await router.push({ name: 'workbench' })
    await router.isReady()

    const wrapper = mount(WorkbenchLayout, { attachTo: document.body })
    await flushPromises()

    expect(wrapper.find('[data-testid="workbench-dropzone"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="workbench-books-grid"]').exists()).toBe(true)
    // Dangerous "clear all" button is removed in managed library mode.
    expect(wrapper.find('[data-testid="recent-clear-btn"]').exists()).toBe(false)
    expect(
      wrapper
        .find('[data-testid="desktop-chrome-actions"] [data-testid="workbench-add-book-btn"]')
        .exists(),
    ).toBe(true)
    expect(wrapper.find('[data-testid="workbench-chrome-tabs"]').exists()).toBe(false)

    const bookBtn = wrapper.find('[data-testid="book-card-三国演义_节选"]')
    expect(bookBtn.exists()).toBe(true)
    expect(bookBtn.attributes('title')).toContain('/Users/demo/Books/三国演义_节选.txt')
    expect(bookBtn.text()).toContain('罗贯中')
    expect(bookBtn.text()).toContain('历史')

    // Search filters by author, genre, and title.
    const searchInput = wrapper.find('[data-testid="workbench-book-search"]')
    await searchInput.setValue('Jane Austen')
    await flushPromises()
    expect(wrapper.find('[data-testid="book-card-Pride_and_Prejudice"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="book-card-三国演义_节选"]').exists()).toBe(false)
    await searchInput.setValue('__nonexistent__')
    await flushPromises()
    expect(wrapper.find('[data-testid="workbench-books-empty-filter"]').exists()).toBe(true)
    await searchInput.setValue('')
    await flushPromises()

    // Edit book metadata via BookEditDialog without opening the book.
    await wrapper.find('[data-testid="book-edit-三国演义_节选"]').trigger('click')
    await flushPromises()
    const editNameInput = document.body.querySelector<HTMLInputElement>(
      '[data-testid="edit-book-name"]',
    )!
    editNameInput.value = '三国演义精校本'
    editNameInput.dispatchEvent(new Event('input', { bubbles: true }))
    await flushPromises()
    document.body.querySelector<HTMLButtonElement>('[data-testid="edit-book-save-btn"]')!.click()
    await flushPromises()
    expect(wrapper.find('[data-testid="book-card-三国演义精校本"]').exists()).toBe(true)

    // Add Book dialog imports into managed library and stays on Hub.
    vi.spyOn(systemStore, 'pickFiles').mockResolvedValueOnce([
      '/Users/demo/Books/星港图书管理员 作者：林晚舟（精校版）.txt',
    ])
    await wrapper.find('[data-testid="workbench-add-book-btn"]').trigger('click')
    await flushPromises()
    document.body.querySelector<HTMLButtonElement>('[data-testid="add-book-pick-file"]')!.click()
    await vi.waitFor(() => {
      const nameEl = document.body.querySelector<HTMLInputElement>('[data-testid="add-book-name"]')
      expect(nameEl?.value).toBe('星港图书管理员')
    })
    document.body.querySelector<HTMLButtonElement>('[data-testid="add-book-confirm-btn"]')!.click()
    await flushPromises()
    expect(router.currentRoute.value.name).toBe('workbench')
    expect(workbenchStore.activeBook).toBeNull()
    expect(wrapper.find('[data-testid="book-card-星港图书管理员"]').text()).toContain('林晚舟')

    // Deleting a book requires destructive ConfirmDialog confirmation.
    await wrapper.find('[data-testid="book-delete-Pride_and_Prejudice"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="book-card-Pride_and_Prejudice"]').exists()).toBe(true)
    const confirmDeleteBtn = document.body.querySelector<HTMLButtonElement>(
      '[data-testid="book-delete-confirm-btn"]',
    )!
    expect(confirmDeleteBtn).not.toBeNull()
    confirmDeleteBtn.click()
    await flushPromises()
    expect(wrapper.find('[data-testid="book-card-Pride_and_Prejudice"]').exists()).toBe(false)

    // Open managed book -> navigates to /workbench/book/:bookId with integrated TopBar Tabs.
    await wrapper.find('[data-testid="book-card-三国演义精校本"]').trigger('click')
    await vi.waitFor(() => expect(router.currentRoute.value.name).toBe('workbench-book'))
    await flushPromises()
    expect(wrapper.find('[data-testid="workbench-tab-session"]').text()).toContain('三国演义精校本')
    expect(wrapper.find('[data-testid="workbench-reset-book-btn"]').exists()).toBe(false)
    // 常规高置信度编码不在 FileBar 常驻展示，编码切换下沉至右侧识别步骤面板。
    expect(
      wrapper
        .find('[data-testid="workbench-file-bar"] [data-testid="encoding-picker-trigger"]')
        .exists(),
    ).toBe(false)
    expect(
      wrapper
        .find('[data-testid="workbench-step-panel"] [data-testid="encoding-picker-trigger"]')
        .exists(),
    ).toBe(true)
    expect(wrapper.find('[data-testid="workbench-outline-tree"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="workbench-source-preview"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="content-mode-reading"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="content-mode-raw"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="content-mode-edit"]').exists()).toBe(true)

    // Switch to Edit mode and edit body, then right-click outline to delete a chapter (works in Edit mode!).
    await wrapper.find('[data-testid="content-mode-edit"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="chapter-editor"]').exists()).toBe(true)

    await wrapper
      .find('[data-testid="outline-row-ch-5"]')
      .trigger('contextmenu', { clientX: 60, clientY: 200 })
    await flushPromises()
    const ctxDelete = document.body.querySelector<HTMLElement>('[data-testid="outline-ctx-delete"]')
    expect(ctxDelete).not.toBeNull()
    ctxDelete!.click()
    await flushPromises()
    expect(workbenchStore.trashedChapters.some((c) => c.id === 'ch-5')).toBe(true)

    // Switch back to Reading mode and verify hub tab preserves open book.
    await wrapper.find('[data-testid="content-mode-reading"]').trigger('click')
    await flushPromises()
    await wrapper.find('[data-testid="workbench-tab-hub"]').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.name).toBe('workbench')
    expect(wrapper.find('[data-testid="book-active-badge"]').exists()).toBe(true)

    // ArrowRight on TopBar tablist switches back to the active book.
    await wrapper
      .find('[data-testid="workbench-chrome-tabs"]')
      .trigger('keydown', { key: 'ArrowRight' })
    await flushPromises()
    expect(router.currentRoute.value.name).toBe('workbench-book')

    // Apply cleaning directly to managed book via CleanStep CTA + confirmation.
    await wrapper.find('[data-testid="step-tab-clean"]').trigger('click')
    await flushPromises()
    const applyCleanBtn = wrapper.find('[data-testid="clean-apply-btn"]')
    expect(applyCleanBtn.exists()).toBe(true)
    await applyCleanBtn.trigger('click')
    await flushPromises()
    document.body
      .querySelector<HTMLButtonElement>('[data-testid="clean-apply-confirm-btn"]')!
      .click()
    await flushPromises()
    expect(workbenchStore.activeBook?.stats.cleanAppliedCount).toBe(1)

    // Execute export queues task.
    const tasksStore = useTasksStore()
    await wrapper.find('[data-testid="workbench-execute-btn"]').trigger('click')
    await flushPromises()
    expect(tasksStore.tasks.length).toBe(1)

    // Reset Book restores book from original copy after explicit confirmation.
    await wrapper.find('[data-testid="workbench-reset-book-btn"]').trigger('click')
    await flushPromises()
    const resetDialog = document.body.querySelector('[role="alertdialog"]')
    expect(resetDialog?.querySelector('h2')?.textContent?.trim()).toBe('恢复原书？')
    document.body
      .querySelector<HTMLButtonElement>('[data-testid="re-recognize-confirm-btn"]')!
      .click()
    await flushPromises()
    expect(workbenchStore.activeBook?.stats.cleanAppliedCount).toBe(0)
    expect(workbenchStore.trashedChapters).toHaveLength(0)
    expect(wrapper.find('[data-testid="workbench-reset-book-btn"]').exists()).toBe(false)

    // Close active book returns to Hub.
    await wrapper.find('[data-testid="workbench-close-file"]').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.name).toBe('workbench')
    expect(wrapper.find('[data-testid="workbench-chrome-tabs"]').exists()).toBe(false)

    wrapper.unmount()
    vi.restoreAllMocks()
  })

  it('locks CleanApplyCard during async applyClean and prevents duplicate impact inspection on rapid reset clicks', async () => {
    vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(320)
    vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(500)
    resetPreviewWorkbench()
    const workbenchStore = useWorkbenchStore()
    await workbenchStore.closeBook()
    await workbenchStore.loadMetadata()
    const targetBookId = workbenchStore.books[0]!.id
    await router.push({ name: 'workbench-book', params: { bookId: targetBookId } })
    await router.isReady()

    const wrapper = mount(WorkbenchLayout, { attachTo: document.body })
    await flushPromises()

    let rejectApply!: (err: Error) => void
    const applySpy = vi.spyOn(workbenchApi, 'applyClean').mockImplementationOnce(
      () =>
        new Promise((_, reject) => {
          rejectApply = reject
        }),
    )

    let resolveInspect!: (val: ReRecognizeImpact) => void
    const inspectSpy = vi.spyOn(workbenchApi, 'inspectReRecognizeImpact').mockImplementationOnce(
      () =>
        new Promise<ReRecognizeImpact>((resolve) => {
          resolveInspect = resolve
        }),
    )

    try {
      // Open Clean step and trigger apply clean confirmation.
      await wrapper.get('[data-testid="step-tab-clean"]').trigger('click')
      await flushPromises()
      await wrapper.get('[data-testid="clean-apply-btn"]').trigger('click')
      await flushPromises()

      const cleanConfirmBtn = document.body.querySelector<HTMLButtonElement>(
        '[data-testid="clean-apply-confirm-btn"]',
      )!
      expect(cleanConfirmBtn.textContent?.trim()).toBe('应用清洗')
      cleanConfirmBtn.click()
      await wrapper.vm.$nextTick()
      expect(cleanConfirmBtn.disabled).toBe(true)

      // Failed apply keeps confirmation dialog open.
      rejectApply(new Error('write failed'))
      await flushPromises()
      expect(document.body.querySelector('[data-testid="clean-apply-confirm-btn"]')).not.toBeNull()
      expect(cleanConfirmBtn.disabled).toBe(false)

      // Retry with real preview implementation closes dialog and marks book as cleaned.
      cleanConfirmBtn.click()
      await flushPromises()
      expect(document.body.querySelector('[data-testid="clean-apply-confirm-btn"]')).toBeNull()
      expect(workbenchStore.activeBook?.stats.cleanAppliedCount).toBe(1)

      // Double clicking Reset Book while inspectReRecognizeImpact is in flight fires only one inspection.
      const resetBtn = wrapper.get('[data-testid="workbench-reset-book-btn"]')
      await resetBtn.trigger('click')
      await resetBtn.trigger('click')
      await wrapper.vm.$nextTick()
      expect(inspectSpy).toHaveBeenCalledTimes(1)

      resolveInspect({
        editedChapters: 0,
        trashedChapters: 0,
        cleanAppliedCount: 1,
        runningTasks: 0,
      })
      await flushPromises()
      expect(document.body.querySelector('[data-testid="re-recognize-confirm-btn"]')).not.toBeNull()
    } finally {
      applySpy.mockRestore()
      inspectSpy.mockRestore()
      wrapper.unmount()
      document.body.innerHTML = ''
      vi.restoreAllMocks()
    }
  })
})
