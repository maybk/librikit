<script setup lang="ts">
import { useTemplateRef } from 'vue'
import { Eye, Trash2 } from '@lucide/vue'
import AppButton from '@/components/base/button/AppButton.vue'
import DragHandle from '@/components/common/DragHandle.vue'
import ListItem from '@/components/common/ListItem.vue'
import EncodingPicker from '@/components/workbench/EncodingPicker.vue'
import { useSortableList } from '@/composables/useSortableList'
import { t } from '@/lib/i18n'
import { formatBytes } from '@/presentation/format'
import type { ScannedFile } from '@/types/merge'

const props = withDefaults(
  defineProps<{
    files: readonly ScannedFile[]
    supportedCharsets?: readonly string[]
  }>(),
  { supportedCharsets: () => ['UTF-8', 'GB18030'] },
)

const emit = defineEmits<{
  reorder: [oldIndex: number, newIndex: number]
  remove: [path: string]
  preview: [path: string]
  'change-encoding': [path: string, charset: string]
}>()

const listRef = useTemplateRef<HTMLDivElement>('listRef')

const { containerAttrs } = useSortableList(listRef, {
  enabled: () => props.files.length > 1,
  onReorder: (oldIndex, newIndex) => emit('reorder', oldIndex, newIndex),
})
</script>

<template>
  <div data-testid="merge-input-list" class="flex min-h-0 flex-1 flex-col overflow-hidden">
    <div class="border-b border-border-subtle px-4 py-2 text-micro text-muted-foreground">
      {{ t('merge.dragHint') }}
    </div>
    <div class="min-h-0 flex-1 overflow-y-auto p-2.5">
      <div ref="listRef" v-bind="containerAttrs" class="space-y-1.5">
        <ListItem
          v-for="(file, idx) in files"
          :key="file.path"
          interactive
          :test-id="`merge-file-row-${idx}`"
        >
          <template #leading>
            <DragHandle
              size="md"
              test-id="merge-drag-handle"
              :label="t('common.dragToReorder')"
              :disabled="files.length <= 1"
              :can-move-up="idx > 0"
              :can-move-down="idx < files.length - 1"
              @move-up="emit('reorder', idx, idx - 1)"
              @move-down="emit('reorder', idx, idx + 1)"
            />
            <span class="w-5 shrink-0 font-mono text-micro text-muted-foreground tabular-nums">
              {{ idx + 1 }}
            </span>
          </template>

          <div class="truncate text-control font-medium text-foreground">{{ file.name }}</div>
          <div class="truncate font-mono text-micro text-muted-foreground">{{ file.path }}</div>

          <template #meta>
            <EncodingPicker
              :encoding="file.encoding"
              :supported-charsets="supportedCharsets"
              @select="emit('change-encoding', file.path, $event)"
            />
            <span
              class="w-16 shrink-0 text-right font-mono text-micro text-muted-foreground tabular-nums"
            >
              {{ formatBytes(file.size) }}
            </span>
          </template>

          <template #actions>
            <AppButton
              type="button"
              variant="ghost"
              size="icon-xs"
              :aria-label="t('merge.previewFileAria', { name: file.name })"
              :title="t('merge.previewFileBtn')"
              :data-testid="`merge-preview-file-btn-${idx}`"
              @click="emit('preview', file.path)"
            >
              <Eye class="size-3.5" aria-hidden="true" />
            </AppButton>
            <AppButton
              type="button"
              variant="ghost"
              size="icon-xs"
              :aria-label="t('merge.removeFileAria')"
              @click="emit('remove', file.path)"
            >
              <Trash2 class="size-3.5" aria-hidden="true" />
            </AppButton>
          </template>
        </ListItem>
      </div>
    </div>
  </div>
</template>
