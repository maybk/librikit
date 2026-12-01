import { onScopeDispose, ref } from 'vue'
import { defineStore } from 'pinia'
import { resolveErrorNotice } from '@/presentation/error'

export type NoticeTone = 'success' | 'info' | 'warn' | 'error'

export interface NoticeOptions {
  title?: string
  long?: boolean
  duration?: number
  replaceKey?: string
  actionLabel?: string
  onAction?: () => false | void | Promise<false | void>
}

export interface NoticeItem {
  id: string
  tone: NoticeTone
  title: string
  message: string
  duration: number
  replaceKey?: string
  actionLabel?: string
  onAction?: () => false | void | Promise<false | void>
}

export type NoticePauseReason = 'hover' | 'focus' | 'action'

interface NoticeTimerState {
  timer?: ReturnType<typeof setTimeout>
  remaining: number
  startedAt: number
  pauseReasons: Set<NoticePauseReason>
}

const SHORT_DURATION_MS = 2800
const LONG_DURATION_MS = 4800
const ACTION_DURATION_MS = 7000
const RESUME_GRACE_MS = 400
const MAX_NOTICES = 3
let noticeSeq = 0

export const useNoticeStore = defineStore('notice', () => {
  const notices = ref<NoticeItem[]>([])
  const message = ref('')
  const timers = new Map<string, NoticeTimerState>()

  const clearTimer = (id: string) => {
    const entry = timers.get(id)
    if (entry?.timer) {
      clearTimeout(entry.timer)
    }
    timers.delete(id)
  }

  const scheduleTimer = (
    id: string,
    durationMs: number,
    pauseReasons: Set<NoticePauseReason> = new Set(),
  ) => {
    if (durationMs <= 0) return
    const existing = timers.get(id)
    if (existing?.timer) {
      clearTimeout(existing.timer)
    }
    const timer = pauseReasons.size === 0 ? setTimeout(() => dismiss(id), durationMs) : undefined
    timers.set(id, {
      timer,
      remaining: durationMs,
      startedAt: Date.now(),
      pauseReasons,
    })
  }

  const pauseTimer = (id: string, reason: NoticePauseReason = 'hover') => {
    const entry = timers.get(id)
    if (!entry) return
    const wasPaused = entry.pauseReasons.size > 0
    entry.pauseReasons.add(reason)
    if (wasPaused) return
    if (entry.timer) {
      clearTimeout(entry.timer)
      entry.timer = undefined
    }
    const elapsed = Math.max(0, Date.now() - entry.startedAt)
    entry.remaining = Math.max(RESUME_GRACE_MS, entry.remaining - elapsed)
  }

  const resumeTimer = (id: string, reason: NoticePauseReason = 'hover') => {
    const entry = timers.get(id)
    if (!entry) return
    entry.pauseReasons.delete(reason)
    if (entry.pauseReasons.size > 0 || entry.timer) return
    if (!notices.value.some((item) => item.id === id)) {
      timers.delete(id)
      return
    }
    scheduleTimer(id, entry.remaining, entry.pauseReasons)
  }

  const extendTimer = (id: string, minRemainingMs: number) => {
    const entry = timers.get(id)
    if (!entry || minRemainingMs <= 0) return
    if (entry.pauseReasons.size > 0) {
      entry.remaining = Math.max(entry.remaining, minRemainingMs)
      return
    }
    const elapsed = Math.max(0, Date.now() - entry.startedAt)
    const nextRemaining = Math.max(entry.remaining - elapsed, minRemainingMs)
    scheduleTimer(id, nextRemaining, entry.pauseReasons)
  }

  const dismiss = (id?: string) => {
    if (!id) {
      for (const entry of timers.values()) {
        if (entry.timer) clearTimeout(entry.timer)
      }
      timers.clear()
      notices.value = []
      message.value = ''
      return
    }
    clearTimer(id)
    notices.value = notices.value.filter((item) => item.id !== id)
    message.value = notices.value[0]?.message ?? ''
  }

  const dismissByKey = (replaceKey: string) => {
    if (!replaceKey) return
    let removed = false
    const remaining: NoticeItem[] = []
    for (const item of notices.value) {
      if (item.replaceKey === replaceKey) {
        clearTimer(item.id)
        removed = true
      } else {
        remaining.push(item)
      }
    }
    if (!removed) return
    notices.value = remaining
    message.value = remaining[0]?.message ?? ''
  }

  const push = (tone: NoticeTone, text: string, titleOrOptions: string | NoticeOptions = '') => {
    const cleanText = text.trim()
    if (!cleanText) return
    const opts: NoticeOptions =
      typeof titleOrOptions === 'string' ? { title: titleOrOptions } : titleOrOptions
    const nextTitle = opts.title ?? ''
    const duration =
      opts.duration !== undefined
        ? opts.duration
        : opts.onAction
          ? ACTION_DURATION_MS
          : opts.long || tone === 'error' || tone === 'warn'
            ? LONG_DURATION_MS
            : SHORT_DURATION_MS

    if (opts.replaceKey) {
      const existingIndex = notices.value.findIndex((item) => item.replaceKey === opts.replaceKey)
      if (existingIndex >= 0) {
        const existing = notices.value[existingIndex]!
        const pauseReasons = new Set(timers.get(existing.id)?.pauseReasons ?? [])
        pauseReasons.delete('action')
        clearTimer(existing.id)
        const updated: NoticeItem = {
          id: existing.id,
          tone,
          title: nextTitle,
          message: cleanText,
          duration,
          replaceKey: opts.replaceKey,
          actionLabel: opts.actionLabel,
          onAction: opts.onAction,
        }
        const rest = notices.value.filter((item) => item.id !== existing.id)
        notices.value = [updated, ...rest]
        message.value = cleanText
        if (duration > 0) {
          scheduleTimer(updated.id, duration, pauseReasons)
        }
        return
      }
    } else if (!opts.onAction) {
      for (const existing of notices.value) {
        if (
          !existing.onAction &&
          existing.message === cleanText &&
          existing.tone === tone &&
          existing.title === nextTitle
        ) {
          dismiss(existing.id)
        }
      }
    }
    const id = `notice-${++noticeSeq}`
    const item: NoticeItem = {
      id,
      tone,
      title: nextTitle,
      message: cleanText,
      duration,
      replaceKey: opts.replaceKey,
      actionLabel: opts.actionLabel,
      onAction: opts.onAction,
    }
    const next = [item, ...notices.value]
    while (next.length > MAX_NOTICES) {
      // 优先淘汰最旧的无操作通知，避免带撤销按钮的通知被后台提示静默挤出。
      let evictIndex = -1
      for (let i = next.length - 1; i >= 1; i -= 1) {
        if (!next[i]?.onAction) {
          evictIndex = i
          break
        }
      }
      if (evictIndex < 0) evictIndex = next.length - 1
      const [evicted] = next.splice(evictIndex, 1)
      if (evicted) clearTimer(evicted.id)
    }
    notices.value = next
    message.value = cleanText
    if (duration > 0) {
      scheduleTimer(id, duration)
    }
  }

  const showError = (err: unknown, titleOrOptions: string | NoticeOptions = '') => {
    const opts: NoticeOptions =
      typeof titleOrOptions === 'string' ? { title: titleOrOptions } : titleOrOptions
    const notice = resolveErrorNotice(err, opts.title ?? '')
    push('error', notice.message, { ...opts, title: notice.title })
  }

  const showSuccess = (text: string, titleOrOptions: string | NoticeOptions = '') => {
    push('success', text, titleOrOptions)
  }

  const showInfo = (text: string, titleOrOptions: string | NoticeOptions = '') => {
    push('info', text, titleOrOptions)
  }

  const showWarn = (text: string, titleOrOptions: string | NoticeOptions = '') => {
    push('warn', text, titleOrOptions)
  }

  onScopeDispose(() => {
    for (const entry of timers.values()) {
      if (entry.timer) clearTimeout(entry.timer)
    }
    timers.clear()
  })

  return {
    notices,
    message,
    push,
    showError,
    showSuccess,
    showInfo,
    showWarn,
    pauseTimer,
    resumeTimer,
    extendTimer,
    dismiss,
    dismissByKey,
  }
})
