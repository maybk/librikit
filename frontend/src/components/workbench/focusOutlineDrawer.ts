import { computed, nextTick, onScopeDispose, ref, watch, type Ref } from 'vue'
import { useEventListener } from '@vueuse/core'
import { useVirtualizer, type VirtualItem } from '@tanstack/vue-virtual'
import { formatChapterTitle } from '@/presentation/format'
import type { ChapterEntry } from '@/types/workbench'

const HOVER_OPEN_DELAY_MS = 140
const HOVER_CLOSE_DELAY_MS = 260

export interface FocusOutlineDrawerOptions {
  drawerRef: Ref<HTMLElement | null>
  hotspotRef: Ref<HTMLElement | null>
  scrollRef: Ref<HTMLElement | null>
  getChapters: () => readonly ChapterEntry[]
  getSelectedChapterId: () => string | null
  getHovered: () => boolean
  getPinned: () => boolean
  onSelect: (chapterId: string) => void
  onUpdateHovered: (value: boolean) => void
}

/**
 * 专注阅读左侧目录抽屉的交互状态机：边缘悬停防抖展开/收起、焦点锁定、
 * 外部点击关闭、章节筛选虚拟列表与键盘上下导航。
 */
export function useFocusOutlineDrawer(options: FocusOutlineDrawerOptions) {
  const query = ref('')
  const isFocusedInside = ref(false)
  const pointerInside = ref(false)

  let openTimer: ReturnType<typeof setTimeout> | null = null
  let closeTimer: ReturnType<typeof setTimeout> | null = null

  const clearTimers = () => {
    if (openTimer) {
      clearTimeout(openTimer)
      openTimer = null
    }
    if (closeTimer) {
      clearTimeout(closeTimer)
      closeTimer = null
    }
  }

  onScopeDispose(clearTimers)

  const isOpen = computed(() => options.getPinned() || options.getHovered())

  const filteredChapters = computed(() => {
    const q = query.value.trim().toLowerCase()
    const chapters = options.getChapters()
    return q ? chapters.filter((ch) => formatChapterTitle(ch).toLowerCase().includes(q)) : chapters
  })

  const rowVirtualizer = useVirtualizer(
    computed(() => ({
      count: filteredChapters.value.length,
      getScrollElement: () => options.scrollRef.value,
      estimateSize: () => 36,
      overscan: 10,
    })),
  )

  const virtualRows = computed(() => {
    const rows: Array<{ vRow: VirtualItem; chapter: ChapterEntry }> = []
    for (const vRow of rowVirtualizer.value.getVirtualItems()) {
      const chapter = filteredChapters.value[vRow.index]
      if (chapter) rows.push({ vRow, chapter })
    }
    return rows
  })

  const revealSelectedChapter = () => {
    const selectedId = options.getSelectedChapterId()
    if (!isOpen.value || !selectedId) return
    const idx = filteredChapters.value.findIndex((c) => c.id === selectedId)
    if (idx >= 0) {
      void nextTick(() => {
        rowVirtualizer.value.scrollToIndex(idx, { align: 'center' })
      })
    }
  }

  watch(isOpen, (open) => {
    if (open) revealSelectedChapter()
  })

  watch(
    () => options.getSelectedChapterId(),
    () => {
      if (isOpen.value) revealSelectedChapter()
    },
  )

  const dismissFloating = () => {
    clearTimers()
    pointerInside.value = false
    isFocusedInside.value = false
    options.onUpdateHovered(false)
  }

  // 未钉住悬浮展开时，支持轻点正文任意区域立即收起（且不设遮罩，避免拦住正文滚轮）。
  useEventListener(
    typeof window === 'undefined' ? undefined : window,
    'pointerdown',
    (e: Event) => {
      if (options.getPinned() || !options.getHovered()) return
      const target = e.target
      if (!(target instanceof Node)) return
      if (options.drawerRef.value?.contains(target) || options.hotspotRef.value?.contains(target)) {
        return
      }
      if (target instanceof Element && target.closest('[data-testid="focus-dock-outline"]')) return
      dismissFloating()
    },
  )

  const stepFilteredChapter = (delta: -1 | 1) => {
    const list = filteredChapters.value
    if (list.length === 0) return
    const selectedId = options.getSelectedChapterId()
    const curIdx = selectedId ? list.findIndex((c) => c.id === selectedId) : -1
    const nextIdx =
      curIdx < 0
        ? delta > 0
          ? 0
          : list.length - 1
        : Math.min(list.length - 1, Math.max(0, curIdx + delta))
    const next = list[nextIdx]
    if (next) options.onSelect(next.id)
  }

  const handleDrawerKeydown = (e: KeyboardEvent) => {
    if (e.metaKey || e.ctrlKey || e.altKey || e.isComposing) return
    if (e.key === 'ArrowDown') {
      e.preventDefault()
      stepFilteredChapter(1)
      return
    }
    if (e.key === 'ArrowUp') {
      e.preventDefault()
      stepFilteredChapter(-1)
      return
    }
    if (e.key === 'Enter' && e.target instanceof HTMLInputElement) {
      e.preventDefault()
      const first = filteredChapters.value[0]
      if (first) options.onSelect(first.id)
      return
    }
    if (e.key === 'Escape') {
      if (query.value) {
        e.preventDefault()
        e.stopPropagation()
        query.value = ''
        return
      }
      if (!options.getPinned() && options.getHovered()) {
        e.preventDefault()
        e.stopPropagation()
        dismissFloating()
      }
    }
  }

  const scheduleCloseIfIdle = () => {
    if (options.getPinned() || pointerInside.value || isFocusedInside.value) return
    closeTimer ??= setTimeout(() => {
      closeTimer = null
      if (!options.getPinned() && !pointerInside.value && !isFocusedInside.value) {
        options.onUpdateHovered(false)
      }
    }, HOVER_CLOSE_DELAY_MS)
  }

  const handleZoneEnter = () => {
    pointerInside.value = true
    if (options.getPinned()) return
    if (closeTimer) {
      clearTimeout(closeTimer)
      closeTimer = null
    }
    if (options.getHovered()) return
    openTimer ??= setTimeout(() => {
      openTimer = null
      options.onUpdateHovered(true)
    }, HOVER_OPEN_DELAY_MS)
  }

  const handleZoneLeave = () => {
    pointerInside.value = false
    if (openTimer) {
      clearTimeout(openTimer)
      openTimer = null
    }
    scheduleCloseIfIdle()
  }

  const handleFocusIn = () => {
    isFocusedInside.value = true
    if (closeTimer) {
      clearTimeout(closeTimer)
      closeTimer = null
    }
  }

  const handleFocusOut = (e: FocusEvent) => {
    const container = e.currentTarget as HTMLElement | null
    if (container && e.relatedTarget instanceof Node && container.contains(e.relatedTarget)) return
    isFocusedInside.value = false
    scheduleCloseIfIdle()
  }

  return {
    query,
    isOpen,
    filteredChapters,
    rowVirtualizer,
    virtualRows,
    handleZoneEnter,
    handleZoneLeave,
    handleFocusIn,
    handleFocusOut,
    handleDrawerKeydown,
  }
}
