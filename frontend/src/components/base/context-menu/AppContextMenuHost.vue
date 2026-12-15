<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { Check } from '@lucide/vue'
import {
  computeContextMenuPosition,
  type ContextMenuPositionResult,
} from '@/components/base/context-menu/position'
import {
  closeContextMenu,
  useActiveContextMenuSession,
} from '@/components/base/context-menu/service'
import type { MenuActionEntry, MenuIconTone } from '@/components/base/context-menu/types'
import { cn } from '@/lib/utils'

const MENU_ITEM_SELECTOR = '[role="menuitem"]:not([data-disabled])'

const session = useActiveContextMenuSession()

const menuRef = ref<HTMLElement | null>(null)
const positioned = ref(false)
const position = ref<ContextMenuPositionResult>({
  x: 0,
  y: 0,
  side: 'right',
  align: 'start',
  transformOrigin: 'left top',
})

const isOpen = computed(() => session.value !== null)

const getViewport = () => ({
  width: typeof window === 'undefined' ? 0 : window.innerWidth,
  height: typeof window === 'undefined' ? 0 : window.innerHeight,
})

const updatePosition = (target: HTMLElement | null = menuRef.value) => {
  const active = session.value
  if (!active || !target) return
  const rect = target.getBoundingClientRect()
  const width = rect.width > 0 ? rect.width : target.offsetWidth
  const height = rect.height > 0 ? rect.height : target.offsetHeight
  const next = computeContextMenuPosition(active.point, { width, height }, getViewport(), {
    offset: active.offset,
    padding: active.collisionPadding,
  })
  position.value = next
  target.style.left = `${next.x}px`
  target.style.top = `${next.y}px`
  target.style.transformOrigin = next.transformOrigin
}

const getEnabledItems = (): HTMLElement[] => {
  const el = menuRef.value
  if (!el) return []
  return Array.from(el.querySelectorAll<HTMLElement>(MENU_ITEM_SELECTOR))
}

const focusItemAt = (items: HTMLElement[], index: number) => {
  const target = items[index]
  if (target) target.focus({ preventScroll: true })
}

const iconClass = (tone: MenuIconTone | undefined): string => {
  if (tone === 'brand') return 'size-3.5 text-tone-brand-fg'
  if (tone === 'muted') return 'size-3.5 text-muted-foreground'
  return 'size-3.5'
}

const handleItemPointerMove = (event: PointerEvent, entry: MenuActionEntry) => {
  if (entry.disabled) return
  if (event.pointerType && event.pointerType !== 'mouse') return
  const target = event.currentTarget
  if (target instanceof HTMLElement && document.activeElement !== target) {
    target.focus({ preventScroll: true })
  }
}

const handleItemClick = (entry: MenuActionEntry) => {
  if (entry.disabled) return
  const currentId = session.value?.id
  const selectEvent = new CustomEvent('select', { cancelable: true })
  entry.onSelect(selectEvent)
  if (!selectEvent.defaultPrevented && session.value?.id === currentId) {
    closeContextMenu({ restoreFocus: false })
  }
}

const handleWindowKeydown = (event: KeyboardEvent) => {
  if (!session.value) return

  if (event.key === 'Escape') {
    event.preventDefault()
    event.stopPropagation()
    closeContextMenu({ restoreFocus: true })
    return
  }

  if (event.key === 'Tab') {
    closeContextMenu({ restoreFocus: false })
    return
  }

  const items = getEnabledItems()
  if (items.length === 0) return

  const active = document.activeElement instanceof HTMLElement ? document.activeElement : null
  const currentIndex = active ? items.indexOf(active) : -1

  if (event.key === 'ArrowDown') {
    event.preventDefault()
    event.stopPropagation()
    const nextIndex = currentIndex < 0 ? 0 : (currentIndex + 1) % items.length
    focusItemAt(items, nextIndex)
    return
  }

  if (event.key === 'ArrowUp') {
    event.preventDefault()
    event.stopPropagation()
    const prevIndex = currentIndex <= 0 ? items.length - 1 : currentIndex - 1
    focusItemAt(items, prevIndex)
    return
  }

  if (event.key === 'Home') {
    event.preventDefault()
    event.stopPropagation()
    focusItemAt(items, 0)
    return
  }

  if (event.key === 'End') {
    event.preventDefault()
    event.stopPropagation()
    focusItemAt(items, items.length - 1)
    return
  }

  if ((event.key === 'Enter' || event.key === ' ') && currentIndex >= 0) {
    event.preventDefault()
    event.stopPropagation()
    items[currentIndex]!.click()
  }
}

const handlePointerLeave = () => {
  const el = menuRef.value
  if (!el) return
  const active = document.activeElement
  if (active instanceof HTMLElement && active !== el && el.contains(active)) {
    el.focus({ preventScroll: true })
  }
}

const handleOutsidePointerDown = (event: PointerEvent) => {
  const target = event.target instanceof Node ? event.target : null
  if (!target || menuRef.value?.contains(target)) return
  closeContextMenu({ restoreFocus: false })
}

const handleWindowScroll = (event: Event) => {
  if (!session.value) return
  if (event.target instanceof Node && menuRef.value?.contains(event.target)) return
  closeContextMenu({ restoreFocus: false })
}

const handleWindowDismiss = () => {
  if (!session.value) return
  closeContextMenu({ restoreFocus: false })
}

