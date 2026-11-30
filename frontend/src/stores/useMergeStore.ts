import { ref } from 'vue'
import { defineStore } from 'pinia'
import { mergeApi } from '@/api/merge'
import { naturalCompareNames } from '@/domain/workbench'
import { t } from '@/lib/i18n'
import { useNoticeStore } from '@/stores/useNoticeStore'
import { useWorkbenchStore } from '@/stores/useWorkbenchStore'
import type { FilePreviewResult, MergeHeadingMode, ScannedFile } from '@/types/merge'
import { moveItem } from '@/utils/list'

export const useMergeStore = defineStore('merge', () => {
  const noticeStore = useNoticeStore()
  const workbenchStore = useWorkbenchStore()

  const files = ref<ScannedFile[]>([])
  const bookName = ref('')
  const headingMode = ref<MergeHeadingMode>('none')
  const blankLinesBetween = ref(2)
  const isScanning = ref(false)
  const isOpening = ref(false)
  const filePreview = ref<FilePreviewResult | null>(null)
  const filePreviewLoading = ref(false)
  let previewSeq = 0

  const addPaths = async (paths: string[]): Promise<void> => {
    if (paths.length === 0) return
    isScanning.value = true
    try {
      const scanned = await mergeApi.scan(paths)
      const existing = new Set(files.value.map((f) => f.path))
      const appended = scanned.filter((item) => !existing.has(item.path))
      files.value = [...files.value, ...appended]
      if (!bookName.value && files.value[0]) {
        bookName.value = files.value[0].name.replace(/\.(txt|md|markdown)$/i, '')
      }
    } catch (err) {
      noticeStore.showError(err, t('merge.notices.scanFailed'))
    } finally {
      isScanning.value = false
    }
  }

  const removeFile = (path: string) => {
    files.value = files.value.filter((item) => item.path !== path)
    if (filePreview.value?.path === path) {
      filePreview.value = null
    }
  }

  const setFileEncoding = async (path: string, charset: string): Promise<boolean> => {
    const prev = files.value.find((item) => item.path === path)
    if (!prev) return false
    const prevEncoding = prev.encoding
    const isPreviewing = filePreview.value?.path === path

    files.value = files.value.map((item) =>
      item.path === path
        ? {
            ...item,
            encoding: { charset, confidence: 1, method: 'manual' },
          }
        : item,
    )
    if (!isPreviewing) return true

    const ok = await previewFile(path, charset)
    if (!ok) {
      files.value = files.value.map((item) =>
        item.path === path ? { ...item, encoding: prevEncoding } : item,
      )
    }
    return ok
  }

  const previewFile = async (path: string, overrideCharset?: string): Promise<boolean> => {
    const item = files.value.find((f) => f.path === path)
    if (!item) return false
    const reqId = ++previewSeq
    filePreviewLoading.value = true
    try {
      const requestedCharset =
        overrideCharset !== undefined
          ? overrideCharset
          : item.encoding.method === 'manual'
            ? item.encoding.charset
            : ''
      const res = await mergeApi.previewFile(item.path, requestedCharset)
      if (reqId !== previewSeq) return false
      filePreview.value = res
      return true
    } catch (err) {
      if (reqId === previewSeq) {
        noticeStore.showError(err, t('merge.notices.previewFailed'))
      }
      return false
    } finally {
      if (reqId === previewSeq) filePreviewLoading.value = false
    }
  }

  const closeFilePreview = () => {
    previewSeq += 1
    filePreview.value = null
    filePreviewLoading.value = false
  }

  const clear = () => {
    files.value = []
    bookName.value = ''
    closeFilePreview()
  }

  const sortNaturally = () => {
    files.value = [...files.value].sort((a, b) => naturalCompareNames(a.name, b.name))
  }

  const reorderFiles = (oldIndex: number, newIndex: number) => {
    files.value = moveItem(files.value, oldIndex, newIndex)
  }

  const importToWorkbench = async (): Promise<string | null> => {
    if (files.value.length === 0) return null
    isOpening.value = true
    try {
      const name =
        bookName.value.trim() || files.value[0]!.name.replace(/\.(txt|md|markdown)$/i, '')
      const state = await mergeApi.importMerged({
        name,
        files: files.value.map((f) => ({
          path: f.path,
          encoding: f.encoding.method === 'manual' ? f.encoding.charset : '',
        })),
        options: {
          name,
          headingMode: headingMode.value,
          blankLinesBetween: blankLinesBetween.value,
        },
      })
      await workbenchStore.refreshBooks()
      const ok = await workbenchStore.openBook(state.book.id)
      return ok ? state.book.id : null
    } catch (err) {
      noticeStore.showError(err, t('merge.notices.openFailed'))
      return null
    } finally {
      isOpening.value = false
    }
  }

  return {
    files,
    bookName,
    headingMode,
    blankLinesBetween,
    isScanning,
    isOpening,
    filePreview,
    filePreviewLoading,
    addPaths,
    removeFile,
    setFileEncoding,
    previewFile,
    closeFilePreview,
    clear,
    sortNaturally,
    reorderFiles,
    importToWorkbench,
  }
})
