import type { Ref } from 'vue'
import { workbenchApi } from '@/api/workbench'
import { readUserError } from '@/domain/error'
import { t } from '@/lib/i18n'
import { formatCount } from '@/presentation/format'
import type { ChapterDiffFlow } from '@/stores/helpers/workbenchDiff'
import {
  evictChapterEditorCacheForBook,
  type ChapterEditorFlow,
} from '@/stores/helpers/workbenchEditor'
import type { ChapterPreviewFlow } from '@/stores/helpers/workbenchPreview'
import type { WorkbenchRuntimeState } from '@/stores/helpers/workbenchState'
import type { BookReplaceRequest, BookReplaceResult, BookSearchMatch } from '@/types/search'

export const BOOK_REPLACE_NOTICE_KEY = 'book-replace'

export interface BookReplaceCallbacks {
  flushPendingEdit?: () => Promise<boolean>
  onBookReplaced?: (bookId: string, res: BookReplaceResult) => void
  onError?: (err: unknown) => void
  onInfo?: (message: string, options?: { replaceKey?: string }) => void
  onSuccess?: (message: string, options?: { replaceKey?: string }) => void
}

/** 原子同步全书替换后的书库状态、缓存、当前阅读/编辑视图与输出计划。 */
export function applyBookReplaceResult(
  state: WorkbenchRuntimeState,
  preview: ChapterPreviewFlow,
  editor: ChapterEditorFlow,
  diff: ChapterDiffFlow,
  bookId: string,
  res: BookReplaceResult,
): void {
  preview.invalidateCache()
  evictChapterEditorCacheForBook(bookId)
  diff.closeChapterDiff()
  state.acceptBookState(res.state, true)
  const chId = state.selectedChapterId.value
  if (chId && res.changedChapterIds.includes(chId)) {
    if (editor.contentMode.value === 'edit') {
      void editor.loadChapterForEdit(chId, true)
    } else {
      void preview.loadChapterPreview(chId, { force: true })
    }
  }
  preview.markCleanStale()
  void preview.recomputePlan()
}

function formatReplaceSuccessMessage(
  scope: BookReplaceRequest['scope'],
  res: BookReplaceResult,
): string {
  let msg: string
  if (scope === 'all') {
    msg = t('workbench.search.replacedAllNotice', {
      chapters: formatCount(res.replacedChapters),
      matches: formatCount(res.replacedMatches),
    })
  } else if (scope === 'chapter') {
    msg = t('workbench.search.replacedChapterNotice', {
      matches: formatCount(res.replacedMatches),
    })
  } else {
    msg = t('workbench.search.replacedMatchNotice')
  }
  if (res.skippedEmptyTitles > 0) {
    msg += t('workbench.search.replacedSkippedEmptyTitles', {
      count: formatCount(res.skippedEmptyTitles),
    })
  }
  return msg
}

/** 执行全书 / 单章 / 单条替换并同步视图状态与单槽位提示。 */
export async function executeBookReplace(
  state: WorkbenchRuntimeState,
  replacing: Ref<boolean>,
  req: BookReplaceRequest,
  refreshSearch: () => Promise<void>,
  callbacks: BookReplaceCallbacks,
): Promise<boolean> {
  const bookId = state.bookState.value?.book.id
  if (!bookId || !req.query || replacing.value) return false

  if (callbacks.flushPendingEdit) {
    const flushed = await callbacks.flushPendingEdit()
    if (!flushed || !state.isCurrent(bookId)) return false
  }

  replacing.value = true
  try {
    const res = await workbenchApi.replaceBook(bookId, req)
    if (!state.isCurrent(bookId)) return false

    if (res.changedChapterIds.length > 0) {
      callbacks.onBookReplaced?.(bookId, res)
    }
    await refreshSearch()
    if (!state.isCurrent(bookId)) return false

    if (res.replacedMatches === 0) {
      const suffix =
        res.skippedEmptyTitles > 0
          ? t('workbench.search.replacedSkippedEmptyTitles', {
              count: formatCount(res.skippedEmptyTitles),
            })
          : ''
      callbacks.onInfo?.(`${t('workbench.search.replaceNoChanges')}${suffix}`, {
        replaceKey: BOOK_REPLACE_NOTICE_KEY,
      })
      return true
    }

    callbacks.onSuccess?.(formatReplaceSuccessMessage(req.scope, res), {
      replaceKey: BOOK_REPLACE_NOTICE_KEY,
    })
    return true
  } catch (err) {
    if (!state.isCurrent(bookId)) return false
    const parsed = readUserError(err)
    if (parsed?.code === 'canceled') return false
    if (parsed?.code === 'book.revision_conflict') {
      await refreshSearch()
      callbacks.onInfo?.(t('workbench.search.replaceConflictNotice'), {
        replaceKey: BOOK_REPLACE_NOTICE_KEY,
      })
      return false
    }
    callbacks.onError?.(err)
    return false
  } finally {
    replacing.value = false
  }
}

export function createBookReplaceActions(
  state: WorkbenchRuntimeState,
  deps: {
    query: Ref<string>
    replaceText: Ref<string>
    matchCase: Ref<boolean>
    regex: Ref<boolean>
    replacing: Ref<boolean>
    getBookRevision: () => number | undefined
    refreshSearch: () => Promise<void>
    callbacks: BookReplaceCallbacks
  },
) {
  const run = (req: BookReplaceRequest) =>
    executeBookReplace(state, deps.replacing, req, deps.refreshSearch, deps.callbacks)

  return {
    replaceAllInBook: (): Promise<boolean> =>
      run({
        scope: 'all',
        query: deps.query.value,
        replacement: deps.replaceText.value,
        matchCase: deps.matchCase.value,
        regex: deps.regex.value,
      }),
    replaceInChapter: (chapterId: string): Promise<boolean> =>
      run({
        scope: 'chapter',
        query: deps.query.value,
        replacement: deps.replaceText.value,
        matchCase: deps.matchCase.value,
        regex: deps.regex.value,
        chapterId,
      }),
    replaceSingleMatch: (match: BookSearchMatch): Promise<boolean> =>
      run({
        scope: 'match',
        query: deps.query.value,
        replacement: deps.replaceText.value,
        matchCase: deps.matchCase.value,
        regex: deps.regex.value,
        chapterId: match.chapterId,
        line: match.line,
        inTitle: match.inTitle,
        matchCol: match.matchCol,
        expectedRevision: deps.getBookRevision(),
      }),
  }
}
