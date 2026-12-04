import { defineComponent, h, nextTick } from 'vue'
import { flushPromises, mount } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vite-plus/test'
import { resetPreviewSettings } from '@/api/preview/settings'
import { resetPreviewWorkbench } from '@/api/preview/workbench'
import FocusOutlineDrawer from '@/components/workbench/FocusOutlineDrawer.vue'
import FocusReadingDock from '@/components/workbench/FocusReadingDock.vue'
import FocusReadingSettingsDrawer from '@/components/workbench/FocusReadingSettingsDrawer.vue'
import SourcePreview from '@/components/workbench/SourcePreview.vue'
import { useWorkbenchReadingShortcuts } from '@/composables/useWorkbenchReadingShortcuts'
import { useFocusReadingSession } from '@/composables/useFocusReadingSession'
import { createDefaultReadingSettings } from '@/domain/settings'
import WorkbenchLayout from '@/layouts/WorkbenchLayout.vue'
import { router } from '@/router'
import { useFocusReadingStore } from '@/stores/useFocusReadingStore'
import { useSettingsStore } from '@/stores/useSettingsStore'
import { useWorkbenchStore } from '@/stores/useWorkbenchStore'
import type { ChapterEntry, SourceWindowViewState } from '@/types/workbench'

const chapters: ChapterEntry[] = [
  {
    id: 'ch-1',
    kind: 'heading',
    level: 3,
    title: '第一章 起风',
    hasTitleLine: true,
    runes: 120,
    lines: 2,
    bytes: 256,
    contentSha256: 'sha-1',
    confidence: 1,
    updatedAt: '2026-12-01T00:00:00Z',
  },
  {
    id: 'ch-2',
    kind: 'heading',
    level: 3,
    title: '第二章 远行',
    hasTitleLine: true,
    runes: 160,
    lines: 3,
    bytes: 320,
    contentSha256: 'sha-2',
    confidence: 1,
    updatedAt: '2026-12-01T00:00:00Z',
  },
  {
    id: 'ch-3',
    kind: 'heading',
    level: 3,
    title: '第三章 归途',
    hasTitleLine: true,
    runes: 140,
    lines: 2,
    bytes: 280,
    contentSha256: 'sha-3',
    confidence: 1,
    updatedAt: '2026-12-01T00:00:00Z',
  },
]

function makeWindow(lines: readonly string[]): SourceWindowViewState {
  return {
    lines,
    startLine: 0,
    totalLines: lines.length,
    truncated: false,
    loading: false,
    highlightLine: null,
  }
}

