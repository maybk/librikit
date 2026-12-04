import { computed, ref } from 'vue'
import { defineStore } from 'pinia'

export interface FocusLayoutSnapshot {
  sidebarCollapsed: boolean
  stepPanelCollapsed: boolean
}

export const useFocusReadingStore = defineStore('focus-reading', () => {
  const active = ref(false)
  const outlineHovered = ref(false)
  const outlinePinned = ref(false)
  const settingsOpen = ref(false)
  const settingsPinned = ref(false)
  const savedLayoutSnapshot = ref<FocusLayoutSnapshot | null>(null)

  const isOutlineVisible = computed(
    () => active.value && (outlinePinned.value || outlineHovered.value),
  )
  const isSettingsVisible = computed(
    () => active.value && (settingsPinned.value || settingsOpen.value),
  )

  const enter = (options: FocusLayoutSnapshot & { outlinePinned: boolean }) => {
    if (!active.value) {
      savedLayoutSnapshot.value = {
        sidebarCollapsed: options.sidebarCollapsed,
        stepPanelCollapsed: options.stepPanelCollapsed,
      }
    }
    outlinePinned.value = options.outlinePinned
    outlineHovered.value = false
    settingsOpen.value = false
    settingsPinned.value = false
    active.value = true
  }

  const exit = (): FocusLayoutSnapshot | null => {
    if (!active.value) return null
    const snapshot = savedLayoutSnapshot.value
    savedLayoutSnapshot.value = null
    active.value = false
    outlineHovered.value = false
    settingsOpen.value = false
    settingsPinned.value = false
    return snapshot
  }

  const setOutlineHovered = (value: boolean) => {
    if (!active.value) return
    outlineHovered.value = value
  }

  const toggleOutlinePanel = () => {
    if (!active.value) return
    if (outlinePinned.value) {
      outlinePinned.value = false
      outlineHovered.value = false
      return
    }
    outlineHovered.value = !outlineHovered.value
  }

  const setOutlinePinned = (value: boolean) => {
    outlinePinned.value = value
    if (!value) outlineHovered.value = false
  }

  const setSettingsOpen = (value: boolean) => {
    if (!active.value) return
    settingsOpen.value = value
    if (!value) settingsPinned.value = false
  }

  const toggleSettingsPanel = () => {
    if (!active.value) return
    if (settingsPinned.value) {
      settingsPinned.value = false
      settingsOpen.value = false
      return
    }
    settingsOpen.value = !settingsOpen.value
  }

  const setSettingsPinned = (value: boolean) => {
    if (!active.value) return
    settingsPinned.value = value
    if (value) settingsOpen.value = true
  }

  /**
   * 专注态逐层 Esc 回退：先关闭未钉住的悬浮翼栏；若无悬浮翼栏打开则返回 false 交由上层退出专注。
   */
  const dismissTransientPanels = (): boolean => {
    if (!active.value) return false
    let dismissed = false
    if (settingsOpen.value && !settingsPinned.value) {
      settingsOpen.value = false
      dismissed = true
    }
    if (outlineHovered.value && !outlinePinned.value) {
      outlineHovered.value = false
      dismissed = true
    }
    return dismissed
  }

  return {
    active,
    outlineHovered,
    outlinePinned,
    settingsOpen,
    settingsPinned,
    isOutlineVisible,
    isSettingsVisible,
    enter,
    exit,
    setOutlineHovered,
    toggleOutlinePanel,
    setOutlinePinned,
    setSettingsOpen,
    toggleSettingsPanel,
    setSettingsPinned,
    dismissTransientPanels,
  }
})
