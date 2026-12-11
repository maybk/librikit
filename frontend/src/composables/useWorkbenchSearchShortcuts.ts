import { useEventListener } from '@vueuse/core'
import { hasOpenOverlay, isApplePlatform, isEditableTarget } from '@/utils/dom'

const MAX_SELECTION_PREFILL_LEN = 120

export interface WorkbenchSearchShortcutsOptions {
  isActiveBookOpen: () => boolean
  canOpenChapterFind: () => boolean
  isEditingChapter: () => boolean
  openBookSearch: (initialQuery?: string) => void
  openBookReplace?: (initialQuery?: string) => void
  openChapterFind: (initialQuery?: string) => void
  openEditorFind?: (replaceMode: boolean, initialQuery?: string) => void
  isApple?: () => boolean
}

function readSingleLineSelection(): string | undefined {
  if (typeof window === 'undefined') return undefined
  let raw = window.getSelection?.()?.toString() ?? ''
  if (!raw && typeof document !== 'undefined') {
    const active = document.activeElement
    if (
      (active instanceof HTMLInputElement || active instanceof HTMLTextAreaElement) &&
      active.selectionStart !== null &&
      active.selectionEnd !== null &&
      active.selectionEnd > active.selectionStart
    ) {
      raw = active.value.slice(active.selectionStart, active.selectionEnd)
    }
  }
  const trimmed = raw.trim()
  if (!trimmed || trimmed.includes('\n') || trimmed.includes('\r')) return undefined
  return trimmed.length <= MAX_SELECTION_PREFILL_LEN ? trimmed : undefined
}

function isInsideFindInput(target: EventTarget | null): boolean {
  return (
    target instanceof Element && Boolean(target.closest('[data-search-input-zone="chapter-find"]'))
  )
}

function isKey(e: KeyboardEvent, letter: string, code: string): boolean {
  return e.code === code || e.key.toLowerCase() === letter
}

/**
 * 绑定单书工作台的双层搜索与替换快捷键（三端无冲突约定）：
 * - Mod+Shift+F：随时唤起左侧全书搜索；
 * - Mod+Shift+H：随时唤起左侧全书替换；
 * - Mod+F：阅读/文本/编辑三态统一唤起章内查找；
 * - 编辑态章内替换：macOS 用 Cmd+Option+F（避开系统 Cmd+H 隐藏应用），Win/Linux 用 Ctrl+H（兼 Ctrl+Alt+F）。
 */
export function useWorkbenchSearchShortcuts(options: WorkbenchSearchShortcutsOptions) {
  const checkApple = options.isApple ?? isApplePlatform

  const handleKeydown = (e: KeyboardEvent) => {
    if (e.defaultPrevented || !options.isActiveBookOpen()) return
    if (typeof document !== 'undefined' && hasOpenOverlay(document)) return

    const apple = checkApple()
    const hasMod = e.metaKey || e.ctrlKey
    if (!hasMod) return

    const isF = isKey(e, 'f', 'KeyF')
    const isH = isKey(e, 'h', 'KeyH')

    // 1. 全书搜索 / 全书替换（三端统一 Mod+Shift+F / Mod+Shift+H）
    if (e.shiftKey && !e.altKey) {
      if (isF) {
        e.preventDefault()
        options.openBookSearch(readSingleLineSelection())
        return
      }
      if (isH && options.openBookReplace) {
        e.preventDefault()
        options.openBookReplace(readSingleLineSelection())
        return
      }
      return
    }

    // 2. 编辑态章内替换（macOS Cmd+Option+F；Win/Linux Ctrl+H 或 Ctrl+Alt+F）
    const isEditorReplaceShortcut = apple
      ? e.metaKey && e.altKey && !e.ctrlKey && isF
      : e.ctrlKey && !e.metaKey && ((!e.altKey && isH) || (e.altKey && isF))
    if (isEditorReplaceShortcut) {
      if (!options.isEditingChapter() || !options.openEditorFind) return
      e.preventDefault()
      options.openEditorFind(
        true,
        isInsideFindInput(e.target) ? undefined : readSingleLineSelection(),
      )
      return
    }

    // 3. 章内查找（Mod+F）
    if (e.altKey || !isF) return
    if (options.isEditingChapter()) {
      if (!options.openEditorFind) return
      e.preventDefault()
      options.openEditorFind(
        false,
        isInsideFindInput(e.target) ? undefined : readSingleLineSelection(),
      )
      return
    }
    if (!options.canOpenChapterFind()) return
    if (isEditableTarget(e.target) && !isInsideFindInput(e.target)) return

    e.preventDefault()
    options.openChapterFind(isInsideFindInput(e.target) ? undefined : readSingleLineSelection())
  }

  // 使用捕获阶段先于 CodeMirror 内部 keymap 路由搜索/替换快捷键，
  // 避免 macOS Emacs 键位（Ctrl-f / Shift-Ctrl-f）与输入法/Option 死键被编辑器先吞掉。
  useEventListener(typeof window === 'undefined' ? undefined : window, 'keydown', handleKeydown, {
    capture: true,
  })
}
