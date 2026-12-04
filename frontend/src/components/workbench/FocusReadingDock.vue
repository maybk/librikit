<script setup lang="ts">
import { ALargeSmall, List, Minimize2, Search } from '@lucide/vue'
import { t } from '@/lib/i18n'

defineProps<{
  outlineOpen: boolean
  settingsOpen: boolean
  chapterFindOpen: boolean
  hideForOverlay?: boolean
}>()

const emit = defineEmits<{
  'toggle-outline': []
  'toggle-settings': []
  'open-find': []
  'exit-focus': []
}>()

const BUTTON_BASE_CLASS =
  'flex size-8 cursor-pointer items-center justify-center rounded-lg transition-[background-color,color,scale] duration-150 outline-none focus-visible:ring-2 focus-visible:ring-ring/50 active:scale-[0.96]'
</script>

<template>
  <aside
    v-show="!hideForOverlay"
    data-testid="focus-reading-dock"
    :aria-label="t('workbench.preview.focusDockAria')"
    class="absolute top-1/2 right-5 z-20 flex -translate-y-1/2 flex-col gap-1 rounded-xl border border-border bg-card/85 p-1 shadow-[var(--shadow-overlay)] opacity-35 backdrop-blur-md transition-[opacity,background-color,border-color] duration-180 ease-(--ease-out-kit) hover:opacity-100 focus-within:opacity-100"
  >
    <button
      type="button"
      :aria-pressed="outlineOpen"
      :aria-label="t('workbench.preview.focusDockOutline')"
      :title="t('workbench.preview.focusDockOutline')"
      data-testid="focus-dock-outline"
      :class="[
        BUTTON_BASE_CLASS,
        outlineOpen
          ? 'bg-tone-brand-soft text-tone-brand-fg'
          : 'text-muted-foreground hover:bg-muted hover:text-foreground',
      ]"
      @click="emit('toggle-outline')"
    >
      <List class="size-4" aria-hidden="true" />
    </button>

    <button
      type="button"
      :aria-pressed="settingsOpen"
      :aria-label="t('workbench.preview.focusDockSettings')"
      :title="t('workbench.preview.focusDockSettings')"
      data-testid="focus-dock-settings"
      :class="[
        BUTTON_BASE_CLASS,
        settingsOpen
          ? 'bg-tone-brand-soft text-tone-brand-fg'
          : 'text-muted-foreground hover:bg-muted hover:text-foreground',
      ]"
      @click="emit('toggle-settings')"
    >
      <ALargeSmall class="size-4" aria-hidden="true" />
    </button>

    <button
      type="button"
      :aria-pressed="chapterFindOpen"
      :aria-label="t('workbench.preview.focusDockFind')"
      :title="t('workbench.preview.focusDockFind')"
      data-testid="focus-dock-find"
      :class="[
        BUTTON_BASE_CLASS,
        chapterFindOpen
          ? 'bg-tone-brand-soft text-tone-brand-fg'
          : 'text-muted-foreground hover:bg-muted hover:text-foreground',
      ]"
      @click="emit('open-find')"
    >
      <Search class="size-4" aria-hidden="true" />
    </button>

    <div class="mx-1.5 my-0.5 h-px bg-border-subtle" aria-hidden="true" />

    <button
      type="button"
      :aria-label="t('workbench.preview.focusDockExit')"
      :title="t('workbench.preview.focusDockExit')"
      data-testid="focus-dock-exit"
      :class="[BUTTON_BASE_CLASS, 'text-muted-foreground hover:bg-muted hover:text-foreground']"
      @click="emit('exit-focus')"
    >
      <Minimize2 class="size-4" aria-hidden="true" />
    </button>
  </aside>
</template>
