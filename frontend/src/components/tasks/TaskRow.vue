<script setup lang="ts">
import { AlertTriangle, RotateCcw, Trash2, XCircle } from '@lucide/vue'
import AppButton from '@/components/base/button/AppButton.vue'
import ListItem from '@/components/common/ListItem.vue'
import StatusBadge from '@/components/common/StatusBadge.vue'
import TaskStatusBadge from '@/components/tasks/TaskStatusBadge.vue'
import { t } from '@/lib/i18n'
import { formatBytes, formatDateTime } from '@/presentation/format'
import { getTaskKindLabel } from '@/presentation/task'
import type { TaskRecord } from '@/types/task'

defineProps<{
  task: TaskRecord
  selected: boolean
}>()

const emit = defineEmits<{
  select: []
  cancel: []
  retry: []
  delete: []
}>()
</script>

<template>
  <ListItem
    interactive
    :selected="selected"
    :test-id="`task-row-${task.id}`"
    class="cursor-pointer px-3.5 py-2.5"
    @click="emit('select')"
  >
    <div class="space-y-1">
      <div class="flex items-center gap-2">
        <span class="truncate text-control font-medium text-foreground">{{ task.name }}</span>
        <StatusBadge tone="neutral" variant="soft">{{ getTaskKindLabel(task.kind) }}</StatusBadge>
        <StatusBadge
          v-if="task.persistenceWarning"
          tone="warning"
          :title="t('tasks.persistenceWarningHint')"
        >
          {{ t('tasks.persistenceWarning') }}
        </StatusBadge>
        <StatusBadge v-if="task.needsReview" tone="warning">
          <AlertTriangle class="size-3" aria-hidden="true" />
          <span>{{ t('tasks.needsReviewBadge') }}</span>
        </StatusBadge>
      </div>

      <div class="flex items-center gap-3 text-micro text-muted-foreground tabular-nums">
        <span>{{ formatDateTime(task.createdAt) }}</span>
        <span v-if="task.files && task.files.length > 0">
          {{ task.files.length }} · {{ formatBytes(task.totalSize) }}
        </span>
        <span v-if="task.errorDetail" class="truncate text-tone-danger-fg">
          {{ task.errorDetail }}
        </span>
      </div>

      <div
        v-if="task.status === 'running' || task.status === 'queued'"
        class="h-1.5 w-full max-w-sm overflow-hidden rounded-full bg-muted"
      >
        <div
          class="h-full rounded-full bg-tone-brand-solid transition-[width] duration-200"
          :style="{ width: `${Math.min(100, Math.max(0, task.progress))}%` }"
        />
      </div>
    </div>

    <template #meta>
      <span
        v-if="task.status === 'running'"
        class="font-mono text-micro text-muted-foreground tabular-nums"
      >
        {{ task.progress }}%
      </span>
      <TaskStatusBadge :status="task.status" />
    </template>

    <template #actions>
      <AppButton
        v-if="task.status === 'queued' || task.status === 'running'"
        type="button"
        variant="ghost"
        size="icon-xs"
        :aria-label="t('tasks.actions.cancel')"
        :title="t('tasks.actions.cancel')"
        :data-testid="`task-cancel-${task.id}`"
        @click.stop="emit('cancel')"
      >
        <XCircle class="size-3.5" aria-hidden="true" />
      </AppButton>

      <AppButton
        v-if="task.status === 'failed' || task.status === 'cancelled'"
        type="button"
        variant="ghost"
        size="icon-xs"
        :aria-label="t('tasks.actions.retry')"
        :title="t('tasks.actions.retry')"
        :data-testid="`task-retry-${task.id}`"
        @click.stop="emit('retry')"
      >
        <RotateCcw class="size-3.5" aria-hidden="true" />
      </AppButton>

      <AppButton
        v-if="
          task.status === 'completed' || task.status === 'failed' || task.status === 'cancelled'
        "
        type="button"
        variant="ghost"
        size="icon-xs"
        :aria-label="t('tasks.actions.delete')"
        :title="t('tasks.actions.delete')"
        :data-testid="`task-delete-${task.id}`"
        @click.stop="emit('delete')"
      >
        <Trash2 class="size-3.5" aria-hidden="true" />
      </AppButton>
    </template>
  </ListItem>
</template>
