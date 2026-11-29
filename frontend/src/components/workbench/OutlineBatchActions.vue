<script setup lang="ts">
import { Merge } from '@lucide/vue'
import AppButton from '@/components/base/button/AppButton.vue'
import type { MergeSelectionCheck } from '@/domain/workbench'
import { t } from '@/lib/i18n'

defineProps<{ selectedCount: number; mergeCheck: MergeSelectionCheck }>()
const emit = defineEmits<{ clear: []; merge: []; include: []; exclude: [] }>()
</script>

<template>
  <div
    data-testid="outline-batch-bar"
    class="space-y-1.5 rounded-lg bg-tone-brand-soft/60 px-2 py-1.5 text-micro"
  >
    <div class="flex flex-wrap items-center gap-1">
      <span class="font-medium text-tone-brand-fg tabular-nums">
        {{ t('workbench.outline.selectedCount', { count: String(selectedCount) }) }}
      </span>
      <span class="flex-1" />
      <AppButton size="xs" variant="ghost" @click="emit('clear')">
        {{ t('workbench.outline.clearSelection') }}
      </AppButton>
    </div>
    <div class="flex flex-wrap items-center gap-1">
      <AppButton
        size="xs"
        variant="outline"
        :disabled="!mergeCheck.canMerge"
        :title="!mergeCheck.canMerge ? t('workbench.outline.mergeAdjacentHint') : undefined"
        data-testid="outline-merge-selected-btn"
        @click="emit('merge')"
      >
        <Merge class="size-3" aria-hidden="true" />
        <span>{{ t('workbench.outline.mergeSelectedBtn') }}</span>
      </AppButton>
      <AppButton size="xs" variant="outline" @click="emit('include')">
        {{ t('workbench.disposition.include') }}
      </AppButton>
      <AppButton size="xs" variant="outline" @click="emit('exclude')">
        {{ t('workbench.disposition.exclude') }}
      </AppButton>
    </div>
    <p
      v-if="selectedCount >= 2 && mergeCheck.reason === 'nonAdjacent'"
      class="text-micro text-muted-foreground"
    >
      {{ t('workbench.outline.mergeAdjacentHint') }}
    </p>
  </div>
</template>
