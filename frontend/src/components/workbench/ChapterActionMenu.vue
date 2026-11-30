<script setup lang="ts">
import {
  Check,
  CornerLeftDown,
  CornerLeftUp,
  GitCompareArrows,
  MoreHorizontal,
  Pencil,
  RotateCcw,
  Trash2,
} from '@lucide/vue'
import AppDropdownMenu from '@/components/base/AppDropdownMenu.vue'
import AppDropdownMenuContent from '@/components/base/AppDropdownMenuContent.vue'
import AppDropdownMenuItem from '@/components/base/AppDropdownMenuItem.vue'
import AppDropdownMenuSeparator from '@/components/base/AppDropdownMenuSeparator.vue'
import AppDropdownMenuTrigger from '@/components/base/AppDropdownMenuTrigger.vue'
import AppButton from '@/components/base/button/AppButton.vue'
import { t } from '@/lib/i18n'
import type { HeadingLevel } from '@/types/recipe'

withDefaults(
  defineProps<{
    level?: HeadingLevel
    edited?: boolean
    allowLevelEdit?: boolean
    canAttachPrevious?: boolean
    canAttachNext?: boolean
    canDelete?: boolean
  }>(),
  {
    level: 3,
    edited: false,
    allowLevelEdit: false,
    canAttachPrevious: false,
    canAttachNext: false,
    canDelete: true,
  },
)

const emit = defineEmits<{
  rename: []
  'view-diff': []
  revert: []
  'attach-previous': []
  'attach-next': []
  'set-level': [value: HeadingLevel]
  delete: []
}>()

const LEVELS: readonly { value: HeadingLevel; key: string }[] = [
  { value: 1, key: 'workbench.outline.levelPart' },
  { value: 2, key: 'workbench.outline.levelVolume' },
  { value: 3, key: 'workbench.outline.levelChapter' },
  { value: 4, key: 'workbench.outline.levelSection' },
]
</script>

<template>
  <AppDropdownMenu>
    <AppDropdownMenuTrigger as-child>
      <AppButton
        type="button"
        variant="ghost"
        size="icon-xs"
        :aria-label="t('workbench.outline.actionMenuAria')"
        data-testid="chapter-action-menu-trigger"
        class="size-6 text-muted-foreground opacity-70 hover:text-foreground hover:opacity-100 focus-visible:opacity-100"
        @click.stop
      >
        <MoreHorizontal class="size-3.5" aria-hidden="true" />
      </AppButton>
    </AppDropdownMenuTrigger>

    <AppDropdownMenuContent align="end" class="w-44">
      <AppDropdownMenuItem data-testid="chapter-action-rename" @select="emit('rename')">
        <Pencil class="size-3.5" aria-hidden="true" />
        <span class="flex-1">{{ t('workbench.outline.renameChapter') }}</span>
      </AppDropdownMenuItem>
      <template v-if="edited">
        <AppDropdownMenuItem data-testid="chapter-action-view-diff" @select="emit('view-diff')">
          <GitCompareArrows class="size-3.5" aria-hidden="true" />
          <span class="flex-1">{{ t('workbench.outline.viewChanges') }}</span>
        </AppDropdownMenuItem>
        <AppDropdownMenuItem data-testid="chapter-action-revert" @select="emit('revert')">
          <RotateCcw class="size-3.5" aria-hidden="true" />
          <span class="flex-1">{{ t('workbench.outline.revertChapter') }}</span>
        </AppDropdownMenuItem>
      </template>
      <AppDropdownMenuItem
        :disabled="!canAttachPrevious"
        data-testid="chapter-action-attach-prev"
        @select="emit('attach-previous')"
      >
        <CornerLeftUp class="size-3.5" aria-hidden="true" />
        <span class="flex-1">{{ t('workbench.outline.attachPrevious') }}</span>
      </AppDropdownMenuItem>
      <AppDropdownMenuItem
        :disabled="!canAttachNext"
        data-testid="chapter-action-attach-next"
        @select="emit('attach-next')"
      >
        <CornerLeftDown class="size-3.5" aria-hidden="true" />
        <span class="flex-1">{{ t('workbench.outline.attachNext') }}</span>
      </AppDropdownMenuItem>

      <template v-if="allowLevelEdit">
        <AppDropdownMenuSeparator />
        <div class="px-2 py-1 text-micro font-medium text-muted-foreground">
          {{ t('workbench.outline.changeLevel') }}
        </div>
        <AppDropdownMenuItem
          v-for="item in LEVELS"
          :key="item.value"
          @select="emit('set-level', item.value)"
        >
          <span class="flex-1">{{ t(item.key) }}</span>
          <Check v-if="level === item.value" class="size-3 text-tone-brand-fg" />
        </AppDropdownMenuItem>
      </template>

      <AppDropdownMenuSeparator />

      <AppDropdownMenuItem
        :disabled="!canDelete"
        :title="!canDelete ? t('workbench.outline.deleteLastProtectedHint') : undefined"
        data-testid="chapter-action-delete"
        class="text-tone-danger-fg focus:bg-tone-danger-soft focus:text-tone-danger-fg"
        @select="emit('delete')"
      >
        <Trash2 class="size-3.5" aria-hidden="true" />
        <span class="flex-1">{{ t('workbench.outline.deleteChapter') }}</span>
      </AppDropdownMenuItem>
    </AppDropdownMenuContent>
  </AppDropdownMenu>
</template>
