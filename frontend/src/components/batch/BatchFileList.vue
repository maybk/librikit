<script setup lang="ts">
import { ref } from 'vue'
import { FileText, Trash2 } from '@lucide/vue'
import AppButton from '@/components/base/button/AppButton.vue'
import ListItem from '@/components/common/ListItem.vue'
import StatusBadge from '@/components/common/StatusBadge.vue'
import { useMeasuredVirtualizer } from '@/composables/useMeasuredVirtualizer'
import { t } from '@/lib/i18n'
import { formatBytes } from '@/presentation/format'
import type { ScannedFile } from '@/types/merge'

const props = defineProps<{
  files: readonly ScannedFile[]
}>()

const emit = defineEmits<{ remove: [path: string] }>()
const scrollRef = ref<HTMLElement | null>(null)

const { virtualizer, measureRow } = useMeasuredVirtualizer({
  scrollRef,
  count: () => props.files.length,
  getItemKey: (index) => props.files[index]?.path ?? index,
  estimateSize: () => 58,
  overscan: 10,
})
</script>

<template>
  <div ref="scrollRef" data-testid="batch-file-list" class="min-h-0 flex-1 overflow-y-auto p-2.5">
    <div class="relative w-full" :style="{ height: `${virtualizer.getTotalSize()}px` }">
      <div
        v-for="vRow in virtualizer.getVirtualItems()"
        :key="String(vRow.key)"
        :ref="measureRow"
        :data-index="vRow.index"
        class="absolute top-0 left-0 w-full pb-1.5"
        :style="{ transform: `translateY(${vRow.start}px)` }"
      >
        <ListItem interactive>
          <template #leading>
            <FileText class="size-4 shrink-0 text-tone-brand-fg" aria-hidden="true" />
          </template>

          <div class="truncate text-control font-medium text-foreground">
            {{ files[vRow.index]!.name }}
          </div>
          <div class="truncate font-mono text-micro text-muted-foreground">
            {{ files[vRow.index]!.path }}
          </div>

          <template #meta>
            <StatusBadge tone="neutral" variant="soft" mono>
              {{ files[vRow.index]!.encoding.charset }}
            </StatusBadge>
            <span
              class="w-16 shrink-0 text-right font-mono text-micro text-muted-foreground tabular-nums"
            >
              {{ formatBytes(files[vRow.index]!.size) }}
            </span>
          </template>

          <template #actions>
            <AppButton
              type="button"
              variant="ghost"
              size="icon-xs"
              :aria-label="t('batch.removeFileAria')"
              @click="emit('remove', files[vRow.index]!.path)"
            >
              <Trash2 class="size-3.5" aria-hidden="true" />
            </AppButton>
          </template>
        </ListItem>
      </div>
    </div>
  </div>
</template>
