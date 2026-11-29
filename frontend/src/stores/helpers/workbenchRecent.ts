import { ref } from 'vue'
import { workbenchApi } from '@/api/workbench'
import type { BookMetadataPatch, RecentFile } from '@/types/workbench'

export function createRecentFilesFlow(onError: (err: unknown) => void) {
  const recentFiles = ref<RecentFile[]>([])

  const setRecentFiles = (items: RecentFile[]) => {
    recentFiles.value = items
  }

  const refreshRecentFiles = async (): Promise<void> => {
    recentFiles.value = await workbenchApi.listRecent().catch(() => recentFiles.value)
  }

  const parseBookFilename = async (path: string): Promise<BookMetadataPatch> => {
    if (!path.trim()) return { name: '', author: '', genre: '' }
    try {
      return await workbenchApi.parseBookFilename(path)
    } catch {
      const base =
        path
          .trim()
          .replace(/[\\/]+$/, '')
          .split(/[\\/]/)
          .pop() ?? ''
      return { name: base.replace(/\.[^.]+$/, '').trim() || base, author: '', genre: '' }
    }
  }

  const addRecentBook = async (path: string, meta: BookMetadataPatch): Promise<boolean> => {
    if (!path.trim() || !meta.name.trim()) return false
    try {
      recentFiles.value = await workbenchApi.addRecentBook(path, meta)
      return true
    } catch (err) {
      onError(err)
      return false
    }
  }

  const updateRecentMetadata = async (path: string, patch: BookMetadataPatch): Promise<boolean> => {
    if (!path.trim() || !patch.name.trim()) return false
    try {
      recentFiles.value = await workbenchApi.updateRecentMetadata(path, patch)
      return true
    } catch (err) {
      onError(err)
      return false
    }
  }

  const removeRecentFile = async (path: string): Promise<void> => {
    if (!path.trim()) return
    try {
      recentFiles.value = await workbenchApi.removeRecent(path)
    } catch (err) {
      onError(err)
    }
  }

  const clearRecentFiles = async (): Promise<void> => {
    if (recentFiles.value.length === 0) return
    try {
      await workbenchApi.clearRecent()
      recentFiles.value = []
    } catch (err) {
      onError(err)
    }
  }

  return {
    recentFiles,
    setRecentFiles,
    refreshRecentFiles,
    parseBookFilename,
    addRecentBook,
    updateRecentMetadata,
    removeRecentFile,
    clearRecentFiles,
  }
}
