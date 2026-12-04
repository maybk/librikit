import { beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { defineComponent, h } from 'vue'
import { RouterView } from 'vue-router'
import { flushPromises, mount } from '@vue/test-utils'

import { resetPreviewSettings } from '@/api/preview/settings'
import { settingsApi } from '@/api/settings'
import { systemApi } from '@/api/system'
import { DEFAULT_RECIPE_ID } from '@/domain/settings'
import WorkbenchLayout from '@/layouts/WorkbenchLayout.vue'
import { router, settingsRouteName, type SettingsTabKey } from '@/router'
import { useNoticeStore } from '@/stores/useNoticeStore'
import { usePresetsStore } from '@/stores/usePresetsStore'
import { useSettingsStore } from '@/stores/useSettingsStore'
import { useSystemStore } from '@/stores/useSystemStore'

const RouteHost = defineComponent({ render: () => h(RouterView) })

async function mountSettings(tab: SettingsTabKey = 'general') {
  await router.push({ name: settingsRouteName(tab) })
  const wrapper = mount(RouteHost)
  await flushPromises()
  return wrapper
}

describe('SettingsView workflow', () => {
  beforeEach(async () => {
    vi.restoreAllMocks()
    resetPreviewSettings()
    const settingsStore = useSettingsStore()
    const system = useSystemStore()
    settingsStore.resetSettingsState()
    system.resetSystemState()
    await settingsStore.loadSettings()
    await system.loadSystemInfo()
  })

  it('renders settings sidebar and navigates across General, Appearance, and About', async () => {
    await router.push({ name: 'merge' })
    const wrapper = await mountSettings()

    expect(wrapper.find('[data-testid="settings-sidebar"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="settings-nav-general"]').attributes('aria-current')).toBe(
      'page',
    )

    await wrapper.get('[data-testid="settings-nav-appearance"]').trigger('click')
    await vi.waitFor(() =>
      expect(wrapper.find('[data-testid="settings-accent-picker"]').exists()).toBe(true),
    )

    await wrapper.get('[data-testid="settings-nav-about"]').trigger('click')
    await vi.waitFor(() => expect(router.currentRoute.value.name).toBe('settings-about'))

    await wrapper.get('[data-testid="settings-back-btn"]').trigger('click')
    await vi.waitFor(() => expect(router.currentRoute.value.name).toBe('merge'))
  })

  it('updates closeAction, output folder, conflict policy, concurrency, debug logging, and opens logs dir in General tab', async () => {
    const settingsStore = useSettingsStore()
    const systemStore = useSystemStore()
    systemStore.systemInfo.dataDir = '/Users/demo/.librikit'
    const pickSpy = vi
      .spyOn(systemStore, 'pickDirectory')
      .mockResolvedValueOnce('/Users/demo/Books')
    const openLogsSpy = vi.spyOn(systemApi, 'openLogsDir').mockResolvedValue(undefined)
    const wrapper = await mountSettings('general')

    await wrapper.get('[data-testid="settings-close-quit"]').trigger('click')
    await flushPromises()
    expect(settingsStore.settings.closeAction).toBe('quit')

    expect(wrapper.get('[data-testid="settings-output-beside-label"]').text()).toContain(
      '源文件同目录',
    )
    await wrapper.get('[data-testid="settings-pick-output-dir"]').trigger('click')
    await flushPromises()
    expect(pickSpy).toHaveBeenCalledOnce()
    expect(settingsStore.settings.defaultOutput).toEqual({
      mode: 'custom',
      path: '/Users/demo/Books',
    })
    expect(wrapper.get('[data-testid="settings-custom-output-path"]').text()).toBe('~/Books')
    expect(wrapper.get('[data-testid="settings-custom-output-path"]').attributes('title')).toBe(
      '/Users/demo/Books',
    )

    await wrapper.get('[data-testid="settings-reset-output-btn"]').trigger('click')
    await flushPromises()
    expect(settingsStore.settings.defaultOutput.mode).toBe('beside')

    await wrapper.get('[data-testid="settings-conflict-overwrite"]').trigger('click')
    await flushPromises()
    expect(settingsStore.settings.conflict).toBe('overwrite')

    await wrapper.get('[data-testid="settings-concurrency-4"]').trigger('click')
    await flushPromises()
    expect(settingsStore.settings.taskConcurrency).toBe(4)

    await wrapper.get('[data-testid="debug-logging-switch"]').trigger('click')
    await flushPromises()
    expect(settingsStore.settings.debugLogging).toBe(true)

    await wrapper.get('[data-testid="open-logs-dir-btn"]').trigger('click')
    expect(openLogsSpy).toHaveBeenCalledOnce()
    wrapper.unmount()
  })

  it('switches theme mode and accent swatches in Appearance tab and syncs DOM attributes', async () => {
    const settingsStore = useSettingsStore()
    const wrapper = await mountSettings('appearance')

    await wrapper.get('[data-testid="settings-accent-pine"]').trigger('click')
    await flushPromises()
    expect(document.documentElement.dataset.accent).toBe('pine')
    expect(settingsStore.settings.accent).toBe('pine')

    await wrapper.get('[data-testid="settings-accent-ink"]').trigger('click')
    await flushPromises()
    expect(document.documentElement.dataset.accent).toBe('ink')
    expect(settingsStore.settings.accent).toBe('ink')

    await wrapper.get('[data-testid="settings-theme-dark"]').trigger('click')
    await flushPromises()
    expect(document.documentElement.classList.contains('dark')).toBe(true)
    expect(settingsStore.settings.theme).toBe('dark')

    await wrapper.get('[data-testid="settings-theme-light"]').trigger('click')
    await flushPromises()
    expect(document.documentElement.classList.contains('dark')).toBe(false)
    expect(settingsStore.settings.theme).toBe('light')
    wrapper.unmount()
  })

  it('updates focus reading theme preview, typography tokens, first-line indent, and reset in Appearance tab', async () => {
    const settingsStore = useSettingsStore()
    const wrapper = await mountSettings('appearance')
    const preview = wrapper.get('[data-testid="settings-reading-preview"]')

    expect(preview.attributes('data-reading-theme')).toBeUndefined()
    expect(preview.attributes('data-reading-scheme')).toBeUndefined()

    await wrapper.get('[data-testid="reading-theme-night"]').trigger('click')
    await flushPromises()
    expect(settingsStore.settings.reading.theme).toBe('night')
    expect(preview.attributes('data-reading-theme')).toBe('night')
    expect(preview.attributes('data-reading-scheme')).toBe('dark')

    await wrapper.get('[data-testid="reading-theme-linen"]').trigger('click')
    await flushPromises()
    expect(preview.attributes('data-reading-theme')).toBe('linen')
    expect(preview.attributes('data-reading-scheme')).toBe('light')

    await wrapper.get('[data-testid="reading-theme-system"]').trigger('click')
    await flushPromises()
    expect(preview.attributes('data-reading-theme')).toBeUndefined()
    expect(preview.attributes('data-reading-scheme')).toBeUndefined()

    await wrapper.get('[data-testid="reading-first-line-indent"]').trigger('click')
    await flushPromises()
    expect(settingsStore.settings.reading.firstLineIndent).toBe(true)
    expect(preview.findAll('.reading-indent')).toHaveLength(2)

    await wrapper.get('[data-testid="reading-font-size-inc"]').trigger('click')
    await flushPromises()
    expect(settingsStore.settings.reading.fontSize).toBe(17)
    expect(document.documentElement.style.getPropertyValue('--reading-body-size')).toBe('17px')

    await wrapper.get('[data-testid="reading-typography-reset"]').trigger('click')
    await flushPromises()
    expect(settingsStore.settings.reading.fontSize).toBe(16)
    expect(settingsStore.settings.reading.firstLineIndent).toBe(false)
    expect(document.documentElement.style.getPropertyValue('--reading-body-size')).toBe('16px')
    wrapper.unmount()
  })

  it('switches language reactively via vue-i18n and updates UI text and document lang', async () => {
    const settingsStore = useSettingsStore()
    const wrapper = await mountSettings('general')

    const langSelect = wrapper.get('[data-testid="settings-language-select"]')
    await langSelect.setValue('en-US')
    await flushPromises()
    expect(settingsStore.settings.language).toBe('en-US')
    expect(document.documentElement.lang).toBe('en-US')
    expect(wrapper.get('[data-testid="settings-nav-general"]').text()).toContain('General')
    expect(wrapper.get('[data-testid="settings-nav-appearance"]').text()).toContain('Appearance')

    await langSelect.setValue('zh-CN')
    await flushPromises()
    expect(settingsStore.settings.language).toBe('zh-CN')
    expect(document.documentElement.lang).toBe('zh-CN')
    expect(wrapper.get('[data-testid="settings-nav-general"]').text()).toContain('通用')
  })

  it('handles navigation events and switches cleanly between AppSidebar and SettingsSidebar', async () => {
    const handlers: Array<(view: string) => void> = []
    vi.spyOn(systemApi, 'subscribeNavigateEvents').mockImplementation((cb) => {
      handlers.push(cb)
      return () => {
        const idx = handlers.indexOf(cb)
        if (idx >= 0) handlers.splice(idx, 1)
      }
    })

    await router.push({ name: 'workbench' })
    const wrapper = mount(WorkbenchLayout, { attachTo: document.body })
    await flushPromises()

    expect(wrapper.find('[data-testid="app-sidebar"]').exists()).toBe(true)
    handlers[0]?.('settings')
    await vi.waitFor(() => expect(router.currentRoute.value.meta.settings).toBe(true))
    expect(wrapper.find('[data-testid="app-sidebar"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="settings-sidebar"]').exists()).toBe(true)

    handlers[0]?.('tasks')
    await vi.waitFor(() => expect(router.currentRoute.value.name).toBe('tasks'))
    expect(wrapper.find('[data-testid="app-sidebar"]').exists()).toBe(true)
    expect(wrapper.get('[data-testid="nav-tasks"]').attributes('aria-current')).toBe('page')
    wrapper.unmount()
  })

  it('reopens the last settings tab when returning to settings', async () => {
    await router.push({ name: settingsRouteName('about') })
    await router.push({ name: 'workbench' })
    await router.push({ name: 'settings' })
    expect(router.currentRoute.value.name).toBe(settingsRouteName('about'))
  })

  it('lists only valid recipe presets for defaultRecipe, saves switching back to builtin:default without error, and rejects empty ids at the port contract', async () => {
    const settingsStore = useSettingsStore()
    const presetsStore = usePresetsStore()
    const noticeStore = useNoticeStore()
    noticeStore.dismiss()
    await presetsStore.loadAll()

    const wrapper = await mountSettings('general')
    const select = wrapper.get('[data-testid="settings-default-recipe-select"]')
    const optionValues = select.findAll('option').map((opt) => opt.attributes('value'))

    expect(optionValues).not.toContain('')
    expect(optionValues).toContain(DEFAULT_RECIPE_ID)
    expect(optionValues).toContain('builtin:to-markdown')

    await select.setValue('builtin:to-markdown')
    await flushPromises()
    expect(settingsStore.settings.defaultRecipe).toBe('builtin:to-markdown')

    await select.setValue(DEFAULT_RECIPE_ID)
    await flushPromises()
    expect(settingsStore.settings.defaultRecipe).toBe(DEFAULT_RECIPE_ID)
    expect(noticeStore.notices).toHaveLength(0)

    await expect(settingsApi.updateSettings({ defaultRecipe: '' })).rejects.toThrow()
    wrapper.unmount()
  })
})
