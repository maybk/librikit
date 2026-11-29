<script setup lang="ts">
import { ref } from 'vue'
import { LayoutGrid, X } from '@lucide/vue'
import { windowInteractiveRegionStyle } from '@/layouts/windowRegions'
import { t } from '@/lib/i18n'

const props = defineProps<{
  bookName: string
  activeView: 'hub' | 'session'
}>()

const emit = defineEmits<{
  'select-hub': []
  'select-session': []
  'close-session': []
}>()

const hubTabRef = ref<HTMLButtonElement | null>(null)
const sessionTabRef = ref<HTMLButtonElement | null>(null)

const handleTabKeydown = (e: KeyboardEvent) => {
  let target: 'hub' | 'session' | null = null
  if (e.key === 'ArrowRight' || e.key === 'ArrowLeft') {
    target = props.activeView === 'hub' ? 'session' : 'hub'
  } else if (e.key === 'Home') {
    target = 'hub'
  } else if (e.key === 'End') {
    target = 'session'
  }
  if (!target) return
  e.preventDefault()
  if (target === 'hub') {
    emit('select-hub')
    hubTabRef.value?.focus()
  } else {
    emit('select-session')
    sessionTabRef.value?.focus()
  }
}
</script>

<template>
  <div
    data-testid="workbench-chrome-tabs"
    role="tablist"
    :aria-label="t('workbench.hub.tabsAria')"
    :style="windowInteractiveRegionStyle"
    class="inline-flex min-w-0 items-center gap-1 rounded-lg border border-border-subtle bg-sidebar p-0.5 select-none"
    @keydown="handleTabKeydown"
  >
    <button
      ref="hubTabRef"
      type="button"
      role="tab"
      :aria-selected="activeView === 'hub'"
      :tabindex="activeView === 'hub' ? 0 : -1"
      data-testid="workbench-tab-hub"
      :class="[
        'inline-flex shrink-0 cursor-pointer items-center gap-1.5 rounded-md px-2.5 py-1 text-caption font-medium transition-[background-color,color,box-shadow] duration-150 ease-out outline-none focus-visible:ring-2 focus-visible:ring-ring/45',
        activeView === 'hub'
          ? 'bg-card text-foreground shadow-[var(--shadow-control)]'
          : 'text-muted-foreground hover:text-foreground',
      ]"
      @click="emit('select-hub')"
    >
      <LayoutGrid class="size-3.5 shrink-0" aria-hidden="true" />
      <span>{{ t('workbench.hub.allBooksTab') }}</span>
    </button>

    <div
      :class="[
        'inline-flex min-w-0 max-w-36 items-center gap-1 rounded-md py-1 pr-1 pl-2.5 text-caption font-medium transition-[background-color,color,box-shadow] duration-150 ease-out has-[[role=tab]:focus-visible]:ring-2 has-[[role=tab]:focus-visible]:ring-ring/45 md:max-w-48 lg:max-w-60',
        activeView === 'session'
          ? 'bg-card text-foreground shadow-[var(--shadow-control)]'
          : 'text-muted-foreground hover:text-foreground',
      ]"
      @auxclick.middle.prevent="emit('close-session')"
    >
      <button
        ref="sessionTabRef"
        type="button"
        role="tab"
        :aria-selected="activeView === 'session'"
        :tabindex="activeView === 'session' ? 0 : -1"
        :title="bookName"
        data-testid="workbench-tab-session"
        class="flex min-w-0 flex-1 cursor-pointer items-center gap-1.5 truncate outline-none"
        @click="emit('select-session')"
      >
        <span class="size-1.5 shrink-0 rounded-full bg-tone-brand-solid" aria-hidden="true" />
        <span class="truncate">{{ bookName }}</span>
      </button>

      <button
        type="button"
        data-testid="workbench-close-file"
        :aria-label="t('workbench.closeFile')"
        :title="t('workbench.closeFile')"
        class="inline-flex size-4.5 shrink-0 cursor-pointer items-center justify-center rounded-sm text-muted-foreground transition-colors outline-none hover:bg-muted hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/45 active:scale-[0.96]"
        @click="emit('close-session')"
      >
        <X class="size-3" aria-hidden="true" />
      </button>
    </div>
  </div>
</template>
