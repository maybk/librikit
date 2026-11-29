import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { flushPromises, mount } from '@vue/test-utils'
import { resetPreviewSettings } from '@/api/preview/settings'
import { resetPreviewTasks } from '@/api/preview/tasks'
import {
  emitPreviewUpdateState,
  resetPreviewUpdateState,
  setPreviewUpdateState,
} from '@/api/preview/update'
import { settingsApi } from '@/api/settings'
import { updateApi } from '@/api/update'
import { desktopWindowApi } from '@/api/window'
import App from '@/App.vue'
import { createDefaultRecipe } from '@/domain/workbench'
import { setAppLanguage } from '@/lib/i18n'
import { backFromSettings, resetRouterSessionMemory, router } from '@/router'
import { useDesktopWindowStore } from '@/stores/useDesktopWindowStore'
import { useSettingsStore } from '@/stores/useSettingsStore'
import { useTasksStore } from '@/stores/useTasksStore'
import { useUpdateStore } from '@/stores/useUpdateStore'
import type { UpdateInfo } from '@/types/update'

const selfUpdateRelease: UpdateInfo = {
  hasUpdate: true,
  currentVersion: '0.1.0',
  latestVersion: '0.2.0',
  releaseUrl: 'https://github.com/maybk/librikit/releases/tag/v0.2.0',
  assetName: 'librikit-0.2.0-macos-arm64.dmg',
  assetSize: 20 * 1024 * 1024,
  canSelfUpdate: true,
}

async function mountUpdaterApp() {
  await router.push({ name: 'updater' })
  await router.isReady()
  const wrapper = mount(App, { attachTo: document.body })
  await vi.waitFor(() => expect(wrapper.find('[data-testid="updater-view"]').exists()).toBe(true))
  await flushPromises()
  return wrapper
}

