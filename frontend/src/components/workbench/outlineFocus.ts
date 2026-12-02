import { nextTick, watch, type Ref } from 'vue'
import type { Virtualizer } from '@tanstack/vue-virtual'
import { findNextDiagnosticChapterId } from '@/domain/workbench'
import type { ChapterEntry, Diagnostic, OutlineRevealRequest } from '@/types/workbench'

export const OUTLINE_SELECT_ATTR = 'data-outline-select'

export interface OutlineKeyContext {
  allChapters: readonly ChapterEntry[]
  visibleChapters: readonly ChapterEntry[]
  diagnostics: readonly Diagnostic[]
  buttonChapterId: string | null
  selectedChapterId: string | null
  selectedChapterIds: readonly string[]
  batchSelectMode: boolean
  showBatchBar: boolean
}

export type OutlineScrollAlign = 'auto' | 'center'

export type OutlineKeyAction =
  | { type: 'select'; id: string; align?: OutlineScrollAlign }
  | { type: 'focus'; id: string }
  | { type: 'range-select'; id: string }
  | { type: 'toggle-multi'; id: string }
  | { type: 'clear-multi' }
  | { type: 'edit'; id: string }
  | { type: 'delete'; targets: readonly string[] }

export function readOutlineSelectId(el: Element | null): string | null {
  return el?.getAttribute(OUTLINE_SELECT_ATTR) ?? null
}

function resolveMoveTarget(
  key: string,
  chapters: readonly ChapterEntry[],
  currentIndex: number,
): ChapterEntry | null {
  switch (key) {
    case 'ArrowDown':
      return chapters[Math.min(chapters.length - 1, Math.max(0, currentIndex + 1))] ?? null
    case 'ArrowUp':
      return chapters[Math.max(0, currentIndex - 1)] ?? null
    case 'Home':
      return chapters[0] ?? null
    case 'End':
      return chapters.at(-1) ?? null
    default:
      return null
  }
}

function resolveMoveAction(
  targetId: string,
  shiftKey: boolean,
  batchSelectMode: boolean,
): OutlineKeyAction {
  if (shiftKey) return { type: 'range-select', id: targetId }
  if (batchSelectMode) return { type: 'focus', id: targetId }
  return { type: 'select', id: targetId }
}

function resolveDeleteTargets(ctx: OutlineKeyContext, activeId: string | null): readonly string[] {
  if (ctx.batchSelectMode) return ctx.selectedChapterIds
  if (ctx.selectedChapterIds.length > 1) return ctx.selectedChapterIds
  if (activeId) return [activeId]
  return []
}

/** 将目录树的键盘事件解析为无副作用的语义动作。 */
export function resolveOutlineKeyAction(
  ev: KeyboardEvent,
  ctx: OutlineKeyContext,
): OutlineKeyAction | null {
  if (ev.altKey || ev.ctrlKey || ev.metaKey) return null

  if (ev.key === 'Escape') {
    if (ev.shiftKey || !ctx.showBatchBar) return null
    return { type: 'clear-multi' }
  }

  if (ctx.visibleChapters.length === 0) return null

  const activeId = ctx.buttonChapterId ?? ctx.selectedChapterId
  const currentIndex = ctx.visibleChapters.findIndex((chapter) => chapter.id === activeId)
  const moveTarget = resolveMoveTarget(ev.key, ctx.visibleChapters, currentIndex)
  if (moveTarget) {
    return resolveMoveAction(moveTarget.id, ev.shiftKey, ctx.batchSelectMode)
  }

  if (ev.key === ' ') {
    if (ev.shiftKey || !activeId) return null
    return { type: 'toggle-multi', id: activeId }
  }

  if (ev.key === 'F2') {
    if (ev.shiftKey || ctx.batchSelectMode || !activeId || currentIndex < 0) return null
    return { type: 'edit', id: activeId }
  }

  if (ev.key === 'Delete' || ev.key === 'Backspace') {
    if (ev.shiftKey) return null
    const targets = resolveDeleteTargets(ctx, activeId)
    if (targets.length === 0) return null
    return { type: 'delete', targets }
  }

  const lowerKey = ev.key.toLowerCase()
  if (lowerKey === 'j' || lowerKey === 'k') {
    const direction = lowerKey === 'j' ? 1 : -1
    const nextId = findNextDiagnosticChapterId(
      ctx.allChapters,
      ctx.diagnostics,
      activeId,
      direction,
    )
    if (!nextId) return null
    return { type: 'select', id: nextId, align: 'center' }
  }

  return null
}

export interface OutlineKeyHandlers {
  selectAndFocus: (id: string, align?: OutlineScrollAlign) => void
  focusRow: (id: string, align?: OutlineScrollAlign) => Promise<void>
  rangeSelect: (id: string) => void
  toggleMulti: (id: string) => void
  clearMulti: () => void
  startEdit: (id: string) => void
  requestDelete: (targets: readonly string[]) => void
}

