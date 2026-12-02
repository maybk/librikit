import { useEventListener } from '@vueuse/core'
import { hasOpenOverlay, isEditableTarget } from '@/utils/dom'

const MAX_SELECTION_PREFILL_LEN = 120

export interface WorkbenchSearchShortcutsOptions {
  isActiveBookOpen: () => boolean
  canOpenChapterFind: () => boolean
  isEditingChapter: () => boolean
  openBookSearch: (initialQuery?: string) => void
  openChapterFind: (initialQuery?: string) => void
}

function readSingleLineSelection(): string | undefined {
  if (typeof window === 'undefined') return undefined
  const raw = window.getSelection?.()?.toString() ?? ''
  const trimmed = raw.trim()
  if (!trimmed || trimmed.includes('\n') || trimmed.includes('\r')) return undefined
  return trimmed.length <= MAX_SELECTION_PREFILL_LEN ? trimmed : undefined
}

function isInsideFindInput(target: EventTarget | null): boolean {
  return (
    target instanceof Element && Boolean(target.closest('[data-search-input-zone="chapter-find"]'))
  )
}

/**
 * 绑定单书工作台的双层搜索快捷键（三端一致 Mod = Cmd/Ctrl）：
 * - Mod+Shift+F：随时唤起左侧全书搜索并带入当前单行选区；
 * - Mod+F：阅读/原文态唤起正文章内查找浮条（编辑态交由 CodeMirror 原生处理）。
 */
export function useWorkbenchSearchShortcuts(options: WorkbenchSearchShortcutsOptions) {
  const handleKeydown = (e: KeyboardEvent) => {
    if (e.defaultPrevented || !options.isActiveBookOpen()) return
    if (typeof document !== 'undefined' && hasOpenOverlay(document)) return
    if (!(e.metaKey || e.ctrlKey) || e.altKey) return

    const key = e.key.toLowerCase()
    if (key !== 'f') return

    if (e.shiftKey) {
      e.preventDefault()
      options.openBookSearch(readSingleLineSelection())
      return
    }

    if (options.isEditingChapter()) return
    if (!options.canOpenChapterFind()) return
    if (isEditableTarget(e.target) && !isInsideFindInput(e.target)) return

    e.preventDefault()
    options.openChapterFind(isInsideFindInput(e.target) ? undefined : readSingleLineSelection())
  }

  useEventListener(typeof window === 'undefined' ? undefined : window, 'keydown', handleKeydown)
}