// 会话变化时同步复位 positioned，确保新菜单绝不在旧坐标或 (0, 0) 上提前可见或起播入场动画。
watch(
  () => session.value?.id ?? 0,
  () => {
    positioned.value = false
  },
  { flush: 'sync' },
)

// 测量定位完成后同步写入最终坐标与显形样式再执行聚焦；定位前仅用 opacity: 0 隐身并禁动画，避免 visibility: hidden 阻塞聚焦。
watch(
  [() => session.value?.id ?? 0, menuRef],
  ([sessionId, el]) => {
    if (!sessionId || !el) return
    updatePosition(el)
    el.style.removeProperty('opacity')
    el.style.removeProperty('animation')
    positioned.value = true
    el.focus({ preventScroll: true })
  },
  { immediate: true, flush: 'post' },
)

watch(
  [isOpen, menuRef],
  ([open, el], _prev, onCleanup) => {
    if (!open || !el) return

    let observer: ResizeObserver | null = null
    if (typeof ResizeObserver !== 'undefined') {
      observer = new ResizeObserver(() => updatePosition())
      observer.observe(el)
    }

    document.addEventListener('pointerdown', handleOutsidePointerDown, true)
    window.addEventListener('keydown', handleWindowKeydown, true)
    window.addEventListener('scroll', handleWindowScroll, true)
    window.addEventListener('resize', handleWindowDismiss)
    window.addEventListener('blur', handleWindowDismiss)

    onCleanup(() => {
      observer?.disconnect()
      document.removeEventListener('pointerdown', handleOutsidePointerDown, true)
      window.removeEventListener('keydown', handleWindowKeydown, true)
      window.removeEventListener('scroll', handleWindowScroll, true)
      window.removeEventListener('resize', handleWindowDismiss)
      window.removeEventListener('blur', handleWindowDismiss)
    })
  },
  { immediate: true, flush: 'post' },
)

const menuStyle = computed(() => {
  const active = session.value
  const initialX = active ? Math.round(active.point.x + active.offset) : 0
  const initialY = active ? Math.round(active.point.y + active.offset) : 0
  return {
    left: `${positioned.value ? position.value.x : initialX}px`,
    top: `${positioned.value ? position.value.y : initialY}px`,
    transformOrigin: position.value.transformOrigin,
    opacity: positioned.value ? undefined : '0',
    animation: positioned.value ? undefined : 'none',
  }
})
</script>

<template>
  <Teleport to="body">
    <div
      v-if="session"
      :key="session.id"
      ref="menuRef"
      role="menu"
      aria-orientation="vertical"
      tabindex="-1"
      data-slot="context-menu-content"
      data-state="open"
      :data-positioned="positioned ? 'true' : 'false'"
      :data-side="position.side"
      :data-align="position.align"
      :data-testid="session.testId"
      :aria-label="session.ariaLabel"
      :style="menuStyle"
      :class="
        cn(
          'fixed z-50 max-h-[calc(100vh-16px)] min-w-44 max-w-[calc(100vw-16px)] overflow-x-hidden overflow-y-auto rounded-xl bg-popover p-1.5 text-popover-foreground shadow-[var(--shadow-overlay)] duration-75 ease-out outline-none motion-safe:animate-in motion-safe:fade-in-0 motion-safe:zoom-in-95',
          session.class,
        )
      "
      @contextmenu.prevent.stop
      @pointerleave="handlePointerLeave"
    >
      <template v-for="entry in session.entries" :key="entry.key">
        <div
          v-if="entry.type === 'separator'"
          role="separator"
          data-slot="context-menu-separator"
          class="-mx-1.5 my-1 h-px bg-border"
        />
        <div
          v-else-if="entry.type === 'label'"
          data-slot="context-menu-label"
          :class="
            cn(
              'px-2.5 py-1.5 text-micro font-medium text-muted-foreground',
              entry.mono && 'font-mono tabular-nums',
              entry.truncate && 'truncate',
            )
          "
        >
          {{ entry.label }}
        </div>
        <div
          v-else
          role="menuitem"
          tabindex="-1"
          :data-testid="entry.testId"
          :title="entry.title"
          :aria-disabled="entry.disabled ? 'true' : undefined"
          :data-disabled="entry.disabled ? '' : undefined"
          :data-variant="entry.danger ? 'destructive' : 'default'"
          :class="
            cn(
              'relative flex cursor-pointer items-center gap-2 rounded-md px-2.5 py-1.5 text-caption transition-colors outline-none select-none focus:bg-accent focus:text-accent-foreground data-[disabled]:pointer-events-none data-[disabled]:opacity-45 [&_svg]:pointer-events-none [&_svg]:shrink-0 [&_svg:not([class*=size-])]:size-3.5',
              entry.danger &&
                'text-tone-danger-fg focus:bg-tone-danger-soft focus:text-tone-danger-fg',
            )
          "
          @mousedown.prevent
          @pointermove="handleItemPointerMove($event, entry)"
          @click="handleItemClick(entry)"
        >
          <component
            :is="entry.icon"
            v-if="entry.icon"
            :class="iconClass(entry.iconTone)"
            aria-hidden="true"
          />
          <span class="flex-1">{{ entry.label }}</span>
          <Check v-if="entry.checked" class="size-3 text-tone-brand-fg" aria-hidden="true" />
        </div>
      </template>
    </div>
  </Teleport>
</template>
