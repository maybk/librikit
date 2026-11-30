import { computed, ref, type Ref } from 'vue'
import type { HeadingLevel } from '@/types/recipe'
import type { AttachDirection, ChapterEntry } from '@/types/workbench'

export interface OutlineContextMenuState {
  open: boolean
  chapterId: string | null
  mode: 'single' | 'multi'
  targetIds: string[]
}

/** 管理目录树虚拟列表的单实例右键菜单状态与动作派发，在任意右侧模式下均可触发。 */
export function useOutlineContextMenu(opts: {
  chapters: Readonly<Ref<readonly ChapterEntry[]>>
  selectedChapterIds: Readonly<Ref<readonly string[]>>
  onRename: (chapterId: string) => void
  onViewDiff: (chapterId: string) => void
  onRevert: (chapterId: string) => void
  onAttach: (chapterId: string, dir: AttachDirection) => void
  onSetLevel: (chapterId: string, level: HeadingLevel) => void
  onMerge: () => void
  onDelete: (targets: readonly string[]) => void
}) {
  const contextMenu = ref<OutlineContextMenuState>({
    open: false,
    chapterId: null,
    mode: 'single',
    targetIds: [],
  })

  const closeContextMenu = () => {
    if (contextMenu.value.open || contextMenu.value.chapterId !== null) {
      contextMenu.value = { open: false, chapterId: null, mode: 'single', targetIds: [] }
    }
  }

  const prepareChapterContextMenu = (chapterId: string) => {
    const inMulti =
      opts.selectedChapterIds.value.length >= 2 && opts.selectedChapterIds.value.includes(chapterId)
    contextMenu.value = {
      open: true,
      chapterId,
      mode: inMulti ? 'multi' : 'single',
      targetIds: inMulti ? [...opts.selectedChapterIds.value] : [chapterId],
    }
  }

  const handleContextMenuOpenChange = (open: boolean) => {
    if (!open) closeContextMenu()
    else contextMenu.value = { ...contextMenu.value, open: true }
  }

  const activeContextChapter = computed<ChapterEntry | null>(() => {
    const id = contextMenu.value.chapterId
    return id ? (opts.chapters.value.find((ch) => ch.id === id) ?? null) : null
  })

  const activeContextIndex = computed(() => {
    const id = contextMenu.value.chapterId
    return id ? opts.chapters.value.findIndex((ch) => ch.id === id) : -1
  })

  const handleRename = () => {
    const id = contextMenu.value.chapterId
    closeContextMenu()
    if (id) opts.onRename(id)
  }

  const handleViewDiff = () => {
    const id = contextMenu.value.chapterId
    closeContextMenu()
    if (id) opts.onViewDiff(id)
  }

  const handleRevert = () => {
    const id = contextMenu.value.chapterId
    closeContextMenu()
    if (id) opts.onRevert(id)
  }

  const handleAttach = (dir: AttachDirection) => {
    const id = contextMenu.value.chapterId
    closeContextMenu()
    if (id) opts.onAttach(id, dir)
  }

  const handleSetLevel = (level: HeadingLevel) => {
    const id = contextMenu.value.chapterId
    closeContextMenu()
    if (id) opts.onSetLevel(id, level)
  }

  const handleMerge = () => {
    closeContextMenu()
    opts.onMerge()
  }

  const handleDelete = () => {
    const targets = [...contextMenu.value.targetIds]
    closeContextMenu()
    opts.onDelete(targets)
  }

  return {
    contextMenu,
    activeContextChapter,
    activeContextIndex,
    prepareChapterContextMenu,
    handleContextMenuOpenChange,
    handleRename,
    handleViewDiff,
    handleRevert,
    handleAttach,
    handleSetLevel,
    handleMerge,
    handleDelete,
  }
}
