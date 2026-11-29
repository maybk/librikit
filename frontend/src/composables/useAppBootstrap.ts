import { onMounted, onUnmounted } from 'vue'
import { useDesktopWindowStore } from '@/stores/useDesktopWindowStore'
import { usePresetsStore } from '@/stores/usePresetsStore'
import { useSettingsStore } from '@/stores/useSettingsStore'
import { useSystemStore } from '@/stores/useSystemStore'
import { useTasksStore } from '@/stores/useTasksStore'
import { useUpdateStore } from '@/stores/useUpdateStore'

export function useAppBootstrap() {
  const desktopWin = useDesktopWindowStore()
  const settingsStore = useSettingsStore()
  const systemStore = useSystemStore()
  const tasksStore = useTasksStore()
  const presetsStore = usePresetsStore()
  const updateStore = useUpdateStore()

  onMounted(async () => {
    desktopWin.startWatching()
    settingsStore.startWatching()
    updateStore.startWatching()
    tasksStore.startWatching()
    await Promise.allSettled([
      settingsStore.loadSettings(),
      systemStore.loadSystemInfo(),
      tasksStore.loadTasks(),
      presetsStore.loadAll(),
      updateStore.loadState(),
    ])
  })

  onUnmounted(() => {
    desktopWin.stopWatching()
    settingsStore.stopWatching()
    updateStore.stopWatching()
    tasksStore.stopWatching()
  })
}
