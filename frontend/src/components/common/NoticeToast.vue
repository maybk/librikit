<script setup lang="ts">
import { computed, ref, type Component } from 'vue'
import { AlertCircle, AlertTriangle, CheckCircle2, Info, X } from '@lucide/vue'
import { storeToRefs } from 'pinia'
import { t } from '@/lib/i18n'
import { useNoticeStore, type NoticeItem } from '@/stores/useNoticeStore'

type NoticeAction = NonNullable<NoticeItem['onAction']>

const noticeStore = useNoticeStore()
const { notices } = storeToRefs(noticeStore)
const { dismiss, pauseTimer, resumeTimer, extendTimer } = noticeStore
const triggeredActions = new Set<NoticeAction>()
const pendingActions = ref<Set<NoticeAction>>(new Set())

const setPending = (action: NoticeAction, pending: boolean) => {
  const next = new Set(pendingActions.value)
  if (pending) {
    next.add(action)
  } else {
    next.delete(action)
  }
  pendingActions.value = next
}

const isSameActiveAction = (id: string, action: NoticeAction) =>
  notices.value.some((n) => n.id === id && n.onAction === action)

const NOTICE_TONE_ICON: Record<NoticeItem['tone'], Component> = {
  success: CheckCircle2,
  error: AlertCircle,
  warn: AlertTriangle,
  info: Info,
}

const NOTICE_TONE_COLOR: Record<NoticeItem['tone'], string> = {
  success: 'text-tone-success-fg',
  error: 'text-tone-danger-fg',
  warn: 'text-tone-warning-fg',
  info: 'text-tone-info-fg',
}

const hasMeaningfulTitle = (item: NoticeItem): boolean => {
  const title = item.title.trim()
  return Boolean(title && title !== item.message.trim())
}

const renderedNotices = computed(() =>
  notices.value.map((item) => ({
    item,
    titled: hasMeaningfulTitle(item),
  })),
)

const triggerAction = (item: NoticeItem) => {
  const action = item.onAction
  if (!action) {
    dismiss(item.id)
    return
  }
  if (triggeredActions.has(action)) return
  triggeredActions.add(action)
  try {
    const result = action()
    if (result && typeof result === 'object' && typeof result.then === 'function') {
      setPending(action, true)
      pauseTimer(item.id, 'action')
      void result.then(
        (resolved) => {
          triggeredActions.delete(action)
          setPending(action, false)
          if (!isSameActiveAction(item.id, action)) return
          if (resolved === false) {
            resumeTimer(item.id, 'action')
            extendTimer(item.id, 2000)
            return
          }
          dismiss(item.id)
        },
        (error) => {
          triggeredActions.delete(action)
          setPending(action, false)
          if (isSameActiveAction(item.id, action)) {
            dismiss(item.id)
          }
          noticeStore.showError(error)
        },
      )
      return
    }
    if (result === false) {
      triggeredActions.delete(action)
      extendTimer(item.id, 2000)
      return
    }
  } catch (error) {
    triggeredActions.delete(action)
    dismiss(item.id)
    noticeStore.showError(error)
    return
  }
  dismiss(item.id)
  triggeredActions.delete(action)
}

const handleFocusOut = (id: string, event: FocusEvent) => {
  const container = event.currentTarget as HTMLElement | null
  const next = event.relatedTarget as Node | null
  if (container && next && container.contains(next)) return
  resumeTimer(id, 'focus')
}
</script>

<template>
  <div class="pointer-events-none fixed right-5 bottom-5 z-100 flex max-w-sm flex-col gap-2">
    <TransitionGroup
      enter-active-class="transition-[translate,opacity] duration-200 ease-out"
      enter-from-class="translate-y-2 opacity-0"
      leave-active-class="pointer-events-none transition-[translate,opacity] duration-150 ease-out"
      leave-to-class="translate-y-1.5 opacity-0"
      move-class="transition-transform duration-200 ease-out"
    >
      <div
        v-for="{ item, titled } in renderedNotices"
        :key="item.id"
        :role="item.tone === 'error' ? 'alert' : 'status'"
        aria-atomic="true"
        data-testid="notice-toast-item"
        class="pointer-events-auto flex max-w-[min(24rem,calc(100vw-2.5rem))] items-start gap-2.5 rounded-xl bg-popover px-4 py-3 text-body text-popover-foreground shadow-[var(--shadow-overlay)]"
        @mouseenter="pauseTimer(item.id, 'hover')"
        @mouseleave="resumeTimer(item.id, 'hover')"
        @focusin="pauseTimer(item.id, 'focus')"
        @focusout="handleFocusOut(item.id, $event)"
      >
        <component
          :is="NOTICE_TONE_ICON[item.tone]"
          :class="['mt-1 size-4 shrink-0', NOTICE_TONE_COLOR[item.tone]]"
          aria-hidden="true"
        />

        <div class="flex min-h-6 min-w-0 flex-1 flex-col justify-center space-y-0.5 py-0.5">
          <p
            v-if="titled"
            data-testid="notice-toast-title"
            class="text-caption leading-5 font-semibold break-words text-foreground"
          >
            {{ item.title }}
          </p>
          <p
            :class="[
              'leading-5 break-words',
              titled
                ? 'text-caption text-muted-foreground'
                : 'text-body font-medium text-foreground',
            ]"
          >
            {{ item.message }}
          </p>
        </div>

        <button
          v-if="item.actionLabel && item.onAction"
          type="button"
          data-testid="notice-action-btn"
          :disabled="pendingActions.has(item.onAction)"
          :aria-busy="pendingActions.has(item.onAction) || undefined"
          class="inline-flex h-6 shrink-0 cursor-pointer items-center justify-center rounded-md bg-tone-brand-soft px-2.5 text-caption leading-none font-semibold text-tone-brand-fg transition-[color,background-color,scale] duration-150 hover:bg-tone-brand-border/50 focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:outline-none active:scale-[0.96] disabled:pointer-events-none disabled:opacity-60"
          @click.stop="triggerAction(item)"
        >
          {{ item.actionLabel }}
        </button>

        <button
          type="button"
          :aria-label="t('common.closeNotice')"
          class="-mr-1 inline-flex size-6 shrink-0 cursor-pointer items-center justify-center rounded-md text-muted-foreground transition-[color,background-color,scale] duration-150 outline-none hover:bg-muted hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/40 active:scale-[0.96]"
          @click="dismiss(item.id)"
        >
          <X class="size-3.5" aria-hidden="true" />
        </button>
      </div>
    </TransitionGroup>
  </div>
</template>
