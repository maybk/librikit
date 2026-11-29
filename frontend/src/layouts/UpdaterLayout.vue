<script setup lang="ts">
import { X } from '@lucide/vue'
import NoticeToast from '@/components/common/NoticeToast.vue'
import { useUpdaterBootstrap } from '@/composables/useUpdaterBootstrap'
import {
  windowCaptionRegionStyle,
  windowDragRegionStyle,
  windowInteractiveRegionStyle,
} from '@/layouts/windowRegions'
import { t } from '@/lib/i18n'
import { useDesktopWindowStore } from '@/stores/useDesktopWindowStore'
import { useUpdateStore } from '@/stores/useUpdateStore'

useUpdaterBootstrap()

const desktopWin = useDesktopWindowStore()
const updateStore = useUpdateStore()

const handleClose = () => {
  if (updateStore.isLocked) return
  void desktopWin.close()
}
</script>

<template>
  <div
    data-testid="updater-layout"
    class="relative flex h-screen w-screen flex-col overflow-hidden bg-popover text-popover-foreground select-none"
    :class="desktopWin.platform === 'linux' ? 'border border-border' : ''"
  >
    <div
      data-testid="updater-drag-region"
      aria-hidden="true"
      class="absolute top-0 left-0 h-7"
      :class="updateStore.isLocked ? 'right-0' : 'right-12'"
      :style="desktopWin.platform === 'windows' ? windowCaptionRegionStyle : windowDragRegionStyle"
    />

    <button
      v-if="!updateStore.isLocked"
      type="button"
      data-testid="updater-close-btn"
      :aria-label="t('common.close')"
      :title="t('common.close')"
      :style="windowInteractiveRegionStyle"
      class="absolute top-3 right-3 z-10 inline-flex size-7 cursor-pointer items-center justify-center rounded-md text-muted-foreground transition-[color,background-color,scale] duration-150 ease-out outline-none hover:bg-muted hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/40 active:scale-[0.96] dark:hover:bg-accent"
      @click="handleClose"
    >
      <X class="size-4" aria-hidden="true" />
    </button>

    <main class="flex min-h-0 flex-1 flex-col">
      <RouterView />
    </main>

    <NoticeToast />
  </div>
</template>
