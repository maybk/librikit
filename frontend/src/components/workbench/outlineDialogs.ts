import { ref, type Ref } from 'vue'
import type { ChapterEntry } from '@/types/workbench'

/** 管理目录树批量删章与整章还原的二次确认弹窗状态（供 OutlineDialogs 复用）。 */
export function useOutlineDialogs(opts: {
  chapters: Readonly<Ref<readonly ChapterEntry[]>>
  onDelete: (targets: string[]) => void
  onRevert: (chapterId: string) => void
}) {
  const batchDeleteOpen = ref(false)
  const pendingDeleteIds = ref<string[]>([])
  const revertOpen = ref(false)
  const pendingRevertChapter = ref<ChapterEntry | null>(null)

  const requestDelete = (targets: readonly string[]) => {
    const unique = Array.from(new Set(targets))
    if (unique.length === 0 || unique.length >= opts.chapters.value.length) return
    if (unique.length === 1) {
      opts.onDelete(unique)
      return
    }
    pendingDeleteIds.value = unique
    batchDeleteOpen.value = true
  }

  const confirmBatchDelete = () => {
    const targets = [...pendingDeleteIds.value]
    pendingDeleteIds.value = []
    batchDeleteOpen.value = false
    if (targets.length > 0) opts.onDelete(targets)
  }

  const requestRevert = (chapterId: string) => {
    const ch = opts.chapters.value.find((c) => c.id === chapterId) ?? null
    if (!ch || !ch.edited) return
    pendingRevertChapter.value = ch
    revertOpen.value = true
  }

  const confirmRevert = () => {
    const target = pendingRevertChapter.value
    pendingRevertChapter.value = null
    revertOpen.value = false
    if (target) opts.onRevert(target.id)
  }

  return {
    batchDeleteOpen,
    pendingDeleteIds,
    revertOpen,
    pendingRevertChapter,
    requestDelete,
    confirmBatchDelete,
    requestRevert,
    confirmRevert,
  }
}
