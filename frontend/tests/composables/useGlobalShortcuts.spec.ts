import { afterEach, describe, expect, it, vi } from 'vite-plus/test'
import { defineComponent } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { resetPreviewWorkbench } from '@/api/preview/workbench'
import { useGlobalShortcuts } from '@/composables/useGlobalShortcuts'
import { router, settingsRouteName } from '@/router'
import { useWorkbenchStore } from '@/stores/useWorkbenchStore'

const SEED_BOOK_ID = '01944000-0000-7000-8000-000000000001'

const ShortcutHost = defineComponent({
  setup() {
    useGlobalShortcuts()
    return () => null
  },
})

describe('useGlobalShortcuts', () => {
  afterEach(() => {
    document.body.innerHTML = ''
    vi.restoreAllMocks()
  })

  it('switches routes on Mod+1..5, opens settings on Mod+,, and exits Settings on Escape', async () => {
    await router.push({ name: 'workbench' })
    const wrapper = mount(ShortcutHost)

    window.dispatchEvent(
      new KeyboardEvent('keydown', { key: '2', ctrlKey: true, cancelable: true }),
    )
    await vi.waitFor(() => expect(router.currentRoute.value.name).toBe('merge'))

    window.dispatchEvent(
      new KeyboardEvent('keydown', { key: ',', ctrlKey: true, cancelable: true }),
    )
    await vi.waitFor(() => expect(router.currentRoute.value.name).toBe('settings-general'))

    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', cancelable: true }))
    await vi.waitFor(() => expect(router.currentRoute.value.name).toBe('merge'))

    wrapper.unmount()
  })

  it('suppresses global shortcuts and Escape return while a modal dialog is open', async () => {
    await router.push({ name: 'workbench' })
    await router.push({ name: settingsRouteName('general') })
    const wrapper = mount(ShortcutHost)

    const modal = document.createElement('div')
    modal.setAttribute('role', 'dialog')
    document.body.appendChild(modal)

    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', cancelable: true }))
    window.dispatchEvent(
      new KeyboardEvent('keydown', { key: '3', ctrlKey: true, cancelable: true }),
    )
    await flushPromises()

    expect(router.currentRoute.value.name).toBe('settings-general')
    wrapper.unmount()
  })

  it('toggles the workbench step panel on Mod+\\ only on workbench-book and keeps Mod+1 resume consistent', async () => {
    resetPreviewWorkbench()
    await router.push({ name: 'workbench' })
    const workbenchStore = useWorkbenchStore()
    await workbenchStore.openBook(SEED_BOOK_ID)
    const wrapper = mount(ShortcutHost)

    // On the Hub route, Mod+\ must be a no-op even when a background book is active.
    expect(workbenchStore.stepPanelCollapsed).toBe(false)
    window.dispatchEvent(
      new KeyboardEvent('keydown', {
        key: '\\',
        code: 'Backslash',
        ctrlKey: true,
        cancelable: true,
      }),
    )
    expect(workbenchStore.stepPanelCollapsed).toBe(false)

    await router.push({ name: 'workbench-book', params: { bookId: SEED_BOOK_ID } })
    window.dispatchEvent(
      new KeyboardEvent('keydown', {
        key: '\\',
        code: 'Backslash',
        ctrlKey: true,
        cancelable: true,
      }),
    )
    expect(workbenchStore.stepPanelCollapsed).toBe(true)

    // CJK IME reports '、' as key while physical code remains 'Backslash'.
    window.dispatchEvent(
      new KeyboardEvent('keydown', {
        key: '、',
        code: 'Backslash',
        metaKey: true,
        cancelable: true,
      }),
    )
    expect(workbenchStore.stepPanelCollapsed).toBe(false)

    // Pressing Mod+1 while already on workbench-book stays on workbench-book.
    window.dispatchEvent(
      new KeyboardEvent('keydown', { key: '1', ctrlKey: true, cancelable: true }),
    )
    await flushPromises()
    expect(router.currentRoute.value.name).toBe('workbench-book')

    // Navigating away and pressing Mod+1 resumes workbench-book.
    await router.push({ name: 'merge' })
    window.dispatchEvent(
      new KeyboardEvent('keydown', { key: '1', ctrlKey: true, cancelable: true }),
    )
    await vi.waitFor(() => expect(router.currentRoute.value.name).toBe('workbench-book'))

    await workbenchStore.closeBook()
    wrapper.unmount()
  })
})
