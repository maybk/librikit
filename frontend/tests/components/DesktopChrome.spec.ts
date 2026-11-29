import { describe, expect, it, vi } from 'vite-plus/test'
import { mount } from '@vue/test-utils'

import AppSidebar from '@/layouts/AppSidebar.vue'
import DesktopChrome from '@/layouts/DesktopChrome.vue'
import WorkbenchLayout from '@/layouts/WorkbenchLayout.vue'
import { desktopWindowApi } from '@/api/window'
import { router } from '@/router'
import { useDesktopWindowStore } from '@/stores/useDesktopWindowStore'
import { useNoticeStore } from '@/stores/useNoticeStore'
import { useSystemStore } from '@/stores/useSystemStore'

describe('DesktopChrome', () => {
  it('renders a shared application bar in Web Preview without desktop insets or caption buttons', () => {
    const wrapper = mount(DesktopChrome, {
      props: { platform: 'web', title: 'LibriKit', isMaximised: false },
      slots: { default: '<span>全局上下文</span>' },
    })

    const header = wrapper.get('header')
    expect(header.attributes('data-platform')).toBe('web')
    expect(header.attributes('title')).toBeUndefined()
    expect(wrapper.text()).toContain('全局上下文')
    expect(wrapper.find('[data-testid="desktop-chrome-leading-inset"]').exists()).toBe(false)
    expect(wrapper.find('fieldset[aria-label="窗口控制"]').exists()).toBe(false)
  })

  it('reserves the macOS traffic-light inset in windowed mode and collapses it in fullscreen', async () => {
    const wrapper = mount(DesktopChrome, {
      props: { platform: 'macos', title: 'LibriKit', isFullscreen: false },
      slots: { default: '<span>工作台</span>' },
    })

    const dragRegion = wrapper.get('[data-testid="desktop-chrome-drag-region"]')
    expect((dragRegion.element as HTMLElement).style.getPropertyValue('--wails-draggable')).toBe(
      'drag',
    )
    expect(wrapper.find('[data-testid="desktop-chrome-leading-inset"]').exists()).toBe(true)
    expect(wrapper.find('fieldset[aria-label="窗口控制"]').exists()).toBe(false)

    await wrapper.setProps({ isFullscreen: true })
    expect(wrapper.find('[data-testid="desktop-chrome-leading-inset"]').exists()).toBe(false)
  })

  it('renders Windows native hit-test caption controls and delegates window actions', async () => {
    const wrapper = mount(DesktopChrome, {
      props: { platform: 'windows', title: 'LibriKit', isMaximised: false },
    })

    const minimise = wrapper.get('button[aria-label="最小化窗口"]')
    const maximise = wrapper.get('button[aria-label="最大化窗口"]')
    const close = wrapper.get('button[aria-label="关闭窗口"]')
    const spacer = wrapper.get('[data-testid="desktop-chrome-caption-spacer"]')

    expect(
      (spacer.element as HTMLElement).style.getPropertyValue('--wails-non-client-region'),
    ).toBe('caption')
    expect(
      (minimise.element as HTMLElement).style.getPropertyValue('--wails-non-client-region'),
    ).toBe('minimize')
    expect(
      (maximise.element as HTMLElement).style.getPropertyValue('--wails-non-client-region'),
    ).toBe('maximize')
    expect((close.element as HTMLElement).style.getPropertyValue('--wails-non-client-region')).toBe(
      'close',
    )
    expect(minimise.classes()).toContain('h-full')
    expect(minimise.classes()).toContain('w-12')

    await minimise.trigger('click')
    await maximise.trigger('click')
    await close.trigger('click')

    expect(wrapper.emitted('minimise')).toHaveLength(1)
    expect(wrapper.emitted('toggleMaximise')).toHaveLength(1)
    expect(wrapper.emitted('close')).toHaveLength(1)

    await wrapper.setProps({ isMaximised: true })
    expect(wrapper.find('button[aria-label="还原窗口"]').exists()).toBe(true)
  })

  it('forwards window action failures to the global notice store', async () => {
    const win = useDesktopWindowStore()
    const notice = useNoticeStore()
    const close = vi
      .spyOn(desktopWindowApi, 'close')
      .mockRejectedValueOnce(new Error('窗口关闭失败'))

    await win.close()
    expect(notice.message).toBe('窗口关闭失败')
    close.mockRestore()
  })

  it('renders runningTaskCount badge in AppSidebar', () => {
    const wrapper = mount(AppSidebar, {
      props: {
        runningTaskCount: 3,
      },
    })

    expect(wrapper.get('[data-testid="nav-tasks"]').text()).toContain('3')
  })

  it('aligns sidebar rail toggle in DesktopChrome when showSidebarToggle is enabled', async () => {
    const wrapper = mount(DesktopChrome, {
      props: {
        platform: 'macos',
        title: '通用',
        parentTitle: '设置',
        showSidebarToggle: true,
        sidebarCollapsed: false,
      },
    })

    const toggle = wrapper.get('button[aria-label="切换侧边栏"]')
    expect(toggle.attributes('aria-expanded')).toBe('true')
    expect(wrapper.get('[data-testid="page-title"]').text()).toContain('设置')
    expect(wrapper.get('[data-testid="page-title"]').text()).toContain('通用')

    await toggle.trigger('click')
    expect(wrapper.emitted('toggleSidebar')).toHaveLength(1)

    await wrapper.setProps({ sidebarCollapsed: true })
    expect(toggle.attributes('aria-expanded')).toBe('false')
  })

  it('renders brand mark inside split sidebar header on non-macOS platforms when showBrand is enabled', () => {
    const wrapper = mount(DesktopChrome, {
      props: {
        platform: 'windows',
        title: '工作台',
        showSidebarToggle: true,
        showBrand: true,
        sidebarCollapsed: false,
      },
    })

    expect(wrapper.text()).toContain('LibriKit')
    expect(wrapper.get('[data-testid="page-title"]').text()).toContain('工作台')
  })

  it('WorkbenchLayout sidebar tasks badge tracks runningTaskCount', async () => {
    const systemStore = useSystemStore()
    systemStore.runningTaskCount = 2
    await router.push({ name: 'workbench' })
    await router.isReady()

    const wrapper = mount(WorkbenchLayout, {
      global: { stubs: { RouterView: true } },
    })
    expect(wrapper.get('[data-testid="nav-tasks"]').text()).toContain('2')

    systemStore.runningTaskCount = 0
    await wrapper.vm.$nextTick()
    expect(wrapper.get('[data-testid="nav-tasks"]').text()).toBe('任务')
    wrapper.unmount()
  })

  it('elevates Workbench into standalone top slot above Tools/Manage groups and shows active session dot when navigating away', async () => {
    await router.push({ name: 'merge' })
    await router.isReady()

    const wrapper = mount(AppSidebar, {
      props: {
        platform: 'macos',
        hasActiveWorkbench: true,
      },
    })

    expect(wrapper.text()).toContain('工具')
    expect(wrapper.text()).toContain('管理')
    expect(wrapper.text()).not.toContain('处理')
    expect(wrapper.find('[data-testid="nav-workbench-active-dot"]').exists()).toBe(true)

    await router.push({ name: 'workbench' })
    await wrapper.vm.$nextTick()
    expect(wrapper.find('[data-testid="nav-workbench-active-dot"]').exists()).toBe(false)
    wrapper.unmount()
  })
})
