<script setup lang="ts">
import { ref } from 'vue'
import { Trash2 } from '@lucide/vue'
import AppButton from '@/components/base/button/AppButton.vue'
import OutlineTrashDialog from '@/components/workbench/OutlineTrashDialog.vue'
import type { OutlineSummary } from '@/domain/workbench'
import { t } from '@/lib/i18n'
import { formatCount } from '@/presentation/format'
import type { TrashedChapter } from '@/types/workbench'

withDefaults(
  defineProps<{
    summary: OutlineSummary
    trashedChapters: readonly TrashedChapter[]
    busy?: boolean
    restoreChapters?: (chapterIds: string[]) => Promise<boolean> | void
    emptyTrash?: () => Promise<boolean> | void
  }>(),
  { busy: false, restoreChapters: undefined, emptyTrash: undefined },
)

const trashDialogOpen = ref(false)
</script>

<template>
  <div
    data-testid="outline-summary-bar"
    class="flex h-9 shrink-0 items-center justify-between gap-2 border-t border-border bg-card/70 px-2.5 text-micro text-muted-foreground tabular-nums"
  >
    <div class="flex min-w-0 items-center gap-2 truncate">
      <span>{{
        t('workbench.outline.summaryStats', { total: formatCount(summary.totalChapters) })
      }}</span>
      <span aria-hidden="true">·</span>
      <span>{{
        t('workbench.outline.averageRunes', { avg: formatCount(summary.averageRunes) })
      }}</span>
    </div>

    <AppButton
      type="button"
      variant="ghost"
      size="xs"
      data-testid="outline-trash-btn"
      :aria-label="t('workbench.trash.buttonLabel')"
      :title="t('workbench.trash.buttonLabel')"
      class="h-6 shrink-0 gap-1 px-1.5 text-micro"
      @click="trashDialogOpen = true"
    >
      <Trash2 class="size-3" aria-hidden="true" />
      <span v-if="trashedChapters.length > 0" data-testid="outline-trash-count">
        {{ trashedChapters.length }}
      </span>
    </AppButton>

    <OutlineTrashDialog
      v-model:open="trashDialogOpen"
      :items="trashedChapters"
      :busy="busy"
      :restore-chapters="restoreChapters"
      :empty-trash="emptyTrash"
    />
  </div>
</template>
