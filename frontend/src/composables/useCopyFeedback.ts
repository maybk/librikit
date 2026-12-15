import { onScopeDispose, ref } from 'vue'
import { useClipboard } from '@/composables/useClipboard'

/** 轻量剪贴板复制与短暂「已复制」状态反馈，底层复用跨平台原生剪贴板，组件卸载时自动清理定时器。 */
export function useCopyFeedback(resetDelayMs = 1600) {
  const { writeText } = useClipboard()
  const copiedKey = ref<string | null>(null)
  let timer: ReturnType<typeof setTimeout> | undefined
  let disposed = false

  const clearTimer = () => {
    if (timer !== undefined) {
      clearTimeout(timer)
      timer = undefined
    }
  }

  const reset = () => {
    clearTimer()
    copiedKey.value = null
  }

  onScopeDispose(() => {
    disposed = true
    clearTimer()
  })

  const copy = async (text: string, key = 'default'): Promise<boolean> => {
    if (!text) return false
    const ok = await writeText(text)
    if (!ok || disposed) return false
    copiedKey.value = key
    clearTimer()
    timer = setTimeout(() => {
      if (copiedKey.value === key) copiedKey.value = null
      timer = undefined
    }, resetDelayMs)
    return true
  }

  return { copiedKey, copy, reset }
}