describe('Focus Reading mode, typography separation, dual wings, and shortcuts', () => {
  afterEach(() => {
    vi.useRealTimers()
    vi.restoreAllMocks()
    document.body.innerHTML = ''
  })

  it('separates Reading vs Raw Text presentation and renders end-of-chapter navigation', async () => {
    vi.spyOn(HTMLElement.prototype, 'clientWidth', 'get').mockReturnValue(860)
    vi.spyOn(HTMLElement.prototype, 'clientHeight', 'get').mockReturnValue(420)

    const reading = { ...createDefaultReadingSettings(), firstLineIndent: true }
    const wrapper = mount(SourcePreview, {
      attachTo: document.body,
      props: {
        chapters,
        chapter: chapters[1]!,
        previewMode: 'source',
        contentMode: 'reading',
        sourceWindow: makeWindow(['第一段正文内容', '第二段正文内容']),
        canPrevChapter: true,
        canNextChapter: true,
        readingSettings: reading,
      },
    })
    await nextTick()
    await nextTick()

    expect(wrapper.find('[data-testid="source-split-line-1"]').exists()).toBe(false)
    // 常态工作台阅读铺满中栏左对齐，仅专注阅读启用居中版心。
    expect(wrapper.find('.reading-measure').exists()).toBe(false)
    expect(wrapper.find('.reading-indent').exists()).toBe(true)
    expect(wrapper.find('[data-testid="focus-reading-progress-bar"]').exists()).toBe(false)
    // 常规工作台阅读态不显示章末翻页栏，仅专注阅读模式显示。
    expect(wrapper.find('[data-testid="chapter-end-nav"]').exists()).toBe(false)

    await wrapper.setProps({ contentMode: 'raw' })
    await nextTick()
    expect(wrapper.find('[data-testid="source-split-line-1"]').exists()).toBe(true)
    expect(wrapper.find('.reading-indent').exists()).toBe(false)
    expect(wrapper.find('[data-testid="chapter-end-nav"]').exists()).toBe(false)

    await wrapper.setProps({ contentMode: 'reading', focusMode: true })
    await nextTick()
    expect(wrapper.find('.reading-measure').exists()).toBe(true)
    expect(wrapper.find('[data-testid="focus-reading-progress-bar"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="chapter-end-nav"]').exists()).toBe(true)

    await wrapper.get('[data-testid="chapter-end-next"]').trigger('click')
    await wrapper.get('[data-testid="chapter-end-prev"]').trigger('click')
    expect(wrapper.emitted('next-chapter')).toHaveLength(1)
    expect(wrapper.emitted('prev-chapter')).toHaveLength(1)
    wrapper.unmount()
  })

  it('handles FocusOutlineDrawer edge hover debounce, focus-within lock, and pin toggle', async () => {
    vi.useFakeTimers()
    const wrapper = mount(FocusOutlineDrawer, {
      attachTo: document.body,
      props: {
        chapters,
        selectedChapterId: 'ch-2',
        hovered: false,
        pinned: false,
      },
    })

    await wrapper.get('[data-testid="focus-outline-hotspot"]').trigger('pointerenter')
    vi.advanceTimersByTime(100)
    expect(wrapper.emitted('update:hovered')).toBeUndefined()

    vi.advanceTimersByTime(50)
    expect(wrapper.emitted('update:hovered')).toEqual([[true]])

    await wrapper.setProps({ hovered: true })
    const searchInput = wrapper.get('[data-testid="focus-outline-search"]')
    await searchInput.trigger('focusin')
    await wrapper.get('[data-testid="focus-outline-drawer"]').trigger('pointerleave')
    vi.advanceTimersByTime(400)
    // 焦点仍在筛选输入框时绝不自动关闭抽屉。
    expect(wrapper.emitted('update:hovered')).toEqual([[true]])

    await searchInput.trigger('focusout')
    vi.advanceTimersByTime(300)
    expect(wrapper.emitted('update:hovered')).toEqual([[true], [false]])

    await wrapper.get('[data-testid="focus-outline-pin"]').trigger('click')
    expect(wrapper.emitted('update:pinned')).toEqual([[true]])

    await wrapper.setProps({ pinned: true })
    expect(wrapper.find('[data-testid="focus-outline-hotspot"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="focus-outline-drawer"]').attributes('data-pinned')).toBe(
      'true',
    )
    wrapper.unmount()
  })

  it('controls FocusReadingDock and FocusReadingSettingsDrawer theme, typography, pin, and reset', async () => {
    const reading = { ...createDefaultReadingSettings(), theme: 'linen' as const, fontSize: 18 }
    const dock = mount(FocusReadingDock, {
      props: {
        outlineOpen: false,
        settingsOpen: false,
        chapterFindOpen: false,
        hideForOverlay: false,
      },
    })

    await dock.get('[data-testid="focus-dock-settings"]').trigger('click')
    expect(dock.emitted('toggle-settings')).toHaveLength(1)
    await dock.get('[data-testid="focus-dock-exit"]').trigger('click')
    expect(dock.emitted('exit-focus')).toHaveLength(1)

    const drawer = mount(FocusReadingSettingsDrawer, {
      attachTo: document.body,
      props: {
        reading,
        open: true,
        pinned: false,
      },
    })

    // 点击正文外部区域自动关闭未钉住设置抽屉，点击 dock 按钮或抽屉内部不误关。
    const dockSettingsBtn = document.createElement('button')
    dockSettingsBtn.dataset.testid = 'focus-dock-settings'
    const outsideProse = document.createElement('div')
    document.body.append(dockSettingsBtn, outsideProse)
    dockSettingsBtn.dispatchEvent(new Event('pointerdown', { bubbles: true }))
    expect(drawer.emitted('close')).toBeUndefined()
    outsideProse.dispatchEvent(new Event('pointerdown', { bubbles: true }))
    expect(drawer.emitted('close')).toHaveLength(1)

    await drawer.get('[data-testid="reading-theme-celadon"]').trigger('click')
    await drawer.get('[data-testid="reading-font-size-inc"]').trigger('click')
    await drawer.get('[data-testid="focus-settings-pin"]').trigger('click')
    await drawer.get('[data-testid="focus-settings-reset"]').trigger('click')

    const updates = drawer.emitted('update:reading') ?? []
    expect(updates[0]).toEqual([{ theme: 'celadon' }])
    expect(updates[1]).toEqual([{ fontSize: 19 }])
    expect(updates[2]).toEqual([
      {
        theme: 'system',
        fontFamily: 'sans',
        fontSize: 16,
        lineHeight: 'standard',
        contentWidth: 'standard',
        firstLineIndent: false,
      },
    ])
    expect(drawer.emitted('update:pinned')).toEqual([[true]])
    dock.unmount()
    drawer.unmount()
  })

  it('restores layout snapshots on focus exit and supports layered Esc & reading shortcuts', () => {
    const focusStore = useFocusReadingStore()
    focusStore.enter({ sidebarCollapsed: false, stepPanelCollapsed: true, outlinePinned: false })
    expect(focusStore.active).toBe(true)

    focusStore.setSettingsOpen(true)
    expect(focusStore.dismissTransientPanels()).toBe(true)
    expect(focusStore.settingsOpen).toBe(false)
    expect(focusStore.dismissTransientPanels()).toBe(false)

    const restored = focusStore.exit()
    expect(restored).toEqual({ sidebarCollapsed: false, stepPanelCollapsed: true })
    expect(focusStore.active).toBe(false)

    const callbacks = {
      toggleFocusReading: vi.fn(),
      closeChapterFind: vi.fn(),
      dismissFocusTransientPanels: vi.fn(() => false),
      exitFocusReading: vi.fn(),
      prevChapter: vi.fn(),
      nextChapter: vi.fn(),
      stepFontSize: vi.fn(),
      resetFontSize: vi.fn(),
    }
    let focusActive = true
    let findOpen = true

    const Harness = defineComponent({
      setup() {
        useWorkbenchReadingShortcuts({
          isActiveBookOpen: () => true,
          isFocusReading: () => focusActive,
          isReadingMode: () => true,
          isSourceViewerActive: () => true,
          isChapterFindOpen: () => findOpen,
          ...callbacks,
        })
        return () => h('div')
      },
    })
    const host = mount(Harness, { attachTo: document.body })

    // 1) 逐层 Esc：先关查找 → 再关未钉住翼栏 → 最后退出专注。
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', cancelable: true }))
    expect(callbacks.closeChapterFind).toHaveBeenCalledTimes(1)

    findOpen = false
    callbacks.dismissFocusTransientPanels.mockReturnValueOnce(true)
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', cancelable: true }))
    expect(callbacks.exitFocusReading).not.toHaveBeenCalled()

    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', cancelable: true }))
    expect(callbacks.exitFocusReading).toHaveBeenCalledTimes(1)

    // 2) Mod+Shift+\、翻章与字号快捷键。
    focusActive = false
    window.dispatchEvent(
      new KeyboardEvent('keydown', {
        key: '\\',
        code: 'Backslash',
        metaKey: true,
        shiftKey: true,
        cancelable: true,
      }),
    )
    expect(callbacks.toggleFocusReading).toHaveBeenCalledTimes(1)

    window.dispatchEvent(new KeyboardEvent('keydown', { key: '[', cancelable: true }))
    window.dispatchEvent(new KeyboardEvent('keydown', { key: ']', cancelable: true }))
    expect(callbacks.prevChapter).toHaveBeenCalledTimes(1)
    expect(callbacks.nextChapter).toHaveBeenCalledTimes(1)

    window.dispatchEvent(
      new KeyboardEvent('keydown', { key: '=', code: 'Equal', metaKey: true, cancelable: true }),
    )
    window.dispatchEvent(
      new KeyboardEvent('keydown', { key: '-', code: 'Minus', metaKey: true, cancelable: true }),
    )
    window.dispatchEvent(
      new KeyboardEvent('keydown', { key: '0', code: 'Digit0', metaKey: true, cancelable: true }),
    )
    expect(callbacks.stepFontSize).toHaveBeenNthCalledWith(1, 1)
    expect(callbacks.stepFontSize).toHaveBeenNthCalledWith(2, -1)
    expect(callbacks.resetFontSize).toHaveBeenCalledTimes(1)

    host.unmount()
  })

  it('supports FocusOutlineDrawer keyboard navigation, layered Escape, and outside pointer dismissal', async () => {
    const wrapper = mount(FocusOutlineDrawer, {
      attachTo: document.body,
      props: {
        chapters,
        selectedChapterId: 'ch-2',
        hovered: true,
        pinned: false,
      },
    })

    const drawer = wrapper.get('[data-testid="focus-outline-drawer"]')
    await drawer.trigger('keydown', { key: 'ArrowDown' })
    await drawer.trigger('keydown', { key: 'ArrowUp' })
    expect(wrapper.emitted('select')).toEqual([['ch-3'], ['ch-1']])

    const searchInput = wrapper.get('[data-testid="focus-outline-search"]')
    await searchInput.setValue('归途')
    await searchInput.trigger('keydown', { key: 'Enter' })
    expect(wrapper.emitted('select')?.[2]).toEqual(['ch-3'])

    // 首次 Escape 清空筛选词并阻止冒泡，不直接收起抽屉。
    const firstEsc = new KeyboardEvent('keydown', {
      key: 'Escape',
      bubbles: true,
      cancelable: true,
    })
    searchInput.element.dispatchEvent(firstEsc)
    await nextTick()
    expect((searchInput.element as HTMLInputElement).value).toBe('')
    expect(wrapper.emitted('update:hovered')).toBeUndefined()

    // 筛选词为空后再次 Escape 才收起未钉住抽屉。
    await drawer.trigger('keydown', { key: 'Escape' })
    expect(wrapper.emitted('update:hovered')).toEqual([[false]])

    // 点击 dock 按钮不触发外部收起，点击正文外部区域则立即收起。
    await wrapper.setProps({ hovered: true })
    const dockBtn = document.createElement('button')
    dockBtn.dataset.testid = 'focus-dock-outline'
    const proseArea = document.createElement('div')
    document.body.append(dockBtn, proseArea)

    dockBtn.dispatchEvent(new Event('pointerdown', { bubbles: true }))
    expect(wrapper.emitted('update:hovered')).toEqual([[false]])

    proseArea.dispatchEvent(new Event('pointerdown', { bubbles: true }))
    expect(wrapper.emitted('update:hovered')).toEqual([[false], [false]])

    wrapper.unmount()
  })

  it('syncs root html reading theme and scheme attributes for Portals during Focus Reading and cleans up on exit', async () => {
    resetPreviewSettings()
    resetPreviewWorkbench()
    const settingsStore = useSettingsStore()
    const workbenchStore = useWorkbenchStore()
    const focusStore = useFocusReadingStore()
    settingsStore.resetSettingsState()
    await settingsStore.loadSettings()
    await workbenchStore.loadMetadata()
    const bookId = workbenchStore.books[0]!.id
    expect(await workbenchStore.openBook(bookId)).toBe(true)
    await router.push({ name: 'workbench-book', params: { bookId } })

    const wrapper = mount(WorkbenchLayout, { attachTo: document.body })
    await flushPromises()

    await settingsStore.saveSettings({ reading: { theme: 'night' } })
    await flushPromises()
    // 非专注态在顶栏右侧展示纯图标专注阅读入口，不向根 html 注入阅读主题。
    const enterFocusBtn = wrapper.get('[data-testid="chrome-enter-focus"]')
    expect(enterFocusBtn.text().trim()).toBe('')
    expect(document.documentElement.getAttribute('data-reading-theme')).toBeNull()
    expect(document.documentElement.getAttribute('data-reading-scheme')).toBeNull()

    await enterFocusBtn.trigger('click')
    await flushPromises()
    expect(focusStore.active).toBe(true)
    expect(wrapper.find('[data-testid="chrome-enter-focus"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="focus-chrome-exit"]').exists()).toBe(true)
    expect(document.documentElement.getAttribute('data-reading-theme')).toBe('night')
    expect(document.documentElement.getAttribute('data-reading-scheme')).toBe('dark')

    await settingsStore.saveSettings({ reading: { theme: 'linen' } })
    await flushPromises()
    expect(document.documentElement.getAttribute('data-reading-theme')).toBe('linen')
    expect(document.documentElement.getAttribute('data-reading-scheme')).toBe('light')

    await settingsStore.saveSettings({ reading: { theme: 'system' } })
    await flushPromises()
    expect(document.documentElement.getAttribute('data-reading-theme')).toBeNull()
    expect(document.documentElement.getAttribute('data-reading-scheme')).toBeNull()

    await settingsStore.saveSettings({ reading: { theme: 'emerald' } })
    await flushPromises()
    expect(document.documentElement.getAttribute('data-reading-theme')).toBe('emerald')

    focusStore.exit()
    await flushPromises()
    expect(document.documentElement.getAttribute('data-reading-theme')).toBeNull()
    expect(document.documentElement.getAttribute('data-reading-scheme')).toBeNull()

    wrapper.unmount()
  })

  it('persists focusOutlinePinned=false when unpinning outline via Dock toggleFocusOutline', async () => {
    resetPreviewSettings()
    resetPreviewWorkbench()
    const settingsStore = useSettingsStore()
    const workbenchStore = useWorkbenchStore()
    const focusStore = useFocusReadingStore()
    settingsStore.resetSettingsState()
    await settingsStore.loadSettings()
    await settingsStore.saveSettings({ reading: { focusOutlinePinned: true } })
    await workbenchStore.loadMetadata()
    expect(await workbenchStore.openBook(workbenchStore.books[0]!.id)).toBe(true)

    let sessionApi: ReturnType<typeof useFocusReadingSession> | null = null
    const Harness = defineComponent({
      setup() {
        sessionApi = useFocusReadingSession()
        return () => h('div')
      },
    })
    const host = mount(Harness, { attachTo: document.body })
    await sessionApi!.enterFocusReading()
    expect(focusStore.outlinePinned).toBe(true)

    sessionApi!.toggleFocusOutline()
    await flushPromises()
    expect(focusStore.outlinePinned).toBe(false)
    expect(settingsStore.settings.reading.focusOutlinePinned).toBe(false)

    sessionApi!.exitFocusReading()
    host.unmount()
  })
})
