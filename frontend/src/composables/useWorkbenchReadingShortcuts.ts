import { useEventListener } from '@vueuse/core'
import { hasOpenOverlay, isEditableTarget } from '@/utils/dom'

export interface WorkbenchReadingShortcutsOptions {
  isActiveBookOpen: () => boolean
  isFocusReading: () => boolean
  isReadingMode: () => boolean
  isSourceViewerActive: () => boolean
  isChapterFindOpen: () => boolean
  toggleFocusReading: () => void
  closeChapterFind: () => void
  dismissFocusTransientPanels: () => boolean
  exitFocusReading: () => void
  prevChapter: () => void
  nextChapter: () => void
  stepFontSize: (delta: number) => void
  resetFontSize: () => void
}

/**
 * 绑定单书工作台阅读与专注模式快捷键（三端统一 Mod = Cmd/Ctrl）：
 * - Mod+Shift+\：进入或退出专注阅读模式；
 * - Esc（专注态）：逐层回退（先关章内查找 → 再关悬浮翼栏 → 最后退出专注）；
 * - [ / ]：非编辑态非输入焦点下快捷切换上一章 / 下一章；
 * - Mod+= / Mod+- / Mod+0：阅读态放大、缩小与重置正文字号。
 */
export function useWorkbenchReadingShortcuts(options: WorkbenchReadingShortcutsOptions) {
  const handleKeydown = (e: KeyboardEvent) => {
    if (e.defaultPrevented || e.isComposing || !options.isActiveBookOpen()) return
    if (typeof document !== 'undefined' && hasOpenOverlay(document)) return

    const mod = e.metaKey || e.ctrlKey
    const editable = isEditableTarget(e.target)

    if (e.key === 'Escape' && !mod && !e.altKey && !e.shiftKey && options.isFocusReading()) {
      if (editable) return
      e.preventDefault()
      if (options.isChapterFindOpen()) {
        options.closeChapterFind()
        return
      }
      if (options.dismissFocusTransientPanels()) return
      options.exitFocusReading()
      return
    }

    if (mod && e.shiftKey && !e.altKey && (e.code === 'Backslash' || e.key === '\\')) {
      if (editable) return
      e.preventDefault()
      options.toggleFocusReading()
      return
    }

    if (editable) return

    if (mod && !e.altKey && options.isReadingMode()) {
      if (e.key === '=' || e.key === '+' || e.code === 'Equal') {
        e.preventDefault()
        options.stepFontSize(1)
        return
      }
      if (e.key === '-' || e.key === '_' || e.code === 'Minus') {
        e.preventDefault()
        options.stepFontSize(-1)
        return
      }
      if (e.key === '0' || e.code === 'Digit0') {
        e.preventDefault()
        options.resetFontSize()
        return
      }
    }

    if (!mod && !e.altKey && !e.shiftKey && options.isSourceViewerActive()) {
      if (e.key === '[') {
        e.preventDefault()
        options.prevChapter()
        return
      }
      if (e.key === ']') {
        e.preventDefault()
        options.nextChapter()
      }
    }
  }

  useEventListener(typeof window === 'undefined' ? undefined : window, 'keydown', handleKeydown)
}
