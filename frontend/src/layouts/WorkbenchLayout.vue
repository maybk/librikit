<script setup lang="ts">
import { computed, onScopeDispose, watch, watchEffect } from 'vue'
import { ChevronLeft, ChevronRight, Maximize2, Minimize2 } from '@lucide/vue'
import { useRoute, useRouter } from 'vue-router'
import AppButton from '@/components/base/button/AppButton.vue'
import { AppContextMenuHost } from '@/components/base/context-menu'
import NoticeToast from '@/components/common/NoticeToast.vue'
import PageTitle from '@/components/common/PageTitle.vue'
import FocusReadingChrome from '@/components/workbench/FocusReadingChrome.vue'
import { useAppBootstrap } from '@/composables/useAppBootstrap'
import {
  enterFocusReadingMode,
  exitFocusReadingMode,
  formatFocusShortcutLabel,
} from '@/composables/useFocusReadingSession'
import { useGlobalShortcuts } from '@/composables/useGlobalShortcuts'
import { resolveReadingThemeScheme } from '@/constants/reading'
import AppSidebar from '@/layouts/AppSidebar.vue'
import DesktopChrome from '@/layouts/DesktopChrome.vue'
import WorkbenchChromeTabs from '@/layouts/WorkbenchChromeTabs.vue'
import { t } from '@/lib/i18n'
import { useDesktopWindowStore } from '@/stores/useDesktopWindowStore'
import { useFocusReadingStore } from '@/stores/useFocusReadingStore'
import { useSettingsStore } from '@/stores/useSettingsStore'
import { useSystemStore } from '@/stores/useSystemStore'
import { useUpdateStore } from '@/stores/useUpdateStore'
import { useWorkbenchStore } from '@/stores/useWorkbenchStore'

useAppBootstrap()

const route = useRoute()
const router = useRouter()
const desktopWin = useDesktopWindowStore()
const focusReadingStore = useFocusReadingStore()
const settingsStore = useSettingsStore()
const systemStore = useSystemStore()
const updateStore = useUpdateStore()
const workbenchStore = useWorkbenchStore()

useGlobalShortcuts()

const isSettings = computed(() => Boolean(route.meta.settings))
const isWorkbench = computed(() => route.meta.navKey === 'workbench')
const isWorkbenchHub = computed(() => route.name === 'workbench')
const isWorkbenchBookSession = computed(
  () => route.name === 'workbench-book' && Boolean(workbenchStore.activeBook),
)
const isFocusReading = computed(() => isWorkbenchBookSession.value && focusReadingStore.active)
const enterFocusTitle = computed(
  () =>
    `${t('workbench.preview.enterFocusReading')} (${formatFocusShortcutLabel(desktopWin.platform)})`,
)
const focusReadingTheme = computed(() => {
  if (!isFocusReading.value) return undefined
  const theme = settingsStore.settings.reading.theme
  return theme === 'system' ? undefined : theme
})
const focusReadingScheme = computed(() =>
  focusReadingTheme.value ? resolveReadingThemeScheme(focusReadingTheme.value) : undefined,
)

// 将专注阅读主题同步到根 html，确保 body 下 Portal 渲染的右键菜单、拆章弹窗与 Tooltip 全链条融色。
const clearRootReadingTheme = () => {
  if (typeof document === 'undefined') return
  document.documentElement.removeAttribute('data-reading-theme')
  document.documentElement.removeAttribute('data-reading-scheme')
}

watchEffect(() => {
  if (typeof document === 'undefined') return
  const theme = focusReadingTheme.value
  const scheme = focusReadingScheme.value
  if (theme) {
    document.documentElement.setAttribute('data-reading-theme', theme)
    if (scheme) document.documentElement.setAttribute('data-reading-scheme', scheme)
    else document.documentElement.removeAttribute('data-reading-scheme')
  } else {
    clearRootReadingTheme()
  }
})

onScopeDispose(clearRootReadingTheme)
const hasMacosInset = computed(() => desktopWin.platform === 'macos' && !desktopWin.isFullscreen)
const title = computed(() => (route.meta.titleKey ? t(route.meta.titleKey) : 'LibriKit'))
const parentTitle = computed(() => (isSettings.value ? t('nav.settings') : undefined))

