import { ref } from 'vue'
import { defineStore } from 'pinia'
import { systemApi } from '@/api/system'
import { setSystemLocale, t } from '@/lib/i18n'
import { useNoticeStore } from '@/stores/useNoticeStore'
import type { DroppedFilesEvent, SystemInfo } from '@/types/system'

const createDefaultSystemInfo = (): SystemInfo => ({
  version: '—',
  os: '',
  arch: '',
  dataDir: '',
})

export const useSystemStore = defineStore('system', () => {
  const noticeStore = useNoticeStore()

  const systemInfo = ref<SystemInfo>(createDefaultSystemInfo())
  const systemInfoLoaded = ref(false)
  const isOpeningLogsDir = ref(false)
  const isOpeningDataDir = ref(false)
  const runningTaskCount = ref(0)

  const loadSystemInfo = async (options?: { notify?: boolean }) => {
    try {
      const info = await systemApi.getSystemInfo()
      systemInfo.value = info
      systemInfoLoaded.value = true
      if (info.systemLocale) {
        setSystemLocale(info.systemLocale)
      }
      if (options?.notify !== false && info.corruptSettingsBackup) {
        noticeStore.showWarn(t('notices.corruptSettingsRecovered'), { long: true })
      }
    } catch (err) {
      if (options?.notify !== false) {
        noticeStore.showError(err, t('notices.loadSystemInfoFailed'))
      }
    }
  }

  const pickFiles = async (): Promise<string[]> => {
    try {
      return await systemApi.pickFiles()
    } catch (err) {
      noticeStore.showError(err)
      return []
    }
  }

  const pickDirectory = async (): Promise<string> => {
    try {
      return await systemApi.pickDirectory()
    } catch (err) {
      noticeStore.showError(err)
      return ''
    }
  }

  const revealPath = async (path: string): Promise<void> => {
    try {
      await systemApi.revealPath(path)
    } catch (err) {
      noticeStore.showError(err)
    }
  }

  const openPath = async (path: string): Promise<void> => {
    try {
      await systemApi.openPath(path)
    } catch (err) {
      noticeStore.showError(err)
    }
  }

  const openRepository = async () => {
    try {
      await systemApi.openRepository()
    } catch (error) {
      noticeStore.showError(error)
    }
  }

  const readClipboardText = async (): Promise<string | null> => {
    try {
      return await systemApi.readClipboardText()
    } catch {
      noticeStore.showWarn(t('common.pasteFailed'))
      return null
    }
  }

  const writeClipboardText = async (text: string): Promise<boolean> => {
    try {
      await systemApi.writeClipboardText(text)
      return true
    } catch {
      noticeStore.showWarn(t('common.copyFailed'))
      return false
    }
  }

  const openLogsDir = async () => {
    if (isOpeningLogsDir.value) return
    isOpeningLogsDir.value = true
    try {
      await systemApi.openLogsDir()
    } catch (err) {
      noticeStore.showError(err, t('settings.general.openLogsDirFailed'))
    } finally {
      isOpeningLogsDir.value = false
    }
  }

  const openDataDir = async () => {
    if (isOpeningDataDir.value) return
    isOpeningDataDir.value = true
    try {
      await systemApi.openDataDir()
    } catch (err) {
      noticeStore.showError(err, t('settings.about.openDataDirFailed'))
    } finally {
      isOpeningDataDir.value = false
    }
  }

  const subscribeNavigateEvents = (listener: (view: string) => void): (() => void) => {
    return systemApi.subscribeNavigateEvents(listener)
  }

  const subscribeDroppedFiles = (listener: (event: DroppedFilesEvent) => void): (() => void) => {
    return systemApi.subscribeDroppedFiles(listener)
  }

  const resetSystemState = () => {
    systemInfo.value = createDefaultSystemInfo()
    systemInfoLoaded.value = false
    isOpeningLogsDir.value = false
    isOpeningDataDir.value = false
    runningTaskCount.value = 0
  }

  return {
    systemInfo,
    systemInfoLoaded,
    runningTaskCount,
    isOpeningLogsDir,
    isOpeningDataDir,
    loadSystemInfo,
    pickFiles,
    pickDirectory,
    revealPath,
    openPath,
    openRepository,
    readClipboardText,
    writeClipboardText,
    openLogsDir,
    openDataDir,
    subscribeNavigateEvents,
    subscribeDroppedFiles,
    resetSystemState,
  }
})
