import { ref } from 'vue'
import { workbenchApi } from '@/api/workbench'
import { t } from '@/lib/i18n'
import type {
  BookManifest,
  BookMetadataPatch,
  BookState,
  BookSummary,
  ImportPathsResult,
} from '@/types/workbench'

export function toSummaryFromManifest(book: BookManifest): BookSummary {
  return {
    id: book.id,
    revision: book.revision,
    name: book.name,
    author: book.author,
    genre: book.genre,
    format: book.source.format,
    isMerged: book.source.isMerged,
    encoding: book.source.encoding.charset,
    chapters: book.stats.chapters,
    trashedChapters: book.stats.trashedChapters,
    runes: book.stats.runes,
    bytes: book.stats.bytes,
    editedChapters: book.stats.editedChapters,
    diagnosticsCount: book.diagnostics.length,
    hasErrors: book.diagnostics.some((d) => d.severity === 'error'),
    originPath: book.source.originPath,
    createdAt: book.createdAt,
    updatedAt: book.updatedAt,
    lastOpenedAt: book.lastOpenedAt,
  }
}

export function createLibraryFlow(opts: {
  onError: (err: unknown, fallback?: string) => void
  onInfo: (message: string) => void
  onSuccess: (message: string) => void
}) {
  const books = ref<BookSummary[]>([])
  const isImporting = ref(false)
  const isDeletingBook = ref(false)

  const setBooks = (list: BookSummary[]) => {
    books.value = list
  }

  const upsertBookFromManifest = (manifest: BookManifest) => {
    const summary = toSummaryFromManifest(manifest)
    const idx = books.value.findIndex((b) => b.id === summary.id)
    if (idx >= 0) {
      books.value = books.value.map((b) => (b.id === summary.id ? summary : b))
    } else {
      books.value = [summary, ...books.value]
    }
  }

  const refreshBooks = async (): Promise<void> => {
    try {
      books.value = await workbenchApi.listBooks()
    } catch (err) {
      opts.onError(err)
    }
  }

  const parseBookFilename = async (path: string): Promise<BookMetadataPatch> => {
    try {
      return await workbenchApi.parseBookFilename(path)
    } catch {
      return { name: '', author: '', genre: '' }
    }
  }

  const importBook = async (
    path: string,
    meta: BookMetadataPatch,
    encoding = '',
  ): Promise<BookState | null> => {
    isImporting.value = true
    try {
      const state = await workbenchApi.importBook(path, meta, encoding)
      upsertBookFromManifest(state.book)
      opts.onSuccess(t('workbench.bookDialog.addedNotice'))
      return state
    } catch (err) {
      opts.onError(err)
      return null
    } finally {
      isImporting.value = false
    }
  }

  const importBookPaths = async (paths: string[]): Promise<ImportPathsResult | null> => {
    if (paths.length === 0) return null
    isImporting.value = true
    try {
      const res = await workbenchApi.importBookPaths(paths)
      await refreshBooks()
      if (res.imported.length > 0 && res.failed.length === 0) {
        opts.onSuccess(t('workbench.notices.importedBooks', { count: String(res.imported.length) }))
      } else if (res.imported.length > 0 && res.failed.length > 0) {
        opts.onInfo(
          t('workbench.notices.importedBooksPartial', {
            imported: String(res.imported.length),
            failed: String(res.failed.length),
          }),
        )
      } else if (res.failed.length > 0) {
        opts.onError(res.failed[0]!.error, t('workbench.notices.importFailed'))
      }
      return res
    } catch (err) {
      opts.onError(err, t('workbench.notices.importFailed'))
      return null
    } finally {
      isImporting.value = false
    }
  }

  const updateBookMeta = async (
    bookId: string,
    patch: BookMetadataPatch,
  ): Promise<BookManifest | null> => {
    try {
      const manifest = await workbenchApi.updateBookMeta(bookId, patch)
      upsertBookFromManifest(manifest)
      opts.onSuccess(t('workbench.bookDialog.updatedNotice'))
      return manifest
    } catch (err) {
      opts.onError(err)
      return null
    }
  }

  const deleteBook = async (bookId: string): Promise<boolean> => {
    isDeletingBook.value = true
    try {
      await workbenchApi.deleteBook(bookId)
      books.value = books.value.filter((b) => b.id !== bookId)
      opts.onSuccess(t('workbench.notices.bookDeleted'))
      return true
    } catch (err) {
      opts.onError(err)
      return false
    } finally {
      isDeletingBook.value = false
    }
  }

  return {
    books,
    isImporting,
    isDeletingBook,
    setBooks,
    upsertBookFromManifest,
    refreshBooks,
    parseBookFilename,
    importBook,
    importBookPaths,
    updateBookMeta,
    deleteBook,
  }
}
