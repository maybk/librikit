<script setup lang="ts">
import { computed } from 'vue'
import { Check, MoreHorizontal } from '@lucide/vue'
import AppDropdownMenu from '@/components/base/AppDropdownMenu.vue'
import AppDropdownMenuContent from '@/components/base/AppDropdownMenuContent.vue'
import AppDropdownMenuItem from '@/components/base/AppDropdownMenuItem.vue'
import AppDropdownMenuSeparator from '@/components/base/AppDropdownMenuSeparator.vue'
import AppDropdownMenuTrigger from '@/components/base/AppDropdownMenuTrigger.vue'
import AppButton from '@/components/base/button/AppButton.vue'
import { buildSingleChapterMenuEntries } from '@/components/workbench/chapterMenuEntries'
import { t } from '@/lib/i18n'
import type { HeadingLevel } from '@/types/recipe'

const props = withDefaults(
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

const entries = computed(() =>
  buildSingleChapterMenuEntries({
    level: props.level,
    edited: props.edited,
    allowLevelEdit: props.allowLevelEdit,
    canAttachPrevious: props.canAttachPrevious,
    canAttachNext: props.canAttachNext,
    canDelete: props.canDelete,
    testIdPrefix: 'chapter-action',
    onRename: () => emit('rename'),
    onViewDiff: () => emit('view-diff'),
    onRevert: () => emit('revert'),
    onAttachPrevious: () => emit('attach-previous'),
    onAttachNext: () => emit('attach-next'),
    onSetLevel: (level) => emit('set-level', level),
    onDelete: () => emit('delete'),
  }),
)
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
      <template v-for="entry in entries" :key="entry.key">
        <AppDropdownMenuSeparator v-if="entry.type === 'separator'" />
        <div
          v-else-if="entry.type === 'label'"
          class="px-2 py-1 text-micro font-medium text-muted-foreground"
        >
          {{ entry.label }}
        </div>
        <AppDropdownMenuItem
          v-else
          :disabled="entry.disabled"
          :title="entry.title"
          :data-testid="entry.testId"
          :class="
            entry.danger
              ? 'text-tone-danger-fg focus:bg-tone-danger-soft focus:text-tone-danger-fg'
              : undefined
          "
          @select="entry.onSelect"
        >
          <component :is="entry.icon" v-if="entry.icon" class="size-3.5" aria-hidden="true" />
          <span class="flex-1">{{ entry.label }}</span>
          <Check v-if="entry.checked" class="size-3 text-tone-brand-fg" aria-hidden="true" />
        </AppDropdownMenuItem>
      </template>
    </AppDropdownMenuContent>
  </AppDropdownMenu>
</template>
