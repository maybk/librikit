<script setup lang="ts">
import { useTemplateRef } from 'vue'
import { Pin, PinOff } from '@lucide/vue'
import AppButton from '@/components/base/button/AppButton.vue'
import SearchField from '@/components/common/SearchField.vue'
import { useFocusOutlineDrawer } from '@/components/workbench/focusOutlineDrawer'
import { t } from '@/lib/i18n'
import { formatChapterTitle, formatCount } from '@/presentation/format'
import type { ChapterEntry } from '@/types/workbench'

const props = defineProps<{
  chapters: readonly ChapterEntry[]
  selectedChapterId: string | null
  hovered: boolean
  pinned: boolean
}>()

const emit = defineEmits<{
  select: [chapterId: string]
  'update:hovered': [value: boolean]
  'update:pinned': [value: boolean]
}>()

const drawerRef = useTemplateRef<HTMLElement>('drawerRef')
const hotspotRef = useTemplateRef<HTMLElement>('hotspotRef')
const scrollRef = useTemplateRef<HTMLElement>('scrollRef')

const {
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
} = useFocusOutlineDrawer({
  drawerRef,
  hotspotRef,
  scrollRef,
  getChapters: () => props.chapters,
  getSelectedChapterId: () => props.selectedChapterId,
  getHovered: () => props.hovered,
  getPinned: () => props.pinned,
  onSelect: (chapterId) => emit('select', chapterId),
  onUpdateHovered: (value) => emit('update:hovered', value),
})

const indentClassForLevel = (level: number) => {
  if (level <= 1) return 'pl-2.5 font-semibold'
  if (level === 2) return 'pl-4 font-medium'
  return 'pl-5'
}
</script>

<template>
  <div
    v-if="!pinned"
    ref="hotspotRef"
    data-testid="focus-outline-hotspot"
    aria-hidden="true"
    class="group absolute inset-y-0 left-0 z-20 flex w-3.5 items-center"
    @pointerenter="handleZoneEnter"
    @pointerleave="handleZoneLeave"
  >
    <span
      class="ml-1 h-16 w-0.5 rounded-full bg-muted-foreground/25 opacity-0 transition-opacity duration-150 group-hover:opacity-100"
    />
  </div>

  <aside
    ref="drawerRef"
    data-testid="focus-outline-drawer"
    :data-pinned="pinned ? 'true' : 'false'"
    :data-open="isOpen ? 'true' : 'false'"
    :aria-hidden="!isOpen"
    :class="[
      'flex h-full w-(--layout-list-width) shrink-0 flex-col border-r border-border text-foreground',
      pinned
        ? 'relative z-20 bg-card/70'
        : [
            'absolute inset-y-0 left-0 z-30 bg-card/95 shadow-[var(--shadow-overlay)] backdrop-blur-md transition-[transform,opacity] duration-200 ease-(--ease-out-kit)',
            isOpen
              ? 'pointer-events-auto translate-x-0 opacity-100'
              : 'pointer-events-none -translate-x-full opacity-0',
          ],
    ]"
    @pointerenter="handleZoneEnter"
    @pointerleave="handleZoneLeave"
    @focusin="handleFocusIn"
    @focusout="handleFocusOut"
    @keydown="handleDrawerKeydown"
  >
    <div
      class="flex h-11 shrink-0 items-center justify-between gap-2 border-b border-border-subtle px-3"
    >
      <div class="flex min-w-0 items-center gap-2">
        <span class="truncate text-caption font-semibold text-foreground">
          {{ t('workbench.preview.focusOutlineTitle') }}
        </span>
        <span class="shrink-0 font-mono text-micro text-muted-foreground tabular-nums">
          {{ formatCount(chapters.length) }}
        </span>
      </div>
      <AppButton
        type="button"
        variant="ghost"
        size="icon-xs"
        :aria-pressed="pinned"
        :aria-label="
          pinned ? t('workbench.preview.focusOutlineUnpin') : t('workbench.preview.focusOutlinePin')
        "
        :title="
          pinned ? t('workbench.preview.focusOutlineUnpin') : t('workbench.preview.focusOutlinePin')
        "
        data-testid="focus-outline-pin"
        :class="
          pinned
            ? 'bg-tone-brand-soft text-tone-brand-fg'
            : 'text-muted-foreground hover:text-foreground'
        "
        @click="emit('update:pinned', !pinned)"
      >
        <PinOff v-if="pinned" class="size-3.5" aria-hidden="true" />
        <Pin v-else class="size-3.5" aria-hidden="true" />
      </AppButton>
    </div>

    <div class="shrink-0 border-b border-border-subtle p-2">
      <SearchField
        v-model="query"
        :placeholder="t('workbench.preview.focusOutlineFilterPlaceholder')"
        test-id="focus-outline-search"
      />
    </div>

    <div
      ref="scrollRef"
      role="region"
      tabindex="0"
      :aria-label="t('workbench.preview.focusOutlineTitle')"
      class="min-h-0 flex-1 overflow-y-auto p-1.5 outline-none focus-visible:ring-2 focus-visible:ring-ring/50 focus-visible:ring-inset"
    >
      <div
        v-if="filteredChapters.length === 0"
        class="px-3 py-8 text-center text-caption text-muted-foreground"
      >
        {{ query.trim() ? t('workbench.search.noMatches') : t('workbench.outline.empty') }}
      </div>

      <ul
        v-else
        role="list"
        class="relative w-full"
        :style="{ height: `${rowVirtualizer.getTotalSize()}px` }"
      >
        <li
          v-for="{ vRow, chapter } in virtualRows"
          :key="chapter.id"
          class="absolute top-0 left-0 w-full"
          :style="{ transform: `translateY(${vRow.start}px)` }"
        >
          <button
            type="button"
            :data-testid="`focus-outline-item-${chapter.id}`"
            :aria-current="selectedChapterId === chapter.id ? 'true' : undefined"
            :title="formatChapterTitle(chapter)"
            :class="[
              'flex h-8.5 w-full cursor-pointer items-center rounded-md pr-2.5 text-left text-caption transition-[background-color,color] duration-120 outline-none focus-visible:ring-2 focus-visible:ring-ring/50',
              indentClassForLevel(chapter.level),
              selectedChapterId === chapter.id
                ? 'bg-tone-brand-soft font-semibold text-tone-brand-fg'
                : 'text-foreground/85 hover:bg-muted/70 hover:text-foreground',
            ]"
            @click="emit('select', chapter.id)"
          >
            <span class="min-w-0 flex-1 truncate">{{ formatChapterTitle(chapter) }}</span>
          </button>
        </li>
      </ul>
    </div>
  </aside>
</template>
