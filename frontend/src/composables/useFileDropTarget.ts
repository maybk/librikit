import {
  computed,
  onBeforeUnmount,
  onMounted,
  ref,
  toValue,
  useId,
  watch,
  type MaybeRefOrGetter,
} from 'vue'
import { t } from '@/lib/i18n'
import { useDesktopWindowStore } from '@/stores/useDesktopWindowStore'
import { useNoticeStore } from '@/stores/useNoticeStore'
import { useSystemStore } from '@/stores/useSystemStore'

export interface UseFileDropTargetOptions {
  targetName?: string
  enabled?: MaybeRefOrGetter<boolean>
  multiple?: MaybeRefOrGetter<boolean>
  onDropPaths?: (paths: string[]) => void | Promise<void>
}

const handledDomDropEvents = new WeakSet<DragEvent>()

function hasFilePayload(event: DragEvent): boolean {
  const types = event.dataTransfer?.types
  if (!types || types.length === 0) return true
  return Array.from(types).includes('Files')
}

export function useFileDropTarget(options: UseFileDropTargetOptions) {
  const systemStore = useSystemStore()
  const desktopStore = useDesktopWindowStore()
  const noticeStore = useNoticeStore()
  const fallbackId = useId()
  const targetId = options.targetName ?? fallbackId
  const isDragOver = ref(false)
  let dragDepth = 0
  let revision = 0

  const isEnabled = computed(() => toValue(options.enabled ?? true) && Boolean(options.onDropPaths))

  const resetDragState = () => {
    dragDepth = 0
    isDragOver.value = false
  }

  watch(
    isEnabled,
    () => {
      revision++
      resetDragState()
    },
    { flush: 'sync' },
  )

  const isCurrent = (current: number) => current === revision && isEnabled.value

  let unsubscribe: (() => void) | undefined
  onMounted(() => {
    if (!options.onDropPaths) return
    unsubscribe = systemStore.subscribeDroppedFiles(async (event) => {
      if (!isEnabled.value || event.paths.length === 0) return
      if (event.target && event.target !== targetId) return
      resetDragState()
      const current = ++revision
      const selected = toValue(options.multiple) ? event.paths : event.paths.slice(0, 1)
      try {
        if (isCurrent(current)) await options.onDropPaths?.(selected)
      } catch (err) {
        if (isCurrent(current)) noticeStore.showError(err)
      }
    })
  })

  onBeforeUnmount(() => {
    revision++
    resetDragState()
    unsubscribe?.()
  })

  const onDragenter = (event: DragEvent) => {
    if (!isEnabled.value || !hasFilePayload(event)) return
    event.preventDefault()
    dragDepth++
    isDragOver.value = true
  }

  const onDragover = (event: DragEvent) => {
    if (!isEnabled.value || !hasFilePayload(event)) return
    event.preventDefault()
  }

  const onDragleave = (event: DragEvent) => {
    if (!isEnabled.value) return
    event.preventDefault()
    if (event.relatedTarget === null) {
      const outsideViewport =
        event.clientX <= 0 ||
        event.clientY <= 0 ||
        event.clientX >= window.innerWidth ||
        event.clientY >= window.innerHeight
      if (outsideViewport) resetDragState()
      return
    }
    dragDepth = Math.max(0, dragDepth - 1)
    if (dragDepth === 0) isDragOver.value = false
  }

  const onDrop = async (event: DragEvent) => {
    resetDragState()
    if (!isEnabled.value || handledDomDropEvents.has(event)) return
    // 不调用 stopPropagation：Windows WebView2 下 Wails v3 需在 documentElement 冒泡阶段解析文件路径与清理悬停样式
    event.preventDefault()
    handledDomDropEvents.add(event)
    try {
      const files = Array.from(event.dataTransfer?.files ?? [])
      const filePaths = files
        .map((file) => ('path' in file && typeof file.path === 'string' ? file.path.trim() : ''))
        .filter(Boolean)
      if (filePaths.length > 0 && options.onDropPaths) {
        const selected = toValue(options.multiple) ? filePaths : filePaths.slice(0, 1)
        await options.onDropPaths(selected)
        return
      }
      if (desktopStore.platform === 'web') {
        noticeStore.showInfo(t('workbench.dropUsePicker'))
      }
    } catch (err) {
      noticeStore.showError(err)
    }
  }

  const dropTargetClass = computed(() =>
    [
      'transition-shadow [&.file-drop-target-active]:ring-2 [&.file-drop-target-active]:ring-inset [&.file-drop-target-active]:ring-tone-brand-border [&.file-drop-target-active]:bg-tone-brand-soft/40',
      isDragOver.value && isEnabled.value
        ? 'ring-2 ring-inset ring-tone-brand-border bg-tone-brand-soft/40'
        : '',
    ]
      .filter(Boolean)
      .join(' '),
  )

  const dropTargetAttrs = computed(() => ({
    ...(isEnabled.value
      ? {
          'data-file-drop-target': '',
          'data-librikit-drop-target': targetId,
        }
      : {}),
    onDragenter,
    onDragover,
    onDragleave,
    onDrop,
  }))

  return {
    targetId,
    isDragOver,
    dropTargetClass,
    dropTargetAttrs,
    resetDragState,
  }
}
