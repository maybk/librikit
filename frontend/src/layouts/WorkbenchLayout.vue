<script setup lang="ts">
import { computed } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import NoticeToast from '@/components/common/NoticeToast.vue'
import PageTitle from '@/components/common/PageTitle.vue'
import { useAppBootstrap } from '@/composables/useAppBootstrap'
import { useGlobalShortcuts } from '@/composables/useGlobalShortcuts'
import AppSidebar from '@/layouts/AppSidebar.vue'
import DesktopChrome from '@/layouts/DesktopChrome.vue'
import WorkbenchChromeTabs from '@/layouts/WorkbenchChromeTabs.vue'
import { t } from '@/lib/i18n'
import { useDesktopWindowStore } from '@/stores/useDesktopWindowStore'
import { useSystemStore } from '@/stores/useSystemStore'
import { useUpdateStore } from '@/stores/useUpdateStore'
import { useWorkbenchStore } from '@/stores/useWorkbenchStore'

useAppBootstrap()

const route = useRoute()
const router = useRouter()
const desktopWin = useDesktopWindowStore()
const systemStore = useSystemStore()
const updateStore = useUpdateStore()
const workbenchStore = useWorkbenchStore()

useGlobalShortcuts()

const isSettings = computed(() => Boolean(route.meta.settings))
const isWorkbench = computed(() => route.meta.navKey === 'workbench')
const isWorkbenchHub = computed(() => route.name === 'workbench')
const hasMacosInset = computed(() => desktopWin.platform === 'macos' && !desktopWin.isFullscreen)
const title = computed(() => (route.meta.titleKey ? t(route.meta.titleKey) : 'LibriKit'))
const parentTitle = computed(() => (isSettings.value ? t('nav.settings') : undefined))

const handleCloseWorkbenchBook = async () => {
  await workbenchStore.closeBook()
  if (route.name === 'workbench-book') {
    await router.push({ name: 'workbench' })
  }
}

const handleSelectActiveBook = () => {
  const bookId = workbenchStore.activeBookId
  if (!bookId) return
  void router.push({ name: 'workbench-book', params: { bookId } })
}
</script>

<template>
  <div
    :data-file-drop-target="isWorkbench ? '' : undefined"
    :data-librikit-drop-target="isWorkbench ? 'workbench' : undefined"
    class="flex h-screen w-screen flex-col overflow-hidden bg-background text-foreground"
  >
    <DesktopChrome
      :platform="desktopWin.platform"
      :title="title"
      :parent-title="parentTitle"
      :is-focused="desktopWin.isFocused"
      :is-maximised="desktopWin.isMaximised"
      :is-fullscreen="desktopWin.isFullscreen"
      :sidebar-collapsed="desktopWin.sidebarCollapsed"
      show-sidebar-toggle
      show-brand
      @minimise="desktopWin.minimise()"
      @toggle-maximise="desktopWin.toggleMaximise()"
      @close="desktopWin.close()"
      @toggle-sidebar="desktopWin.toggleSidebar()"
    >
      <WorkbenchChromeTabs
        v-if="isWorkbench && workbenchStore.activeBook"
        :book-name="workbenchStore.activeBookName"
        :active-view="isWorkbenchHub ? 'hub' : 'session'"
        @select-hub="void router.push({ name: 'workbench' })"
        @select-session="handleSelectActiveBook()"
        @close-session="void handleCloseWorkbenchBook()"
      />
      <PageTitle v-else :title="title" :parent="parentTitle" />
    </DesktopChrome>

    <div class="flex min-h-0 flex-1 overflow-hidden">
      <AppSidebar
        v-if="!isSettings"
        :collapsed="desktopWin.sidebarCollapsed"
        :hide-brand="!hasMacosInset && !desktopWin.sidebarCollapsed"
        :platform="desktopWin.platform"
        :running-task-count="systemStore.runningTaskCount"
        :active-book-id="workbenchStore.activeBookId"
        :has-update="updateStore.hasUpdateBadge"
      />
      <main class="min-w-0 flex-1 overflow-hidden bg-background">
        <RouterView />
      </main>
    </div>

    <NoticeToast />
  </div>
</template>
