import { getActivePinia } from 'pinia'
import { useSystemStore } from '@/stores/useSystemStore'

/** 跨平台纯文本剪贴板读写：桌面端走宿主原生剪贴板，无 Pinia 的独立组件测试回退 navigator.clipboard。 */
export function useClipboard() {
  const readText = async (): Promise<string | null> => {
    if (getActivePinia()) {
      return await useSystemStore().readClipboardText()
    }
    if (typeof navigator === 'undefined' || !navigator.clipboard?.readText) {
      return null
    }
    try {
      return await navigator.clipboard.readText()
    } catch {
      return null
    }
  }

  const writeText = async (text: string): Promise<boolean> => {
    if (!text) return false
    if (getActivePinia()) {
      return await useSystemStore().writeClipboardText(text)
    }
    if (typeof navigator === 'undefined' || !navigator.clipboard?.writeText) {
      return false
    }
    try {
      await navigator.clipboard.writeText(text)
      return true
    } catch {
      return false
    }
  }

  return { readText, writeText }
}