const selectedChapterIndex = computed(() => {
  const id = workbenchStore.selectedChapterId
  return id ? workbenchStore.chapters.findIndex((c) => c.id === id) : -1
})
const canPrevChapter = computed(() => selectedChapterIndex.value > 0)
const canNextChapter = computed(
  () =>
    selectedChapterIndex.value >= 0 &&
    selectedChapterIndex.value < workbenchStore.chapters.length - 1,
)

watch(
  () => [route.name, workbenchStore.activeBookId] as const,
  ([routeName, bookId]) => {
    if (focusReadingStore.active && (routeName !== 'workbench-book' || !bookId)) {
      exitFocusReadingMode()
    }
  },
)

const handleCloseWorkbenchBook = async () => {
  exitFocusReadingMode()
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
    :data-focus-reading="isFocusReading ? 'true' : undefined"
    class="reading-theme-surface flex h-screen w-screen flex-col overflow-hidden bg-background text-foreground"
  >
    <DesktopChrome
      :platform="desktopWin.platform"
      :title="title"
      :parent-title="parentTitle"
      :is-focused="desktopWin.isFocused"
      :is-maximised="desktopWin.isMaximised"
      :is-fullscreen="desktopWin.isFullscreen"
      :sidebar-collapsed="desktopWin.sidebarCollapsed"
      :show-sidebar-toggle="!isFocusReading"
      :show-brand="!isFocusReading"
      @minimise="desktopWin.minimise()"
      @toggle-maximise="desktopWin.toggleMaximise()"
      @close="desktopWin.close()"
      @toggle-sidebar="desktopWin.toggleSidebar()"
    >
      <FocusReadingChrome
        v-if="isFocusReading && workbenchStore.activeBook"
        :book-name="workbenchStore.activeBookName"
        :chapter="workbenchStore.selectedChapter"
        :chapter-index="selectedChapterIndex"
        :total-chapters="workbenchStore.chapters.length"
      />
      <WorkbenchChromeTabs
        v-else-if="isWorkbench && workbenchStore.activeBook"
        :book-name="workbenchStore.activeBookName"
        :active-view="isWorkbenchHub ? 'hub' : 'session'"
        @select-hub="void router.push({ name: 'workbench' })"
        @select-session="handleSelectActiveBook()"
        @close-session="void handleCloseWorkbenchBook()"
      />
      <PageTitle v-else :title="title" :parent="parentTitle" />

      <template v-if="isWorkbenchBookSession" #actions>
        <div v-if="isFocusReading" class="flex items-center gap-1">
          <AppButton
            type="button"
            variant="ghost"
            size="icon-xs"
            :disabled="!canPrevChapter"
            :aria-label="t('workbench.preview.prevChapterAria')"
            :title="t('workbench.preview.prevChapterAria')"
            data-testid="focus-chrome-prev-chapter"
            @click="workbenchStore.selectAdjacentChapter(-1)"
          >
            <ChevronLeft class="size-3.5" aria-hidden="true" />
          </AppButton>
          <AppButton
            type="button"
            variant="ghost"
            size="icon-xs"
            :disabled="!canNextChapter"
            :aria-label="t('workbench.preview.nextChapterAria')"
            :title="t('workbench.preview.nextChapterAria')"
            data-testid="focus-chrome-next-chapter"
            @click="workbenchStore.selectAdjacentChapter(1)"
          >
            <ChevronRight class="size-3.5" aria-hidden="true" />
          </AppButton>
          <AppButton
            type="button"
            variant="ghost"
            size="xs"
            data-testid="focus-chrome-exit"
            class="ml-1 text-muted-foreground hover:text-foreground"
            @click="exitFocusReadingMode()"
          >
            <Minimize2 class="size-3.5" aria-hidden="true" />
            <span>{{ t('workbench.preview.exitFocusReading') }}</span>
          </AppButton>
        </div>

        <AppButton
          v-else
          type="button"
          variant="ghost"
          size="icon-xs"
          :aria-label="t('workbench.preview.enterFocusReading')"
          :title="enterFocusTitle"
          data-testid="chrome-enter-focus"
          class="text-muted-foreground hover:text-foreground"
          @click="void enterFocusReadingMode()"
        >
          <Maximize2 class="size-3.5" aria-hidden="true" />
        </AppButton>
      </template>
    </DesktopChrome>

    <div class="flex min-h-0 flex-1 overflow-hidden">
      <AppSidebar
        v-if="!isSettings && !isFocusReading"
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
    <AppContextMenuHost />
  </div>
</template>
