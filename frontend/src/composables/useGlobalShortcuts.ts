import { onScopeDispose } from 'vue'
import { useEventListener } from '@vueuse/core'
import { useRouter } from 'vue-router'
import { backFromSettings, isNavKey, NAV_ITEMS } from '@/router'
import { useFocusReadingStore } from '@/stores/useFocusReadingStore'
import { useSystemStore } from '@/stores/useSystemStore'
import { useWorkbenchStore } from '@/stores/useWorkbenchStore'
import { hasOpenOverlay, isEditableTarget } from '@/utils/dom'

const PRIMARY_NAV_ITEMS = NAV_ITEMS.filter((item) => item.key !== 'settings')

/** 全局快捷键与托盘导航：`Mod+1..5` 切换主页面、`Mod+,` 打开设置、`Mod+\` 切换工作台右侧步骤栏、设置页 `Escape` 返回。 */
export function useGlobalShortcuts() {
  const router = useRouter()
  const systemStore = useSystemStore()
  const workbenchStore = useWorkbenchStore()
  const focusReadingStore = useFocusReadingStore()

  const navigateToNavKey = (key: string) => {
    if (key === 'workbench') {
      if (router.currentRoute.value.meta.navKey === 'workbench') return
      const bookId = workbenchStore.activeBookId
      void router.push(
        bookId ? { name: 'workbench-book', params: { bookId } } : { name: 'workbench' },
      )
      return
    }
    void router.push({ name: key })
  }

  const handleKeydown = (e: KeyboardEvent) => {
    if (
      e.defaultPrevented ||
      isEditableTarget(e.target) ||
      (typeof document !== 'undefined' && hasOpenOverlay(document))
    ) {
      return
    }

    if (
      e.key === 'Escape' &&
      !e.metaKey &&
      !e.ctrlKey &&
      !e.altKey &&
      !e.shiftKey &&
      router.currentRoute.value.meta.settings
    ) {
      e.preventDefault()
      void backFromSettings()
      return
    }

    if (!(e.metaKey || e.ctrlKey) || e.altKey || e.shiftKey) return

    if (
      (e.code === 'Backslash' || e.key === '\\') &&
      router.currentRoute.value.name === 'workbench-book' &&
      workbenchStore.activeBook &&
      !focusReadingStore.active
    ) {
      e.preventDefault()
      workbenchStore.toggleStepPanel()
      return
    }

    if (e.key === ',') {
      e.preventDefault()
      void router.push({ name: 'settings' })
      return
    }

    const index = Number.parseInt(e.key, 10) - 1
    const item = PRIMARY_NAV_ITEMS[index]
    if (item) {
      e.preventDefault()
      navigateToNavKey(item.key)
    }
  }

  useEventListener(typeof window === 'undefined' ? undefined : window, 'keydown', handleKeydown)

  const stopNavigateEvents = systemStore.subscribeNavigateEvents((view) => {
    if (isNavKey(view)) navigateToNavKey(view)
  })
  onScopeDispose(stopNavigateEvents)
}
