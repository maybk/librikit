import { defineComponent } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vite-plus/test'
import { useFileDropTarget } from '@/composables/useFileDropTarget'
import { useSystemStore } from '@/stores/useSystemStore'
import type { DroppedFilesEvent } from '@/types/system'

describe('useFileDropTarget', () => {
  afterEach(() => {
    vi.restoreAllMocks()
  })

  it('ignores in-window spurious dragleave, resets on viewport exit, and delivers multiple dropped paths', async () => {
    const systemStore = useSystemStore()
    let dropListener: ((ev: DroppedFilesEvent) => void | Promise<void>) | null = null
    vi.spyOn(systemStore, 'subscribeDroppedFiles').mockImplementation((listener) => {
      dropListener = listener
      return () => {
        dropListener = null
      }
    })

    const onDropPaths = vi.fn()
    const Host = defineComponent({
      setup() {
        const { dropTargetAttrs, isDragOver } = useFileDropTarget({
          targetName: 'workbench',
          multiple: true,
          onDropPaths,
        })
        return { dropTargetAttrs, isDragOver }
      },
      template:
        '<div data-testid="drop-host" v-bind="dropTargetAttrs" :data-over="String(isDragOver)"></div>',
    })

    const wrapper = mount(Host)
    const host = wrapper.find('[data-testid="drop-host"]')

    expect(host.attributes('data-file-drop-target')).toBe('')
    expect(host.attributes('data-librikit-drop-target')).toBe('workbench')

    await host.trigger('dragenter')
    expect(host.attributes('data-over')).toBe('true')

    // Spurious in-window dragleave with relatedTarget === null keeps highlight active.
    const innerLeave = new Event('dragleave', { bubbles: true, cancelable: true })
    Object.defineProperties(innerLeave, {
      relatedTarget: { value: null },
      clientX: { value: 100 },
      clientY: { value: 100 },
    })
    host.element.dispatchEvent(innerLeave)
    await flushPromises()
    expect(host.attributes('data-over')).toBe('true')

    // Leaving the viewport (clientX <= 0) resets highlight cleanly.
    const exitLeave = new Event('dragleave', { bubbles: true, cancelable: true })
    Object.defineProperties(exitLeave, {
      relatedTarget: { value: null },
      clientX: { value: 0 },
      clientY: { value: 100 },
    })
    host.element.dispatchEvent(exitLeave)
    await flushPromises()
    expect(host.attributes('data-over')).toBe('false')

    await host.trigger('dragenter')
    expect(host.attributes('data-over')).toBe('true')

    // Native file drop event from Wails delivers all paths intact when multiple: true.
    await dropListener!({
      target: 'workbench',
      paths: ['/books/book-1.txt', '/books/book-2.md', '/books/folder'],
    })
    await flushPromises()

    expect(onDropPaths).toHaveBeenCalledTimes(1)
    expect(onDropPaths).toHaveBeenCalledWith([
      '/books/book-1.txt',
      '/books/book-2.md',
      '/books/folder',
    ])
    expect(host.attributes('data-over')).toBe('false')

    wrapper.unmount()
  })
})
