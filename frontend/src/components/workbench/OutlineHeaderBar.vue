<script setup lang="ts">
import { computed } from 'vue'
import { ListChecks } from '@lucide/vue'
import AppButton from '@/components/base/button/AppButton.vue'
import SearchField from '@/components/common/SearchField.vue'
import OutlineBatchActions from '@/components/workbench/OutlineBatchActions.vue'
import type { MergeSelectionCheck } from '@/domain/workbench'
import { t } from '@/lib/i18n'

const query = defineModel<string>('query', { required: true })

const props = defineProps<{
  batchSelectMode: boolean
  selectedCount: number
  totalChapters: number
  mergeCheck: MergeSelectionCheck
}>()

const emit = defineEmits<{
  'toggle-batch-select': []
  'clear-multi': []
  'merge-selected': []
  'delete-selected': []
}>()

const showBatchBar = computed(() => props.batchSelectMode || props.selectedCount > 1)
</script>

<template>
  <div class="space-y-2 border-b border-border p-2.5">
    <div class="flex items-center justify-between gap-2 px-1">
      <span class="text-caption font-semibold text-foreground">{{
        t('workbench.outline.title')
      }}</span>
      <div class="flex items-center gap-1.5">
        <span class="text-micro text-muted-foreground">{{
          t('workbench.outline.renameHint')
        }}</span>
        <AppButton
          size="xs"
          :variant="batchSelectMode ? 'secondary' : 'ghost'"
          :aria-pressed="batchSelectMode"
          :aria-label="t('workbench.outline.batchSelectAria')"
          :title="t('workbench.outline.batchSelectAria')"
          data-testid="outline-batch-select-toggle"
          class="h-6 px-1.5"
          @click="emit('toggle-batch-select')"
        >
          <ListChecks class="size-3.5" aria-hidden="true" />
          <span>{{ t('workbench.outline.batchSelectBtn') }}</span>
        </AppButton>
      </div>
    </div>

    <SearchField
      v-model="query"
      :placeholder="t('workbench.outline.searchPlaceholder')"
      test-id="outline-search-input"
    />

    <OutlineBatchActions
      v-if="showBatchBar"
      :selected-count="selectedCount"
      :total-chapters="totalChapters"
      :merge-check="mergeCheck"
      @clear="emit('clear-multi')"
      @merge="emit('merge-selected')"
      @delete-selected="emit('delete-selected')"
    />
  </div>
</template>
