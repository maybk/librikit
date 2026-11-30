<script setup lang="ts">
import {
  Check,
  CornerLeftDown,
  CornerLeftUp,
  GitCompareArrows,
  Merge,
  Pencil,
  RotateCcw,
  Trash2,
} from '@lucide/vue'
import AppContextMenuContent from '@/components/base/AppContextMenuContent.vue'
import AppContextMenuItem from '@/components/base/AppContextMenuItem.vue'
import AppContextMenuLabel from '@/components/base/AppContextMenuLabel.vue'
import AppContextMenuSeparator from '@/components/base/AppContextMenuSeparator.vue'
import { t } from '@/lib/i18n'
import { formatChapterTitle } from '@/presentation/format'
import type { HeadingLevel } from '@/types/recipe'
import type { ChapterEntry } from '@/types/workbench'

const props = defineProps<{
  mode: 'single' | 'multi'
  chapter: ChapterEntry | null
  chapterIndex: number
  totalChapters: number
  targetCount: number
  canMerge: boolean
}>()

const emit = defineEmits<{
  rename: []
  'view-diff': []
  revert: []
  'attach-previous': []
  'attach-next': []
  'set-level': [level: HeadingLevel]
  'merge-selected': []
  delete: []
}>()

const LEVELS: readonly { value: HeadingLevel; key: string }[] = [
  { value: 1, key: 'workbench.outline.levelPart' },
  { value: 2, key: 'workbench.outline.levelVolume' },
  { value: 3, key: 'workbench.outline.levelChapter' },
  { value: 4, key: 'workbench.outline.levelSection' },
]

const canDeleteSingle = () => props.totalChapters > 1
const canDeleteMulti = () => props.targetCount > 0 && props.targetCount < props.totalChapters
const allowLevelEdit = () => props.chapter?.kind === 'heading' || props.chapter?.kind === 'special'
</script>

<template>
  <AppContextMenuContent
    data-testid="outline-context-menu"
    :aria-label="t('workbench.outline.contextMenuAria')"
    class="w-48"
  >
    <template v-if="mode === 'multi'">
      <AppContextMenuLabel class="tabular-nums">
        {{ t('workbench.outline.selectedCount', { count: String(targetCount) }) }}
      </AppContextMenuLabel>

      <AppContextMenuItem
        :disabled="!canMerge"
        data-testid="outline-ctx-merge"
        @select="emit('merge-selected')"
      >
        <Merge class="size-3.5" aria-hidden="true" />
        <span class="flex-1">{{ t('workbench.outline.mergeSelectedBtn') }}</span>
      </AppContextMenuItem>

      <AppContextMenuSeparator />

      <AppContextMenuItem
        :disabled="!canDeleteMulti()"
        :title="!canDeleteMulti() ? t('workbench.outline.deleteLastProtectedHint') : undefined"
        data-testid="outline-ctx-delete-multi"
        class="text-tone-danger-fg focus:bg-tone-danger-soft focus:text-tone-danger-fg"
        @select="emit('delete')"
      >
        <Trash2 class="size-3.5" aria-hidden="true" />
        <span class="flex-1">
          {{ t('workbench.outline.deleteSelectedChapters', { count: String(targetCount) }) }}
        </span>
      </AppContextMenuItem>
    </template>

    <template v-else-if="chapter">
      <AppContextMenuLabel class="truncate">
        {{ formatChapterTitle(chapter) }}
      </AppContextMenuLabel>

      <AppContextMenuItem data-testid="outline-ctx-rename" @select="emit('rename')">
        <Pencil class="size-3.5" aria-hidden="true" />
        <span class="flex-1">{{ t('workbench.outline.renameChapter') }}</span>
      </AppContextMenuItem>

      <template v-if="chapter.edited">
        <AppContextMenuItem data-testid="outline-ctx-view-diff" @select="emit('view-diff')">
          <GitCompareArrows class="size-3.5" aria-hidden="true" />
          <span class="flex-1">{{ t('workbench.outline.viewChanges') }}</span>
        </AppContextMenuItem>
        <AppContextMenuItem data-testid="outline-ctx-revert" @select="emit('revert')">
          <RotateCcw class="size-3.5" aria-hidden="true" />
          <span class="flex-1">{{ t('workbench.outline.revertChapter') }}</span>
        </AppContextMenuItem>
      </template>

      <AppContextMenuItem
        :disabled="chapterIndex <= 0"
        data-testid="outline-ctx-attach-prev"
        @select="emit('attach-previous')"
      >
        <CornerLeftUp class="size-3.5" aria-hidden="true" />
        <span class="flex-1">{{ t('workbench.outline.attachPrevious') }}</span>
      </AppContextMenuItem>

      <AppContextMenuItem
        :disabled="chapterIndex < 0 || chapterIndex >= totalChapters - 1"
        data-testid="outline-ctx-attach-next"
        @select="emit('attach-next')"
      >
        <CornerLeftDown class="size-3.5" aria-hidden="true" />
        <span class="flex-1">{{ t('workbench.outline.attachNext') }}</span>
      </AppContextMenuItem>

      <template v-if="allowLevelEdit()">
        <AppContextMenuSeparator />
        <AppContextMenuLabel>
          {{ t('workbench.outline.changeLevel') }}
        </AppContextMenuLabel>
        <AppContextMenuItem
          v-for="item in LEVELS"
          :key="item.value"
          @select="emit('set-level', item.value)"
        >
          <span class="flex-1">{{ t(item.key) }}</span>
          <Check v-if="chapter.level === item.value" class="size-3 text-tone-brand-fg" />
        </AppContextMenuItem>
      </template>

      <AppContextMenuSeparator />

      <AppContextMenuItem
        :disabled="!canDeleteSingle()"
        :title="!canDeleteSingle() ? t('workbench.outline.deleteLastProtectedHint') : undefined"
        data-testid="outline-ctx-delete"
        class="text-tone-danger-fg focus:bg-tone-danger-soft focus:text-tone-danger-fg"
        @select="emit('delete')"
      >
        <Trash2 class="size-3.5" aria-hidden="true" />
        <span class="flex-1">{{ t('workbench.outline.deleteChapter') }}</span>
      </AppContextMenuItem>
    </template>
  </AppContextMenuContent>
</template>
