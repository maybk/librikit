<script setup lang="ts">
import { Copy, Scissors } from '@lucide/vue'
import AppContextMenuContent from '@/components/base/AppContextMenuContent.vue'
import AppContextMenuItem from '@/components/base/AppContextMenuItem.vue'
import AppContextMenuLabel from '@/components/base/AppContextMenuLabel.vue'
import AppContextMenuSeparator from '@/components/base/AppContextMenuSeparator.vue'
import { t } from '@/lib/i18n'

defineProps<{
  line: number
  canSplit: boolean
  hasSelection: boolean
}>()

const emit = defineEmits<{
  split: []
  copy: []
}>()
</script>

<template>
  <AppContextMenuContent
    data-testid="source-line-context-menu"
    :aria-label="t('workbench.preview.contextMenuAria')"
  >
    <AppContextMenuLabel class="font-mono tabular-nums">
      {{ t('workbench.preview.diffLine', { line: String(line + 1) }) }}
    </AppContextMenuLabel>

    <AppContextMenuItem
      v-if="canSplit"
      data-testid="source-context-split-btn"
      @select="emit('split')"
    >
      <Scissors class="size-3.5 text-tone-brand-fg" aria-hidden="true" />
      <span class="flex-1">{{ t('workbench.preview.contextSplitHere') }}</span>
    </AppContextMenuItem>

    <AppContextMenuSeparator v-if="canSplit" />

    <AppContextMenuItem data-testid="source-context-copy-btn" @select="emit('copy')">
      <Copy class="size-3.5 text-muted-foreground" aria-hidden="true" />
      <span class="flex-1">
        {{
          hasSelection
            ? t('workbench.preview.contextCopySelection')
            : t('workbench.preview.contextCopyLine')
        }}
      </span>
    </AppContextMenuItem>
  </AppContextMenuContent>
</template>
