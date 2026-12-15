import { computed, nextTick, onScopeDispose, shallowRef } from 'vue'
import type { ContextMenuPoint } from '@/components/base/context-menu/position'
import type {
  ActiveContextMenuSession,
  CloseContextMenuOptions,
  ContextMenuOpenOptions,
  MenuEntry,
} from '@/components/base/context-menu/types'

const DEFAULT_OFFSET = 2
const DEFAULT_COLLISION_PADDING = 8

const activeSession = shallowRef<ActiveContextMenuSession | null>(null)

let nextSessionId = 0
let previouslyFocused: HTMLElement | null = null

function resolveMenuPoint(event: MouseEvent): ContextMenuPoint {
  if (event.clientX !== 0 || event.clientY !== 0) {
    return { x: event.clientX, y: event.clientY }
  }
  const target =
    event.currentTarget instanceof Element
      ? event.currentTarget
      : event.target instanceof Element
        ? event.target
        : null
  const rect = target?.getBoundingClientRect()
  if (rect && (rect.width > 0 || rect.height > 0)) {
    return { x: rect.left + rect.width / 2, y: rect.top + rect.height / 2 }
  }
  return { x: 0, y: 0 }
}

function capturePreviouslyFocused(): void {
  if (typeof document === 'undefined') return
  const active = document.activeElement
  previouslyFocused = active instanceof HTMLElement ? active : null
}

function restorePreviousFocus(): void {
  const target = previouslyFocused
  previouslyFocused = null
  if (!target) return
  void nextTick(() => {
    if (target.isConnected) {
      target.focus({ preventScroll: true })
    }
  })
}

export function useActiveContextMenuSession() {
  return activeSession
}

export function closeContextMenu(options?: CloseContextMenuOptions): void {
  const prev = activeSession.value
  if (!prev) {
    if (!options?.restoreFocus) previouslyFocused = null
    return
  }
  activeSession.value = null
  prev.onClose?.()
  if (options?.restoreFocus) {
    restorePreviousFocus()
  } else {
    previouslyFocused = null
  }
}

function openForOwner(
  ownerToken: symbol,
  event: MouseEvent,
  entries: readonly MenuEntry[],
  options: ContextMenuOpenOptions = {},
): boolean {
  if (entries.length === 0) {
    closeContextMenu({ restoreFocus: false })
    return false
  }

  // 同步拦截原生右键并阻断冒泡，确保桌面 WebView 不弹原生菜单且隔离 Wails 全局监听器。
  event.preventDefault()
  event.stopPropagation()

  const prev = activeSession.value
  if (!prev) {
    capturePreviouslyFocused()
  }

  activeSession.value = {
    id: ++nextSessionId,
    ownerToken,
    point: resolveMenuPoint(event),
    entries,
    ariaLabel: options.ariaLabel,
    testId: options.testId,
    class: options.class,
    offset: options.offset ?? DEFAULT_OFFSET,
    collisionPadding: options.collisionPadding ?? DEFAULT_COLLISION_PADDING,
    onClose: options.onClose,
  }

  if (prev && prev.ownerToken !== ownerToken) {
    prev.onClose?.()
  }

  return true
}

/** 绑定当前组件作用域的桌面右键菜单服务：自动单实例互斥并在卸载时安全关闭。 */
export function useContextMenu() {
  const ownerToken = Symbol('context-menu-owner')
  const isOpen = computed(() => activeSession.value?.ownerToken === ownerToken)

  const open = (
    event: MouseEvent,
    entries: readonly MenuEntry[],
    options?: ContextMenuOpenOptions,
  ) => openForOwner(ownerToken, event, entries, options)

  const close = (options?: CloseContextMenuOptions) => {
    if (activeSession.value?.ownerToken === ownerToken) {
      closeContextMenu(options)
    }
  }

  onScopeDispose(() => {
    close({ restoreFocus: false })
  })

  return {
    isOpen,
    open,
    close,
  }
}