describe('standalone UpdaterLayout and UpdaterView', () => {
  beforeEach(() => {
    vi.restoreAllMocks()
    setAppLanguage('zh-CN')
    resetRouterSessionMemory()
    resetPreviewSettings()
    resetPreviewTasks()
    resetPreviewUpdateState()
    useSettingsStore().resetSettingsState()
    useUpdateStore().reset()
  })

  afterEach(() => {
    setAppLanguage('zh-CN')
    useUpdateStore().reset()
  })

  it('mounts UpdaterLayout on /updater without WorkbenchLayout or polluting main route memory', async () => {
    await router.push({ name: 'merge' })
    setPreviewUpdateState({
      revision: 1,
      phase: 'available',
      info: selfUpdateRelease,
      progress: null,
      error: '',
    })

    const wrapper = await mountUpdaterApp()
    expect(wrapper.find('[data-testid="updater-layout"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="app-sidebar"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="update-latest-version"]').text()).toBe('v0.2.0')

    // /updater must not overwrite lastMainRoute
    await backFromSettings()
    expect(router.currentRoute.value.name).toBe('merge')
    wrapper.unmount()
  })

  it('drives available actions (release notes, skip, download) and manual-download fallback', async () => {
    const closeSpy = vi.spyOn(desktopWindowApi, 'close').mockResolvedValue(undefined)
    const openReleaseSpy = vi.spyOn(updateApi, 'openRelease').mockResolvedValue(undefined)
    const downloadSpy = vi.spyOn(updateApi, 'download').mockResolvedValue(undefined)

    setPreviewUpdateState({
      revision: 1,
      phase: 'available',
      info: selfUpdateRelease,
      progress: null,
      error: '',
    })
    const wrapper = await mountUpdaterApp()

    // Release link opens release notes without closing window when self-update is available
    await wrapper.get('[data-testid="update-release-link"]').trigger('click')
    await flushPromises()
    expect(openReleaseSpy).toHaveBeenCalledWith('v0.2.0')
    expect(closeSpy).not.toHaveBeenCalled()

    await wrapper.get('[data-testid="update-apply-btn"]').trigger('click')
    await flushPromises()
    expect(downloadSpy).toHaveBeenCalledOnce()

    // Skip saves skippedUpdateVersion and closes the standalone window
    await wrapper.get('[data-testid="update-dismiss-btn"]').trigger('click')
    await flushPromises()
    expect(useSettingsStore().settings.skippedUpdateVersion).toBe('0.2.0')
    expect(closeSpy).toHaveBeenCalledTimes(1)

    // Manual update closes window after opening browser download page
    emitPreviewUpdateState({
      revision: 2,
      phase: 'available',
      info: { ...selfUpdateRelease, canSelfUpdate: false },
      progress: null,
      error: '',
    })
    await wrapper.vm.$nextTick()
    expect(wrapper.find('[data-testid="update-release-link"]').exists()).toBe(false)
    await wrapper.get('[data-testid="update-download-btn"]').trigger('click')
    await flushPromises()
    expect(openReleaseSpy).toHaveBeenCalledTimes(2)
    expect(closeSpy).toHaveBeenCalledTimes(2)
    wrapper.unmount()
  })

  it('enforces close lock during downloading/verifying/installing and shows auto-pause hint when tasks are active', async () => {
    const closeSpy = vi.spyOn(desktopWindowApi, 'close').mockResolvedValue(undefined)
    const cancelSpy = vi.spyOn(updateApi, 'cancel').mockResolvedValue(true)
    const installSpy = vi.spyOn(updateApi, 'install').mockResolvedValue(undefined)

    setPreviewUpdateState({
      revision: 1,
      phase: 'downloading',
      info: selfUpdateRelease,
      progress: {
        stage: 'downloading',
        downloadedBytes: 13 * 1024 * 1024,
        totalBytes: 20 * 1024 * 1024,
        percent: 65,
      },
      error: '',
    })
    const wrapper = await mountUpdaterApp()

    // Locked state hides close button and blocks Escape key
    expect(wrapper.find('[data-testid="updater-close-btn"]').exists()).toBe(false)
    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    await flushPromises()
    expect(closeSpy).not.toHaveBeenCalled()

    expect(wrapper.get('[data-testid="update-progress-meta"]').text()).toBe('13.0 MB / 20.0 MB')
    const cancelBtn = wrapper.get('[data-testid="update-cancel-btn"]')
    expect(cancelBtn.attributes('disabled')).toBeUndefined()
    await cancelBtn.trigger('click')
    expect(cancelSpy).toHaveBeenCalledOnce()

    // Verifying disables cancel button and remains locked
    emitPreviewUpdateState({
      revision: 2,
      phase: 'verifying',
      info: selfUpdateRelease,
      progress: {
        stage: 'verifying',
        downloadedBytes: 20 * 1024 * 1024,
        totalBytes: 20 * 1024 * 1024,
        percent: 100,
      },
      error: '',
    })
    await wrapper.vm.$nextTick()
    expect(wrapper.find('[data-testid="updater-close-btn"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="update-cancel-btn"]').attributes('disabled')).toBeDefined()

    // Ready unlocks close button + Escape, omits Later button, and reports auto-pause notice when tasks run
    useTasksStore().upsertTask({
      id: 'task-1',
      kind: 'single',
      name: 'book.txt',
      status: 'running',
      stage: 'clean',
      progress: 40,
      attempt: 1,
      revision: 1,
      recipe: createDefaultRecipe(),
      createdAt: '2026-11-29T00:00:00Z',
      updatedAt: '2026-11-29T00:00:00Z',
    })
    emitPreviewUpdateState({
      revision: 3,
      phase: 'ready',
      info: selfUpdateRelease,
      progress: {
        stage: 'ready',
        downloadedBytes: 20 * 1024 * 1024,
        totalBytes: 20 * 1024 * 1024,
        percent: 100,
      },
      error: '',
    })
    await wrapper.vm.$nextTick()
    expect(wrapper.find('[data-testid="updater-close-btn"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="update-defer-btn"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="update-progress-meta"]').text()).toBe('将自动暂停当前任务')

    await wrapper.get('[data-testid="update-install-btn"]').trigger('click')
    expect(installSpy).toHaveBeenCalledOnce()

    window.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape' }))
    await flushPromises()
    expect(closeSpy).toHaveBeenCalledTimes(1)

    // External transition to noRelease closes the updater window automatically
    emitPreviewUpdateState({
      revision: 4,
      phase: 'noRelease',
      info: {
        hasUpdate: false,
        noPublishedRelease: true,
        currentVersion: '0.1.0',
        latestVersion: '',
        releaseUrl: '',
      },
      progress: null,
      error: '',
    })
    await flushPromises()
    expect(closeSpy).toHaveBeenCalledTimes(2)
    wrapper.unmount()
  })

  it('applies platform chrome styles (Linux border, Windows caption region) and renders en-US copy', async () => {
    await settingsApi.updateSettings({ language: 'en-US' })
    setPreviewUpdateState({
      revision: 1,
      phase: 'available',
      info: selfUpdateRelease,
      progress: null,
      error: '',
    })
    const wrapper = await mountUpdaterApp()
    const desktopWin = useDesktopWindowStore()

    expect(wrapper.get('[data-testid="updater-close-btn"]').attributes('aria-label')).toBe('Close')
    expect(wrapper.get('[data-testid="update-dismiss-btn"]').text()).toBe('Skip This Version')
    expect(wrapper.get('[data-testid="update-apply-btn"]').text()).toBe('Update Now')

    desktopWin.platform = 'linux'
    await wrapper.vm.$nextTick()
    expect(wrapper.get('[data-testid="updater-layout"]').classes()).toContain('border')

    desktopWin.platform = 'windows'
    await wrapper.vm.$nextTick()
    expect(wrapper.get('[data-testid="updater-drag-region"]').attributes('style')).toContain(
      '--wails-non-client-region: caption',
    )
    wrapper.unmount()
  })
})
