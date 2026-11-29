import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vite-plus/test'
import { resetPreviewWorkbench } from '@/api/preview/workbench'
import WorkbenchLayout from '@/layouts/WorkbenchLayout.vue'
import { router } from '@/router'
import { useSystemStore } from '@/stores/useSystemStore'
import { useTasksStore } from '@/stores/useTasksStore'
import { useWorkbenchStore } from '@/stores/useWorkbenchStore'

describe('Workbench hub, topbar tabs, and session workflow', () => {
  it('supports book-card hub search/edit/add-dialog/remove/clear, integrated topbar tab switching preserving open session, and execution', async () => {
    resetPreviewWorkbench()
    const systemStore = useSystemStore()
    const workbenchStore = useWorkbenchStore()
    await workbenchStore.closeSession()
    await router.push({ name: 'workbench' })
    await router.isReady()

    const wrapper = mount(WorkbenchLayout, { attachTo: document.body })
    await flushPromises()

    expect(wrapper.find('[data-testid="workbench-dropzone"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="workbench-recent-grid"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="hub-drop-card"]').exists()).toBe(false)
    expect(
      wrapper
        .find('[data-testid="desktop-chrome-actions"] [data-testid="workbench-add-book-btn"]')
        .exists(),
    ).toBe(true)
    expect(wrapper.find('[data-testid="workbench-chrome-tabs"]').exists()).toBe(false)

    const recentBtn = wrapper.find('[data-testid="recent-file-三国演义_节选"]')
    expect(recentBtn.exists()).toBe(true)
    expect(recentBtn.attributes('title')).toContain('/Users/demo/Books/三国演义_节选.txt')
    expect(recentBtn.text()).toContain('罗贯中')
    expect(recentBtn.text()).toContain('历史')
    expect(recentBtn.text()).toContain('6')
    expect(recentBtn.text()).toContain('5.3')
    expect(recentBtn.text()).not.toContain('GB18030')
    expect(recentBtn.text()).not.toContain('/Users/demo/Books')

    // TopBar search matches author, genre, and title; renders empty-filter state when unmatched.
    const searchInput = wrapper.find('[data-testid="workbench-recent-search"]')
    await searchInput.setValue('Jane Austen')
    await flushPromises()
    expect(wrapper.find('[data-testid="recent-file-Pride_and_Prejudice"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="recent-file-三国演义_节选"]').exists()).toBe(false)
    await searchInput.setValue('__nonexistent__')
    await flushPromises()
    expect(wrapper.find('[data-testid="workbench-recent-empty-filter"]').exists()).toBe(true)
    await searchInput.setValue('')
    await flushPromises()

    // Edit book metadata via BookEditDialog without opening the session.
    await wrapper.find('[data-testid="recent-edit-三国演义_节选"]').trigger('click')
    await flushPromises()
    const editNameInput = document.body.querySelector<HTMLInputElement>(
      '[data-testid="edit-book-name"]',
    )
    expect(editNameInput).not.toBeNull()
    editNameInput!.value = '三国演义精校本'
    editNameInput!.dispatchEvent(new Event('input', { bubbles: true }))
    const editAuthorInput = document.body.querySelector<HTMLInputElement>(
      '[data-testid="edit-book-author"]',
    )
    editAuthorInput!.value = '罗贯中（明）'
    editAuthorInput!.dispatchEvent(new Event('input', { bubbles: true }))
    await flushPromises()
    document.body.querySelector<HTMLButtonElement>('[data-testid="edit-book-save-btn"]')!.click()
    await flushPromises()
    expect(wrapper.find('[data-testid="recent-file-三国演义精校本"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="recent-file-三国演义精校本"]').text()).toContain(
      '罗贯中（明）',
    )

    // Add Book dialog picks a file, auto-cleans title & extracts author, and adds to hub WITHOUT forcing navigation.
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
    expect(
      document.body.querySelector<HTMLInputElement>('[data-testid="add-book-author"]')?.value,
    ).toBe('林晚舟')
    const confirmBtn = document.body.querySelector<HTMLButtonElement>(
      '[data-testid="add-book-confirm-btn"]',
    )!
    expect(confirmBtn.textContent?.trim()).toBe('确认')
    confirmBtn.click()
    await flushPromises()
    expect(router.currentRoute.value.name).toBe('workbench')
    expect(workbenchStore.snapshot).toBeNull()
    expect(wrapper.find('[data-testid="recent-file-星港图书管理员"]').text()).toContain('林晚舟')

    // Remove a single recent entry without opening it.
    await wrapper.find('[data-testid="recent-remove-Pride_and_Prejudice"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="recent-file-Pride_and_Prejudice"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="workbench-recent-grid"]').exists()).toBe(true)

    // Click book card -> navigates to /workbench/session with integrated TopBar Tabs showing edited name.
    await wrapper.find('[data-testid="recent-file-三国演义精校本"]').trigger('click')
    await vi.waitFor(() => expect(router.currentRoute.value.name).toBe('workbench-session'))
    await flushPromises()
    expect(wrapper.find('[data-testid="workbench-tab-session"]').text()).toContain('三国演义精校本')
    expect(wrapper.find('[data-testid="workbench-chrome-tabs"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="workbench-file-bar"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="workbench-outline-tree"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="outline-summary-bar"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="workbench-source-preview"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="workbench-step-panel"]').isVisible()).toBe(true)
    expect(wrapper.find('[data-testid="workbench-output-preview"]').exists()).toBe(true)

    // Switch back to All Books hub via TopBar Tab WITHOUT losing the open session.
    await wrapper.find('[data-testid="workbench-tab-hub"]').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.name).toBe('workbench')
    expect(workbenchStore.snapshot).not.toBeNull()
    expect(wrapper.find('[data-testid="recent-active-badge"]').exists()).toBe(true)

    // ArrowRight on TopBar tablist switches back to the active book session.
    await wrapper
      .find('[data-testid="workbench-chrome-tabs"]')
      .trigger('keydown', { key: 'ArrowRight' })
    await flushPromises()
    expect(router.currentRoute.value.name).toBe('workbench-session')

    // Collapse and restore right step panel via the seam edge toggle (kept out of FileBar).
    expect(
      wrapper
        .find('[data-testid="workbench-file-bar"] [data-testid="workbench-toggle-step-panel"]')
        .exists(),
    ).toBe(false)
    const seamToggle = wrapper.find('[data-testid="workbench-toggle-step-panel"]')
    expect(seamToggle.attributes('aria-expanded')).toBe('true')
    await seamToggle.trigger('click')
    await flushPromises()
    expect(workbenchStore.stepPanelCollapsed).toBe(true)
    expect(seamToggle.attributes('aria-expanded')).toBe('false')
    expect(wrapper.find('[data-testid="workbench-step-panel"]').isVisible()).toBe(false)
    await seamToggle.trigger('click')
    await flushPromises()
    expect(workbenchStore.stepPanelCollapsed).toBe(false)
    expect(seamToggle.attributes('aria-expanded')).toBe('true')
    expect(wrapper.find('[data-testid="workbench-step-panel"]').isVisible()).toBe(true)

    // Toggle batch select mode in outline and verify batch action bar renders.
    await wrapper.find('[data-testid="outline-batch-select-toggle"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="outline-batch-bar"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="outline-merge-selected-btn"]').exists()).toBe(true)
    await wrapper.find('[data-testid="outline-batch-select-toggle"]').trigger('click')
    await flushPromises()

    // Expand planned file list and preview an output file in the center pane.
    await wrapper.find('[data-testid="output-expand-files"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="output-planned-file-list"]').exists()).toBe(true)
    await wrapper.find('[data-testid="output-preview-btn-1"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="output-file-preview"]').exists()).toBe(true)
    await wrapper.find('[data-testid="preview-mode-source"]').trigger('click')
    await flushPromises()

    // Toggle diagnostics panel and attach suspicious nodes.
    await wrapper.find('[data-testid="workbench-diagnostics-toggle"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="workbench-diagnostics-panel"]').exists()).toBe(true)
    await wrapper.find('[data-testid="diagnostics-attach-all-suspicious"]').trigger('click')
    await flushPromises()

    // Execute queues task.
    const tasksStore = useTasksStore()
    await wrapper.find('[data-testid="workbench-execute-btn"]').trigger('click')
    await flushPromises()
    expect(tasksStore.tasks.length).toBe(1)

    // Navigate away to Tasks -> sidebar shows active workbench dot; clicking Workbench resumes open session.
    await wrapper.find('[data-testid="nav-tasks"]').trigger('click')
    await vi.waitFor(() => expect(router.currentRoute.value.name).toBe('tasks'))
    await flushPromises()
    expect(wrapper.find('[data-testid="nav-workbench-active-dot"]').exists()).toBe(true)

    await wrapper.find('[data-testid="nav-workbench"]').trigger('click')
    await vi.waitFor(() => expect(router.currentRoute.value.name).toBe('workbench-session'))
    await flushPromises()
    await wrapper.find('[data-testid="workbench-close-file"]').trigger('click')
    await flushPromises()
    expect(router.currentRoute.value.name).toBe('workbench')
    expect(wrapper.find('[data-testid="workbench-chrome-tabs"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="workbench-recent-grid"]').exists()).toBe(true)

    await wrapper.find('[data-testid="workbench-recent-search"]').setValue('三国')
    await flushPromises()
    await wrapper.find('[data-testid="recent-clear-btn"]').trigger('click')
    await flushPromises()
    expect(wrapper.find('[data-testid="workbench-recent-search"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="workbench-recent-grid"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="workbench-hub-empty"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="hub-guide-single"]').exists()).toBe(false)
    wrapper.unmount()
  })
})
