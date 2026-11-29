import { onMounted, onUnmounted } from 'vue'
import { t } from '@/lib/i18n'
import { useAppearanceStore } from '@/stores/useAppearanceStore'
import { useDesktopWindowStore } from '@/stores/useDesktopWindowStore'
import { useNoticeStore } from '@/stores/useNoticeStore'
import { useSettingsStore } from '@/stores/useSettingsStore'
import { useSystemStore } from '@/stores/useSystemStore'
import { useTasksStore } from '@/stores/useTasksStore'
import { useUpdateStore } from '@/stores/useUpdateStore'

/** 独立更新窗口启动初始化：同步平台、主题/语言、更新状态与任务队列快照，并绑定非锁定态 Esc 关闭。 */
export function useUpdaterBootstrap() {
  useAppearanceStore()
  const desktopWin = useDesktopWindowStore()
  const noticeStore = useNoticeStore()
  const settingsStore = useSettingsStore()
  const systemStore = useSystemStore()
  const tasksStore = useTasksStore()
  const updateStore = useUpdateStore()

  const handleKeydown = (event: KeyboardEvent) => {
    if (
      event.defaultPrevented ||
      event.isComposing ||
      event.metaKey ||
      event.ctrlKey ||
      event.altKey ||
      event.shiftKey
    ) {
      return
    }
    if (event.key === 'Escape' && !updateStore.isLocked) {
      event.preventDefault()
      void desktopWin.close()
    }
  }

  onMounted(async () => {
    desktopWin.syncPlatform()
    settingsStore.startWatching()
    updateStore.startWatching()
    tasksStore.startWatching()
    window.addEventListener('keydown', handleKeydown)

    const [updateResult] = await Promise.allSettled([
      updateStore.loadState(),
      tasksStore.loadTasks({ notify: false }),
      settingsStore.loadSettings({ notify: false }),
      systemStore.loadSystemInfo({ notify: false }),
    ])
    if (updateResult.status === 'rejected') {
      noticeStore.showError(updateResult.reason, t('settings.about.loadStateFailed'))
    }
  })

  onUnmounted(() => {
    window.removeEventListener('keydown', handleKeydown)
    settingsStore.stopWatching()
    updateStore.stopWatching()
    tasksStore.stopWatching()
    desktopWin.stopWatching()
  })
}
