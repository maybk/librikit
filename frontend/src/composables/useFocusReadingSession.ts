import { watch } from 'vue'
import {
  DEFAULT_READING_FONT_SIZE,
  MAX_READING_FONT_SIZE,
  MIN_READING_FONT_SIZE,
} from '@/constants/reading'
import { useDesktopWindowStore } from '@/stores/useDesktopWindowStore'
import { useFocusReadingStore } from '@/stores/useFocusReadingStore'
import { useSettingsStore } from '@/stores/useSettingsStore'
import { useWorkbenchStore } from '@/stores/useWorkbenchStore'
import type { DesktopPlatform } from '@/types/desktop'
import type { ReadingSettingsPatch } from '@/types/settings'

/** 按当前平台格式化专注阅读切换快捷键提示。 */
export function formatFocusShortcutLabel(platform: DesktopPlatform): string {
  return platform === 'macos' ? '⇧⌘\\' : 'Ctrl+Shift+\\'
}

/** 进入专注阅读模式并保存当前工作台侧栏与步骤栏折叠快照（全局唯一入口）。 */
export async function enterFocusReadingMode() {
  const workbenchStore = useWorkbenchStore()
  if (!workbenchStore.activeBook) return
  const desktopWindowStore = useDesktopWindowStore()
  const settingsStore = useSettingsStore()
  const focusReadingStore = useFocusReadingStore()

  if (workbenchStore.previewMode !== 'source') {
    await workbenchStore.setPreviewMode('source')
  }
  if (workbenchStore.contentMode !== 'reading') {
    await workbenchStore.setContentMode('reading')
  }
  if (workbenchStore.chapterDiffOpen) {
    workbenchStore.closeChapterDiff()
  }
  if (workbenchStore.leftTab !== 'outline') {
    workbenchStore.setLeftTab('outline')
  }
  workbenchStore.diagnosticsOpen = false
  focusReadingStore.enter({
    sidebarCollapsed: desktopWindowStore.sidebarCollapsed,
    stepPanelCollapsed: workbenchStore.stepPanelCollapsed,
    outlinePinned: settingsStore.settings.reading.focusOutlinePinned,
  })
  desktopWindowStore.sidebarCollapsed = true
}

/**
 * 退出专注阅读模式并还原进入前的侧栏与步骤栏折叠快照（全局唯一出口）。
 */
export function exitFocusReadingMode() {
  const focusReadingStore = useFocusReadingStore()
  const snapshot = focusReadingStore.exit()
  if (!snapshot) return
  useDesktopWindowStore().sidebarCollapsed = snapshot.sidebarCollapsed
  useWorkbenchStore().stepPanelCollapsed = snapshot.stepPanelCollapsed
}

/**
 * 编排单书工作台的专注阅读态切换、进入前工作台栏位快照恢复、排版微调与自动退出守卫。
 */
export function useFocusReadingSession() {
  const settingsStore = useSettingsStore()
  const workbenchStore = useWorkbenchStore()
  const focusReadingStore = useFocusReadingStore()

  const exitFocusReading = () => {
    exitFocusReadingMode()
  }

  const enterFocusReading = () => enterFocusReadingMode()

  const toggleFocusReading = () => {
    if (focusReadingStore.active) {
      exitFocusReading()
    } else {
      void enterFocusReading()
    }
  }

  const updateReadingSettings = (patch: ReadingSettingsPatch) => {
    void settingsStore.saveSettings({ reading: patch })
  }

  const setFocusOutlinePinned = (pinned: boolean) => {
    focusReadingStore.setOutlinePinned(pinned)
    void settingsStore.saveSettings({ reading: { focusOutlinePinned: pinned } })
  }

  const toggleFocusOutline = () => {
    if (focusReadingStore.outlinePinned) {
      setFocusOutlinePinned(false)
      return
    }
    focusReadingStore.toggleOutlinePanel()
  }

  const stepReadingFontSize = (delta: number) => {
    const cur = settingsStore.settings.reading.fontSize
    const next = Math.max(MIN_READING_FONT_SIZE, Math.min(MAX_READING_FONT_SIZE, cur + delta))
    if (next !== cur) updateReadingSettings({ fontSize: next })
  }

  const resetReadingFontSize = () => {
    if (settingsStore.settings.reading.fontSize !== DEFAULT_READING_FONT_SIZE) {
      updateReadingSettings({ fontSize: DEFAULT_READING_FONT_SIZE })
    }
  }

  watch(
    () =>
      [
        focusReadingStore.active,
        workbenchStore.activeBookId,
        workbenchStore.previewMode,
        workbenchStore.contentMode,
        workbenchStore.chapterDiffOpen,
        workbenchStore.leftTab,
      ] as const,
    ([active, bookId, previewMode, contentMode, diffOpen, leftTab]) => {
      if (!active) return
      if (
        !bookId ||
        previewMode !== 'source' ||
        contentMode !== 'reading' ||
        diffOpen ||
        leftTab !== 'outline'
      ) {
        exitFocusReading()
      }
    },
  )

  return {
    focusReadingStore,
    enterFocusReading,
    exitFocusReading,
    toggleFocusReading,
    updateReadingSettings,
    setFocusOutlinePinned,
    toggleFocusOutline,
    stepReadingFontSize,
    resetReadingFontSize,
  }
}
