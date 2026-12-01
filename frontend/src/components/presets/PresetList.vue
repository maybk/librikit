<script setup lang="ts">
import { useTemplateRef } from 'vue'
import { AlertTriangle, Copy, Trash2 } from '@lucide/vue'
import AppSwitch from '@/components/base/AppSwitch.vue'
import AppButton from '@/components/base/button/AppButton.vue'
import DragHandle from '@/components/common/DragHandle.vue'
import ListItem from '@/components/common/ListItem.vue'
import StatusBadge from '@/components/common/StatusBadge.vue'
import { useSortableList } from '@/composables/useSortableList'
import { t } from '@/lib/i18n'
import { getPresetDisplayName } from '@/presentation/task'
import type { PresetItem } from '@/types/preset'

const props = withDefaults(
  defineProps<{
    items: readonly PresetItem[]
    selectedId: string | null
    disabled?: boolean
  }>(),
  {
    disabled: false,
  },
)

const emit = defineEmits<{
  select: [id: string]
  toggle: [item: PresetItem, enabled: boolean]
  duplicate: [id: string]
  delete: [item: PresetItem]
  reorder: [oldIndex: number, newIndex: number]
}>()

const listRef = useTemplateRef<HTMLDivElement>('listRef')

const { containerAttrs } = useSortableList(listRef, {
  enabled: () => !props.disabled && props.items.length > 1,
  onReorder: (oldIndex, newIndex) => emit('reorder', oldIndex, newIndex),
})
</script>

<template>
  <div data-testid="preset-list" class="min-h-0 flex-1 overflow-y-auto p-2">
    <div ref="listRef" v-bind="containerAttrs" class="space-y-1.5">
      <ListItem
        v-for="(item, idx) in items"
        :key="item.id"
        compact
        interactive
        :selected="selectedId === item.id"
        :test-id="`preset-item-${item.id}`"
        class="cursor-pointer gap-2"
        @click="emit('select', item.id)"
      >
        <template #leading>
          <DragHandle
            size="sm"
            test-id="preset-drag-handle"
            :label="t('common.dragToReorder')"
            :disabled="disabled || items.length <= 1"
            :can-move-up="idx > 0"
            :can-move-down="idx < items.length - 1"
            @move-up="emit('reorder', idx, idx - 1)"
            @move-down="emit('reorder', idx, idx + 1)"
          />
        </template>

        <div class="flex min-w-0 items-center gap-1.5">
          <span
            class="truncate text-control font-medium text-foreground"
            :title="getPresetDisplayName(item)"
          >
            {{ getPresetDisplayName(item) }}
          </span>
          <AlertTriangle
            v-if="item.brokenRefs && item.brokenRefs.length > 0"
            class="size-3.5 shrink-0 text-tone-danger-fg"
            aria-hidden="true"
          />
        </div>

        <div
          v-if="item.builtin || item.example || item.template"
          class="mt-0.5 flex min-w-0 items-center gap-1.5"
        >
          <StatusBadge v-if="item.builtin" tone="neutral" variant="soft" class="min-h-4.5 px-1">
            {{ t('common.builtIn') }}
          </StatusBadge>
          <span
            v-if="item.example || item.template"
            class="truncate font-mono text-micro text-muted-foreground"
            :title="item.example || item.template"
          >
            {{ item.example || item.template }}
          </span>
        </div>

        <template #actions>
          <div class="flex shrink-0 items-center gap-1" @click.stop>
            <AppSwitch
              size="sm"
              :model-value="item.enabled"
              :aria-label="getPresetDisplayName(item)"
              @update:model-value="emit('toggle', item, $event)"
            />
            <AppButton
              type="button"
              variant="ghost"
              size="icon-xs"
              :aria-label="t('presets.duplicateBtn')"
              :title="t('presets.duplicateBtn')"
              @click="emit('duplicate', item.id)"
            >
              <Copy class="size-3.5" aria-hidden="true" />
            </AppButton>
            <AppButton
              v-if="!item.builtin"
              type="button"
              variant="ghost"
              size="icon-xs"
              data-testid="preset-delete-btn"
              :aria-label="t('common.delete')"
              :title="t('common.delete')"
              @click="emit('delete', item)"
            >
              <Trash2 class="size-3.5" aria-hidden="true" />
            </AppButton>
          </div>
        </template>
      </ListItem>
    </div>
  </div>
</template>
