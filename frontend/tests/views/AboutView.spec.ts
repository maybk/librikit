import { afterEach, beforeEach, describe, expect, it, vi } from 'vite-plus/test'
import { defineComponent, h } from 'vue'
import { RouterView } from 'vue-router'
import { flushPromises, mount } from '@vue/test-utils'

import { resetPreviewSettings } from '@/api/preview/settings'
import { emitPreviewUpdateState, resetPreviewUpdateState } from '@/api/preview/update'
import { systemApi } from '@/api/system'
import { updateApi } from '@/api/update'
import { GITHUB_REPO_LABEL } from '@/constants/releases'
import { router, settingsRouteName } from '@/router'
import { useNoticeStore } from '@/stores/useNoticeStore'
import { useSettingsStore } from '@/stores/useSettingsStore'
import { useSystemStore } from '@/stores/useSystemStore'
import { useUpdateStore } from '@/stores/useUpdateStore'
import type { UpdateInfo } from '@/types/update'

const RouteHost = defineComponent({ render: () => h(RouterView) })

async function mountAboutSettings() {
  await router.push({ name: settingsRouteName('about') })
  const wrapper = mount(RouteHost)
  await flushPromises()
  return wrapper
}

describe('AboutView workflow', () => {
  beforeEach(async () => {
    vi.restoreAllMocks()
    resetPreviewSettings()
    resetPreviewUpdateState()
    const settingsStore = useSettingsStore()
    const system = useSystemStore()
    const updateStore = useUpdateStore()
    settingsStore.resetSettingsState()
    system.resetSystemState()
    updateStore.reset()
    await settingsStore.loadSettings()
    await system.loadSystemInfo()
  })

  afterEach(() => {
    vi.useRealTimers()
    useUpdateStore().reset()
  })

  it('renders about info rows, dataDir copy, and repository link', async () => {
    vi.spyOn(systemApi, 'getSystemInfo').mockResolvedValue({
      version: '0.1.0',
      os: 'macOS',
      arch: 'arm64',
      dataDir: '/Users/demo/.librikit',
    })
    const openSpy = vi.spyOn(systemApi, 'openRepository').mockResolvedValue(undefined)
    const system = useSystemStore()
    await system.loadSystemInfo()
    const wrapper = await mountAboutSettings()

    expect(wrapper.get('[data-testid="about-version-badge"]').text()).toBe('v0.1.0')
    expect(wrapper.findAll('[data-testid="about-info-list"] > div')).toHaveLength(2)
    expect(wrapper.find('[data-testid="open-logs-dir-btn"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="about-data-dir"]').text()).toBe('~/.librikit/')
    expect(wrapper.get('[data-testid="about-data-dir"]').attributes('title')).toBe(
      '/Users/demo/.librikit',
    )
    expect(wrapper.get('[data-testid="about-open-repo"]').text()).toContain(GITHUB_REPO_LABEL)

    // Windows real path also displays as ~/.librikit/ while keeping full path for hover and copy.
    const originalClipboard = Object.getOwnPropertyDescriptor(navigator, 'clipboard')
    const writeText = vi.fn().mockResolvedValue(undefined)
    Object.defineProperty(navigator, 'clipboard', {
      configurable: true,
      value: { writeText },
    })
    try {
      system.systemInfo.dataDir = 'C:\\Users\\demo\\.librikit'
      await wrapper.vm.$nextTick()
      expect(wrapper.get('[data-testid="about-data-dir"]').text()).toBe('~/.librikit/')
      expect(wrapper.get('[data-testid="about-data-dir"]').attributes('title')).toBe(
        'C:\\Users\\demo\\.librikit',
      )
      await wrapper.get('[data-testid="about-copy-data-dir"]').trigger('click')
      await flushPromises()
      expect(writeText).toHaveBeenCalledWith('C:\\Users\\demo\\.librikit')
    } finally {
      if (originalClipboard) {
        Object.defineProperty(navigator, 'clipboard', originalClipboard)
      } else {
        Reflect.deleteProperty(navigator, 'clipboard')
      }
    }

    await wrapper.get('[data-testid="about-open-repo"]').trigger('click')
    expect(openSpy).toHaveBeenCalledOnce()
    wrapper.unmount()
  })

  it('drives in-place up-to-date button states and unified toast notices for other outcomes', async () => {
    const updateStore = useUpdateStore()
    const noticeStore = useNoticeStore()
    noticeStore.dismiss()
    const wrapper = await mountAboutSettings()

    vi.useFakeTimers()
    const checkBtn = wrapper.get('[data-testid="about-check-update"]')
    let resolveCheck!: (value: UpdateInfo) => void
    vi.spyOn(updateApi, 'check').mockImplementationOnce(
      () =>
        new Promise((done) => {
          resolveCheck = done
        }),
    )
    vi.spyOn(updateApi, 'getState').mockResolvedValueOnce({
      revision: 1,
      phase: 'upToDate',
      info: {
        currentVersion: '0.1.0',
        latestVersion: '0.1.0',
        hasUpdate: false,
        releaseUrl: '',
      },
      progress: null,
      error: '',
    })

    await checkBtn.trigger('click')
    expect(checkBtn.attributes('data-state')).toBe('checking')
    expect(checkBtn.attributes('aria-busy')).toBe('true')
    expect(checkBtn.attributes('disabled')).toBeDefined()
    expect(checkBtn.text()).toContain('正在检查…')

    resolveCheck({
      currentVersion: '0.1.0',
      latestVersion: '0.1.0',
      hasUpdate: false,
      releaseUrl: '',
    })
    await flushPromises()

    expect(wrapper.find('[data-testid="about-update-feedback"]').exists()).toBe(false)
    expect(checkBtn.attributes('data-state')).toBe('up-to-date')
    expect(checkBtn.attributes('aria-busy')).toBeUndefined()
    expect(checkBtn.attributes('disabled')).toBeDefined()
    expect(checkBtn.text()).toContain('已是最新版本')
    expect(noticeStore.notices).toHaveLength(0)

    vi.advanceTimersByTime(2500)
    await wrapper.vm.$nextTick()
    expect(checkBtn.attributes('data-state')).toBe('idle')
    expect(checkBtn.attributes('disabled')).toBeUndefined()
    expect(checkBtn.text()).toContain('检查更新')

    // No published release uses unified info toast instead of up-to-date button confirmation.
    const noReleaseInfo: UpdateInfo = {
      currentVersion: '0.1.0',
      latestVersion: '',
      hasUpdate: false,
      noPublishedRelease: true,
      releaseUrl: '',
    }
    vi.spyOn(updateApi, 'check').mockResolvedValueOnce(noReleaseInfo)
    vi.spyOn(updateApi, 'getState').mockResolvedValueOnce({
      revision: 2,
      phase: 'noRelease',
      info: noReleaseInfo,
      progress: null,
      error: '',
    })
    await checkBtn.trigger('click')
    await flushPromises()
    expect(checkBtn.attributes('data-state')).toBe('idle')
    expect(checkBtn.attributes('disabled')).toBeUndefined()
    expect(noticeStore.notices).toHaveLength(1)
    expect(noticeStore.notices[0]?.tone).toBe('info')
    expect(noticeStore.notices[0]?.message).toBe('当前暂无已发布版本')

    // Check failure returns button to idle and surfaces unified error toast.
    noticeStore.dismiss()
    vi.spyOn(updateApi, 'check').mockRejectedValueOnce(new Error('network timeout'))
    await checkBtn.trigger('click')
    await flushPromises()
    expect(checkBtn.attributes('data-state')).toBe('idle')
    expect(checkBtn.attributes('disabled')).toBeUndefined()
    expect(noticeStore.notices).toHaveLength(1)
    expect(noticeStore.notices[0]?.tone).toBe('error')

    // Leaving AboutView clears transient up-to-date button state immediately.
    vi.spyOn(updateApi, 'getState').mockResolvedValueOnce({
      revision: 3,
      phase: 'upToDate',
      info: {
        currentVersion: '0.1.0',
        latestVersion: '0.1.0',
        hasUpdate: false,
        releaseUrl: '',
      },
      progress: null,
      error: '',
    })
    await checkBtn.trigger('click')
    await flushPromises()
    expect(updateStore.upToDateFeedback).toBe(true)
    wrapper.unmount()
    expect(updateStore.upToDateFeedback).toBe(false)
  })

  it('opens standalone updater window across active phases and hides red dots when version is skipped', async () => {
    const updateStore = useUpdateStore()
    const settingsStore = useSettingsStore()
    const openWindowSpy = vi.spyOn(updateApi, 'openWindow').mockResolvedValue(undefined)
    updateStore.startWatching()

    const release: UpdateInfo = {
      hasUpdate: true,
      currentVersion: '0.1.0',
      latestVersion: '0.2.0',
      releaseUrl: 'https://github.com/maybk/librikit/releases/tag/v0.2.0',
      canSelfUpdate: true,
    }

    const wrapper = await mountAboutSettings()
    emitPreviewUpdateState({
      revision: 1,
      phase: 'available',
      info: release,
      progress: null,
      error: '',
    })
    await wrapper.vm.$nextTick()

    expect(wrapper.find('[data-testid="settings-about-update-dot"]').exists()).toBe(true)
    expect(wrapper.find('[data-testid="settings-nav-about-dot"]').exists()).toBe(true)
    const showBtn = wrapper.get('[data-testid="about-show-update"]')
    expect(showBtn.text()).toContain('新版本 v0.2.0')
    await showBtn.trigger('click')
    expect(openWindowSpy).toHaveBeenCalledTimes(1)

    // Skipping hides About & sidebar red dots while keeping manual button entry
    await settingsStore.saveSettings({ skippedUpdateVersion: '0.2.0' })
    await wrapper.vm.$nextTick()
    expect(wrapper.find('[data-testid="settings-about-update-dot"]').exists()).toBe(false)
    expect(wrapper.find('[data-testid="settings-nav-about-dot"]').exists()).toBe(false)
    expect(wrapper.get('[data-testid="about-show-update"]').text()).toContain('新版本 v0.2.0')

    // Downloading and ready stages remain clickable to focus the standalone updater window
    emitPreviewUpdateState({
      revision: 2,
      phase: 'downloading',
      info: release,
      progress: {
        stage: 'downloading',
        downloadedBytes: 512,
        totalBytes: 1024,
        percent: 50,
      },
      error: '',
    })
    await wrapper.vm.$nextTick()
    expect(wrapper.get('[data-testid="about-show-update"]').text()).toContain('正在下载…')

    emitPreviewUpdateState({
      revision: 3,
      phase: 'ready',
      info: release,
      progress: {
        stage: 'ready',
        downloadedBytes: 1024,
        totalBytes: 1024,
        percent: 100,
      },
      error: '',
    })
    await wrapper.vm.$nextTick()
    expect(wrapper.get('[data-testid="about-show-update"]').text()).toContain('安装 v0.2.0')
    await wrapper.get('[data-testid="about-show-update"]').trigger('click')
    expect(openWindowSpy).toHaveBeenCalledTimes(2)
    wrapper.unmount()
  })
})
