import { ref, type Ref } from 'vue'
import type { ChapterEntry } from '@/types/workbench'

type DialogActionResult = void | boolean | Promise<void | boolean>

/** 管理目录树批量删章与整章还原的二次确认弹窗状态（供 OutlineDialogs 复用）。 */
export function useOutlineDialogs(opts: {
  chapters: Readonly<Ref<readonly ChapterEntry[]>>
  onDelete: (targets: string[]) => DialogActionResult
  onRevert: (chapterId: string) => DialogActionResult
}) {
  const batchDeleteOpen = ref(false)
  const batchDeleteBusy = ref(false)
  const pendingDeleteIds = ref<string[]>([])
  const revertOpen = ref(false)
  const revertBusy = ref(false)
  const pendingRevertChapter = ref<ChapterEntry | null>(null)

  const requestDelete = (targets: readonly string[]) => {
    const unique = Array.from(new Set(targets))
    if (unique.length === 0 || unique.length >= opts.chapters.value.length) return
    if (unique.length === 1) {
      void opts.onDelete(unique)
      return
    }
    pendingDeleteIds.value = unique
    batchDeleteOpen.value = true
  }

  const confirmBatchDelete = async () => {
    if (batchDeleteBusy.value) return
    const targets = [...pendingDeleteIds.value]
    if (targets.length === 0) {
      batchDeleteOpen.value = false
      return
    }
    batchDeleteBusy.value = true
    try {
      const ok = await opts.onDelete(targets)
      if (ok !== false) {
        pendingDeleteIds.value = []
        batchDeleteOpen.value = false
      }
    } finally {
      batchDeleteBusy.value = false
    }
  }

  const requestRevert = (chapterId: string) => {
    const ch = opts.chapters.value.find((c) => c.id === chapterId) ?? null
    if (!ch || !ch.edited) return
    pendingRevertChapter.value = ch
    revertOpen.value = true
  }

  const confirmRevert = async () => {
    if (revertBusy.value) return
    const target = pendingRevertChapter.value
    if (!target) {
      revertOpen.value = false
      return
    }
    revertBusy.value = true
    try {
      const ok = await opts.onRevert(target.id)
      if (ok !== false) {
        pendingRevertChapter.value = null
        revertOpen.value = false
      }
    } finally {
      revertBusy.value = false
    }
  }

  const cancelBatchDelete = () => {
    if (batchDeleteBusy.value) return
    pendingDeleteIds.value = []
  }

  const cancelRevert = () => {
    if (revertBusy.value) return
    pendingRevertChapter.value = null
  }

  return {
    batchDeleteOpen,
    batchDeleteBusy,
    pendingDeleteIds,
    revertOpen,
    revertBusy,
    pendingRevertChapter,
    requestDelete,
    confirmBatchDelete,
    cancelBatchDelete,
    requestRevert,
    confirmRevert,
    cancelRevert,
  }
}
