import {
  ClipboardPaste,
  Copy,
  Redo2,
  Scissors,
  ScissorsLineDashed,
  TextSelect,
  Undo2,
} from '@lucide/vue'
import { useContextMenu, type MenuEntry } from '@/components/base/context-menu'
import type { ChapterEditorEngine } from '@/components/workbench/chapterEditorEngine'
import { useClipboard } from '@/composables/useClipboard'
import { t } from '@/lib/i18n'

export interface UseChapterEditorContextMenuOptions {
  getEngine: () => ChapterEditorEngine | null
  canSplitLine: (line: number, totalLines: number) => boolean
  onSplit: (payload: { line: number; text: string }) => void
}

/** 编辑区右键菜单采样与数据驱动菜单派发（复用全局桌面单实例右键服务）。 */
export function useChapterEditorContextMenu(options: UseChapterEditorContextMenuOptions) {
  const clipboard = useClipboard()
  const contextMenu = useContextMenu()

  const handleCut = async (engine: ChapterEditorEngine) => {
    const selected = engine.getSelectedText()
    if (!selected) return
    // 仅在剪贴板写入成功且编辑器仍为同一实例时删除选区，避免失败丢字或卸载后误写。
    const copied = await clipboard.writeText(selected)
    if (copied && options.getEngine() === engine) {
      engine.deleteSelectionForCut()
    }
  }

  const handleCopy = async (engine: ChapterEditorEngine) => {
    const selected = engine.getSelectedText()
    if (!selected) return
    await clipboard.writeText(selected)
    if (options.getEngine() === engine) {
      engine.focus()
    }
  }

  const handlePaste = async (engine: ChapterEditorEngine) => {
    const text = await clipboard.readText()
    if (text === null || options.getEngine() !== engine) return
    engine.pasteText(text)
  }

  const openFromEvent = (event: MouseEvent) => {
    const engine = options.getEngine()
    if (!engine) {
      event.preventDefault()
      contextMenu.close()
      return
    }
    const snapshot = engine.prepareContextMenuAt(event.clientX, event.clientY)
    const canSplit = options.canSplitLine(snapshot.line, snapshot.totalLines)
    const hasContent = snapshot.totalLines > 0

    const entries: MenuEntry[] = [
      {
        type: 'label',
        key: 'line-label',
        label: t('workbench.preview.diffLine', { line: String(snapshot.line + 1) }),
        mono: true,
      },
      {
        type: 'item',
        key: 'split',
        label: t('workbench.preview.contextSplitHere'),
        icon: ScissorsLineDashed,
        iconTone: 'brand',
        disabled: !canSplit,
        testId: 'editor-context-split-btn',
        onSelect: () => {
          if (canSplit) options.onSplit({ line: snapshot.line, text: snapshot.lineText })
        },
      },
      { type: 'separator', key: 'sep-clipboard' },
      {
        type: 'item',
        key: 'cut',
        label: t('workbench.editor.contextCut'),
        icon: Scissors,
        iconTone: 'muted',
        disabled: !snapshot.hasSelection,
        testId: 'editor-context-cut-btn',
        onSelect: () => void handleCut(engine),
      },
      {
        type: 'item',
        key: 'copy',
        label: t('workbench.editor.contextCopy'),
        icon: Copy,
        iconTone: 'muted',
        disabled: !snapshot.hasSelection,
        testId: 'editor-context-copy-btn',
        onSelect: () => void handleCopy(engine),
      },
      {
        type: 'item',
        key: 'paste',
        label: t('workbench.editor.contextPaste'),
        icon: ClipboardPaste,
        iconTone: 'muted',
        testId: 'editor-context-paste-btn',
        onSelect: () => void handlePaste(engine),
      },
      { type: 'separator', key: 'sep-history' },
      {
        type: 'item',
        key: 'undo',
        label: t('workbench.editor.contextUndo'),
        icon: Undo2,
        iconTone: 'muted',
        disabled: !snapshot.canUndo,
        testId: 'editor-context-undo-btn',
        onSelect: () => engine.undo(),
      },
      {
        type: 'item',
        key: 'redo',
        label: t('workbench.editor.contextRedo'),
        icon: Redo2,
        iconTone: 'muted',
        disabled: !snapshot.canRedo,
        testId: 'editor-context-redo-btn',
        onSelect: () => engine.redo(),
      },
      {
        type: 'item',
        key: 'select-all',
        label: t('workbench.editor.contextSelectAll'),
        icon: TextSelect,
        iconTone: 'muted',
        disabled: !hasContent,
        testId: 'editor-context-select-all-btn',
        onSelect: () => engine.selectAll(),
      },
    ]

    contextMenu.open(event, entries, {
      ariaLabel: t('workbench.editor.contextMenuAria'),
      testId: 'chapter-editor-context-menu',
    })
  }

  return {
    openFromEvent,
    closeContextMenu: () => contextMenu.close(),
  }
}
