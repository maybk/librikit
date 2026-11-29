<script setup lang="ts">
import { computed } from 'vue'
import { Copy, Minus, PanelLeft, Square, X } from '@lucide/vue'
import {
  windowCaptionRegionStyle,
  windowControlRegionStyle,
  windowDragRegionStyle,
  windowInteractiveRegionStyle,
} from '@/layouts/windowRegions'
import type { DesktopPlatform } from '@/types/desktop'
import KitMark from '@/components/common/KitMark.vue'
import PageTitle from '@/components/common/PageTitle.vue'
import { DESKTOP_CHROME_ACTIONS_ID } from '@/constants/desktop'
import { t } from '@/lib/i18n'

const props = withDefaults(
  defineProps<{
    platform: DesktopPlatform
    title: string
    parentTitle?: string
    isFocused?: boolean
    isMaximised?: boolean
    isFullscreen?: boolean
    sidebarCollapsed?: boolean
    showSidebarToggle?: boolean
    showBrand?: boolean
  }>(),
  {
    parentTitle: undefined,
    isFocused: true,
    isMaximised: false,
    isFullscreen: false,
    sidebarCollapsed: false,
    showSidebarToggle: false,
    showBrand: false,
  },
)

const emit = defineEmits<{
  minimise: []
  toggleMaximise: []
  close: []
  toggleSidebar: []
}>()

const WIN_CAPTION_BUTTON_CLASS =
  'flex h-full w-12 items-center justify-center transition-colors duration-100 outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-inset [&>svg]:size-4 [&>svg]:stroke-[1.5]'

const hasMacosInset = computed(() => props.platform === 'macos' && !props.isFullscreen)
const hasSplitRail = computed(
  () => props.showSidebarToggle && !(props.sidebarCollapsed && hasMacosInset.value),
)
const sidebarRailClass = computed(() => {
  if (!props.sidebarCollapsed) {
    return [
      'w-48 justify-between border-r border-sidebar-border/80 bg-sidebar pr-2.5',
      !hasMacosInset.value && 'pl-3.5',
    ]
  }
  if (hasMacosInset.value) return 'pr-1'
  return 'w-16 justify-center border-r border-sidebar-border/80 bg-sidebar'
})
const titleInsetClass = computed(() => {
  if (hasSplitRail.value) return 'pl-6'
  if (props.showSidebarToggle) return 'pl-2.5'
  if (hasMacosInset.value) return 'pl-1'
  return 'pl-4'
})
</script>

<template>
  <header
    :data-active="isFocused"
    :data-platform="platform"
    :data-fullscreen="isFullscreen"
    :class="[
      'relative z-40 flex h-(--desktop-chrome-height) shrink-0 items-center justify-between bg-background text-foreground transition-colors data-[active=false]:text-muted-foreground',
      !hasSplitRail && 'border-b border-border-subtle',
    ]"
  >
    <div
      v-if="showSidebarToggle"
      :style="windowDragRegionStyle"
      :class="[
        'flex shrink-0 items-center self-stretch overflow-hidden transition-[width] duration-200 ease-(--ease-out-kit) select-none',
        sidebarRailClass,
      ]"
    >
      <span
        v-if="hasMacosInset"
        data-testid="desktop-chrome-leading-inset"
        class="w-(--desktop-chrome-macos-leading-inset) shrink-0"
        aria-hidden="true"
      />
      <div
        v-else-if="showBrand && !sidebarCollapsed"
        class="flex min-w-0 items-center gap-2.5 pr-1"
      >
        <KitMark size="sm" class="size-6 shrink-0" />
        <span class="truncate text-body font-bold tracking-tight text-foreground">LibriKit</span>
      </div>

      <button
        type="button"
        :aria-label="t('chrome.toggleSidebar')"
        :aria-expanded="!sidebarCollapsed"
        :title="t('chrome.toggleSidebar')"
        :style="windowInteractiveRegionStyle"
        :class="[
          'flex size-7 shrink-0 cursor-pointer items-center justify-center rounded-md text-muted-foreground transition-[color,background-color,scale] duration-150 outline-none hover:bg-foreground/7 hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/50 active:scale-[0.96]',
          !sidebarCollapsed && 'ml-auto',
        ]"
        @click="emit('toggleSidebar')"
      >
        <PanelLeft class="size-4" aria-hidden="true" />
      </button>
    </div>

    <div
      :class="[
        'flex min-w-0 flex-1 items-center justify-between self-stretch',
        hasSplitRail && 'border-b border-border-subtle',
      ]"
    >
      <div
        data-testid="desktop-chrome-drag-region"
        class="flex min-w-0 flex-1 items-center self-stretch select-none"
        :style="windowDragRegionStyle"
      >
        <span
          v-if="!showSidebarToggle && hasMacosInset"
          data-testid="desktop-chrome-leading-inset"
          class="w-(--desktop-chrome-macos-leading-inset) shrink-0"
          aria-hidden="true"
        />

        <div :class="['flex min-w-0 flex-1 items-center gap-3 self-stretch', titleInsetClass]">
          <slot>
            <PageTitle :title="title" :parent="parentTitle" />
          </slot>

          <!-- 独立空白拖拽保底区：在 Windows Composition Hosting 下声明为原生 caption 区域 -->
          <div
            data-testid="desktop-chrome-caption-spacer"
            class="min-w-(--desktop-chrome-min-drag-width) flex-1 self-stretch"
            :style="windowCaptionRegionStyle"
            aria-hidden="true"
          />
        </div>
      </div>

      <div
        :id="DESKTOP_CHROME_ACTIONS_ID"
        data-testid="desktop-chrome-actions"
        class="flex shrink-0 items-center gap-2 px-3 empty:hidden"
        :style="windowInteractiveRegionStyle"
      >
        <slot name="actions" />
      </div>

      <fieldset
        v-if="platform === 'windows' && !isFullscreen"
        class="m-0 flex min-w-0 shrink-0 self-stretch border-0 p-0"
        :aria-label="t('chrome.windowControls')"
      >
        <button
          type="button"
          :aria-label="t('chrome.minimize')"
          :title="t('chrome.minimize')"
          :class="[WIN_CAPTION_BUTTON_CLASS, 'hover:bg-foreground/8 active:bg-foreground/12']"
          :style="windowControlRegionStyle('minimize')"
          @click="emit('minimise')"
        >
          <Minus aria-hidden="true" />
        </button>

        <button
          type="button"
          :aria-label="isMaximised ? t('chrome.restore') : t('chrome.maximize')"
          :title="isMaximised ? t('chrome.restore') : t('chrome.maximize')"
          :class="[WIN_CAPTION_BUTTON_CLASS, 'hover:bg-foreground/8 active:bg-foreground/12']"
          :style="windowControlRegionStyle('maximize')"
          @click="emit('toggleMaximise')"
        >
          <Copy v-if="isMaximised" aria-hidden="true" />
          <Square v-else aria-hidden="true" />
        </button>

        <button
          type="button"
          :aria-label="t('chrome.close')"
          :title="t('chrome.close')"
          :class="[
            WIN_CAPTION_BUTTON_CLASS,
            'hover:bg-tone-danger-solid hover:text-destructive-foreground active:opacity-90',
          ]"
          :style="windowControlRegionStyle('close')"
          @click="emit('close')"
        >
          <X aria-hidden="true" />
        </button>
      </fieldset>
    </div>
  </header>
</template>
