import { ref, type Ref } from 'vue'
import { useCopyFeedback } from '@/composables/useCopyFeedback'

export interface LineContextMenuState {
  open: boolean
  line: number
  lineText: string
  selectedText: string
  canSplit: boolean
}

export interface UseSourceLineContextMenuOptions {
  scrollRef: Ref<HTMLElement | null>
  canSplitLine: (actualLine: number) => boolean
  onSplit: (payload: { line: number; text: string }) => void
}

/** 管理正文虚拟预览区的单实例行右键菜单状态、选区采样与操作派发。 */
export function useSourceLineContextMenu(options: UseSourceLineContextMenuOptions) {
  const { copy } = useCopyFeedback()

  const contextMenu = ref<LineContextMenuState>({
    open: false,
    line: -1,
    lineText: '',
    selectedText: '',
    canSplit: false,
  })

  const closeContextMenu = () => {
    if (contextMenu.value.open || contextMenu.value.line >= 0) {
      contextMenu.value = { ...contextMenu.value, open: false, line: -1 }
    }
  }

  const readViewerSelection = (): string => {
    if (typeof window === 'undefined' || !options.scrollRef.value) return ''
    const selection = window.getSelection()
    if (!selection || selection.isCollapsed || !selection.anchorNode) return ''
    if (!options.scrollRef.value.contains(selection.anchorNode)) return ''
    const text = selection.toString()
    return text.trim().length > 0 ? text : ''
  }

  const prepareLineContextMenu = (actualLine: number, text: string) => {
    contextMenu.value = {
      open: true,
      line: actualLine,
      lineText: text,
      selectedText: readViewerSelection(),
      canSplit: options.canSplitLine(actualLine),
    }
  }

  const handleContextMenuOpenChange = (open: boolean) => {
    contextMenu.value = open
      ? { ...contextMenu.value, open }
      : { ...contextMenu.value, open: false, line: -1 }
  }

  const handleContextSplit = () => {
    const { line, lineText, canSplit } = contextMenu.value
    closeContextMenu()
    if (canSplit) options.onSplit({ line, text: lineText })
  }

  const handleContextCopy = () => {
    const { selectedText, lineText } = contextMenu.value
    closeContextMenu()
    void copy(selectedText || lineText, 'source-line')
  }

  return {
    contextMenu,
    closeContextMenu,
    prepareLineContextMenu,
    handleContextMenuOpenChange,
    handleContextSplit,
    handleContextCopy,
  }
}