/** 分发已解析的目录树键盘语义动作。 */
export function dispatchOutlineKeyAction(
  action: OutlineKeyAction,
  repeat: boolean,
  handlers: OutlineKeyHandlers,
) {
  switch (action.type) {
    case 'select':
      handlers.selectAndFocus(action.id, action.align)
      return
    case 'focus':
      void handlers.focusRow(action.id)
      return
    case 'range-select':
      handlers.rangeSelect(action.id)
      void handlers.focusRow(action.id)
      return
    case 'toggle-multi':
      if (!repeat) handlers.toggleMulti(action.id)
      return
    case 'clear-multi':
      handlers.clearMulti()
      return
    case 'edit':
      handlers.startEdit(action.id)
      return
    case 'delete':
      handlers.requestDelete(action.targets)
      return
  }
}

/** 管理虚拟化章节目录的滚动定位、外部显式跳转跟随与键盘焦点恢复。 */
export function useOutlineFocus(
  scrollElement: Readonly<Ref<HTMLElement | null>>,
  virtualizer: Readonly<Ref<Virtualizer<HTMLElement, Element>>>,
  chapters: Readonly<Ref<readonly ChapterEntry[]>>,
  selectChapter: (id: string) => void,
  revealOpts?: {
    allChapters: Readonly<Ref<readonly ChapterEntry[]>>
    selectedChapterId: Readonly<Ref<string | null>>
    revealRequest: Readonly<Ref<OutlineRevealRequest | null>>
    query: Ref<string>
  },
) {
  let focusRequest = 0
  let revealRequestToken = 0
  let lastRevealSeq = 0
  let lastInternalSelectId: string | null = null

  const scrollToChapter = (id: string, align: OutlineScrollAlign = 'auto') => {
    const index = chapters.value.findIndex((chapter) => chapter.id === id)
    if (index < 0) return false
    virtualizer.value.scrollToIndex(index, { align })
    return true
  }

  const focusRow = async (id: string, align: OutlineScrollAlign = 'auto') => {
    const index = chapters.value.findIndex((chapter) => chapter.id === id)
    if (index < 0) return
    const request = ++focusRequest
    virtualizer.value.scrollToIndex(index, { align })
    await nextTick()
    if (request !== focusRequest) return
    const list = scrollElement.value
    const row = list?.querySelector<HTMLElement>(`[${OUTLINE_SELECT_ATTR}="${CSS.escape(id)}"]`)
    const target = row ?? list
    target?.focus({ preventScroll: true })
  }

  const selectAndFocus = (id: string, align: OutlineScrollAlign = 'auto') => {
    lastInternalSelectId = id
    selectChapter(id)
    void focusRow(id, align)
  }

  if (revealOpts) {
    watch(
      [() => revealOpts.revealRequest.value, () => revealOpts.selectedChapterId.value] as const,
      async ([req, nextId], [, prevId]) => {
        if (req && req.seq !== lastRevealSeq) {
          lastRevealSeq = req.seq
          lastInternalSelectId = null
          const token = ++revealRequestToken
          if (
            req.clearSearch &&
            revealOpts.query.value.trim() !== '' &&
            !chapters.value.some((c) => c.id === req.chapterId) &&
            revealOpts.allChapters.value.some((c) => c.id === req.chapterId)
          ) {
            revealOpts.query.value = ''
          }
          await nextTick()
          if (token !== revealRequestToken) return
          scrollToChapter(req.chapterId, req.align)
          return
        }

        if (!nextId || nextId === prevId) return
        if (lastInternalSelectId === nextId) {
          lastInternalSelectId = null
          return
        }
        const token = ++revealRequestToken
        await nextTick()
        if (token !== revealRequestToken || revealOpts.selectedChapterId.value !== nextId) return
        scrollToChapter(nextId, 'auto')
      },
      { flush: 'post' },
    )
  }

  return { focusRow, selectAndFocus }
}

/** 创建目录树容器的键盘事件处理器，集中封装编辑态短路、目标校验与动作派发。 */
export function createOutlineKeydownHandler(opts: {
  scrollRef: Readonly<Ref<HTMLElement | null>>
  isEditing: () => boolean
  getContext: (buttonChapterId: string | null) => OutlineKeyContext
  handlers: OutlineKeyHandlers
}) {
  return (ev: KeyboardEvent) => {
    if (opts.isEditing()) return
    const target = ev.target instanceof HTMLElement ? ev.target : null
    const buttonChapterId = readOutlineSelectId(target)
    if (target !== opts.scrollRef.value && !buttonChapterId) return
    const action = resolveOutlineKeyAction(ev, opts.getContext(buttonChapterId))
    if (!action) return
    ev.preventDefault()
    dispatchOutlineKeyAction(action, ev.repeat, opts.handlers)
  }
}
