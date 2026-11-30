<script setup lang="ts">
import { ref } from 'vue'
import { RotateCcw, Trash2 } from '@lucide/vue'
import AppButton from '@/components/base/button/AppButton.vue'
import AppDialog from '@/components/common/AppDialog.vue'
import ConfirmDialog from '@/components/common/ConfirmDialog.vue'
import { useRelativeNow } from '@/composables/useRelativeNow'
import { t } from '@/lib/i18n'
import { formatChapterTitle, formatCount } from '@/presentation/format'
import { formatDurationSince } from '@/presentation/time'
import type { TrashedChapter } from '@/types/workbench'

const open = defineModel<boolean>('open', { required: true })

withDefaults(
  defineProps<{
    items: readonly TrashedChapter[]
    busy?: boolean
  }>(),
  { busy: false },
)

const emit = defineEmits<{
  restore: [chapterIds: string[]]
  'empty-trash': []
}>()

const now = useRelativeNow()
const confirmEmptyOpen = ref(false)

const handleConfirmEmpty = () => {
  confirmEmptyOpen.value = false
  emit('empty-trash')
}
</script>

<template>
  <AppDialog
    v-model:open="open"
    :title="t('workbench.trash.title')"
    :description="t('workbench.trash.desc')"
    :busy="busy"
    size="md"
    data-testid="outline-trash-dialog"
  >
    <div
      v-if="items.length === 0"
      data-testid="outline-trash-empty"
      class="py-10 text-center text-caption text-muted-foreground"
    >
      {{ t('workbench.trash.empty') }}
    </div>

    <ul v-else class="max-h-80 space-y-1.5 overflow-y-auto pr-1">
      <li
        v-for="item in items"
        :key="item.id"
        :data-testid="`trash-row-${item.id}`"
        class="flex items-center justify-between gap-3 rounded-lg border border-border-subtle bg-card px-3 py-2"
      >
        <div class="min-w-0 flex-1">
          <div class="truncate text-caption font-medium text-foreground">
            {{ formatChapterTitle(item) }}
          </div>
          <div class="mt-0.5 flex items-center gap-2 text-micro text-muted-foreground tabular-nums">
            <span>{{ t('workbench.stats.runesCount', { count: formatCount(item.runes) }) }}</span>
            <span aria-hidden="true">·</span>
            <span>
              {{
                t('workbench.trash.deletedAt', { time: formatDurationSince(item.deletedAt, now) })
              }}
            </span>
          </div>
        </div>
        <AppButton
          type="button"
          variant="outline"
          size="xs"
          :disabled="busy"
          :data-testid="`trash-restore-${item.id}`"
          @click="emit('restore', [item.id])"
        >
          <RotateCcw class="size-3" aria-hidden="true" />
          <span>{{ t('workbench.trash.restoreBtn') }}</span>
        </AppButton>
      </li>
    </ul>

    <template #footer>
      <div class="flex w-full items-center justify-between gap-2">
        <AppButton
          v-if="items.length > 0"
          type="button"
          variant="ghost"
          size="sm"
          :disabled="busy"
          data-testid="trash-empty-btn"
          class="text-tone-danger-fg hover:bg-tone-danger-soft hover:text-tone-danger-fg"
          @click="confirmEmptyOpen = true"
        >
          <Trash2 class="size-3.5" aria-hidden="true" />
          <span>{{ t('workbench.trash.emptyTrashBtn') }}</span>
        </AppButton>
        <span v-else />

        <div class="flex items-center gap-2">
          <AppButton
            v-if="items.length > 0"
            type="button"
            variant="outline"
            size="sm"
            :disabled="busy"
            data-testid="trash-restore-all-btn"
            @click="emit('restore', [])"
          >
            <RotateCcw class="size-3.5" aria-hidden="true" />
            <span>{{ t('workbench.trash.restoreAllBtn') }}</span>
          </AppButton>
          <AppButton type="button" size="sm" :disabled="busy" @click="open = false">
            {{ t('common.close') }}
          </AppButton>
        </div>
      </div>
    </template>
  </AppDialog>

  <ConfirmDialog
    v-model:open="confirmEmptyOpen"
    :title="t('workbench.trash.emptyConfirmTitle')"
    :description="t('workbench.trash.emptyConfirmDesc', { count: String(items.length) })"
    :confirm-text="t('workbench.trash.emptyTrashBtn')"
    variant="destructive"
    confirm-test-id="trash-empty-confirm-btn"
    @confirm="handleConfirmEmpty"
  />
</template>
