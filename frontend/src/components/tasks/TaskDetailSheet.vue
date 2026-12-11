<script setup lang="ts">
import { computed } from 'vue'
import { ExternalLink, FolderOpen, RotateCcw, XCircle } from '@lucide/vue'
import AppButton from '@/components/base/button/AppButton.vue'
import DetailSheet from '@/components/common/DetailSheet.vue'
import InlineAlert from '@/components/common/InlineAlert.vue'
import OptionGroup from '@/components/common/OptionGroup.vue'
import PanelSection from '@/components/common/PanelSection.vue'
import TaskStatusBadge from '@/components/tasks/TaskStatusBadge.vue'
import { t } from '@/lib/i18n'
import { formatBytes, formatDateTime } from '@/presentation/format'
import { getSplitModeLabel, getTaskKindLabel } from '@/presentation/task'
import type { TaskRecord, TaskSummary } from '@/types/task'

const props = defineProps<{
  task?: TaskSummary
  detail?: TaskRecord | null
  detailLoading?: boolean
  detailError?: boolean
}>()

const emit = defineEmits<{
  close: []
  cancel: [id: string]
  retry: [id: string]
  reveal: [path: string]
  open: [path: string]
}>()

const matchedDetail = computed(() =>
  props.task && props.detail?.id === props.task.id ? props.detail : null,
)
const outputFormat = computed(
  () => props.task?.outputFormat || matchedDetail.value?.recipe.output.format || '—',
)
const splitModeLabel = computed(() =>
  getSplitModeLabel(props.task?.splitMode || matchedDetail.value?.recipe.split.mode),
)
const files = computed(() => matchedDetail.value?.files ?? [])
const displayFileCount = computed(() =>
  matchedDetail.value ? files.value.length : (props.task?.fileCount ?? 0),
)
const showLoadingFiles = computed(
  () => Boolean(props.detailLoading) && !matchedDetail.value && (props.task?.fileCount ?? 0) > 0,
)
</script>

<template>
  <DetailSheet
    :item-id="task?.id"
    :close-label="t('tasks.detail.closeAria')"
    test-id="task-detail-sheet"
    @close="emit('close')"
  >
    <template v-if="task" #header="{ titleId }">
      <div class="min-w-0 space-y-1">
        <h3 :id="titleId" class="truncate text-body font-semibold text-foreground">
          {{ task.name }}
        </h3>
        <div class="flex items-center gap-2">
          <TaskStatusBadge :status="task.status" />
          <span class="text-micro text-muted-foreground">{{ getTaskKindLabel(task.kind) }}</span>
        </div>
      </div>
    </template>

    <template v-if="task">
      <InlineAlert
        v-if="task.needsReview"
        tone="warning"
        :message="t('tasks.detail.needsReviewAlert')"
      />

      <InlineAlert
        v-if="task.errorDetail || task.errorCode"
        tone="danger"
        :message="task.errorDetail || task.errorCode"
      />

      <PanelSection :title="t('tasks.detail.summarySection')">
        <OptionGroup inset :divided="false" class="space-y-2.5 p-3">
          <dl class="space-y-1.5 text-caption">
            <div class="flex justify-between gap-2">
              <dt class="text-muted-foreground">{{ t('tasks.detail.formatLabel') }}</dt>
              <dd class="font-mono uppercase text-foreground">{{ outputFormat }}</dd>
            </div>
            <div class="flex justify-between gap-2">
              <dt class="text-muted-foreground">{{ t('tasks.detail.splitLabel') }}</dt>
              <dd class="text-foreground">{{ splitModeLabel }}</dd>
            </div>
            <div v-if="task.totalSize" class="flex justify-between gap-2">
              <dt class="text-muted-foreground">{{ t('tasks.detail.totalSizeLabel') }}</dt>
              <dd class="font-mono tabular-nums text-foreground">
                {{ formatBytes(task.totalSize) }}
              </dd>
            </div>
            <div class="flex justify-between gap-2">
              <dt class="text-muted-foreground">{{ t('tasks.detail.createdAtLabel') }}</dt>
              <dd class="tabular-nums text-foreground">{{ formatDateTime(task.createdAt) }}</dd>
            </div>
            <div v-if="task.finishedAt" class="flex justify-between gap-2">
              <dt class="text-muted-foreground">{{ t('tasks.detail.finishedAtLabel') }}</dt>
              <dd class="tabular-nums text-foreground">{{ formatDateTime(task.finishedAt) }}</dd>
            </div>
          </dl>

          <AppButton
            v-if="task.outputDir"
            size="xs"
            variant="outline"
            class="w-full"
            @click="emit('reveal', task.outputDir)"
          >
            <FolderOpen class="size-3.5" aria-hidden="true" />
            <span>{{ t('tasks.actions.openOutputDir') }}</span>
          </AppButton>
        </OptionGroup>
      </PanelSection>

      <PanelSection :title="t('tasks.detail.filesSection', { count: String(displayFileCount) })">
        <OptionGroup
          v-if="showLoadingFiles"
          inset
          :divided="false"
          data-testid="task-detail-files-loading"
          class="px-3 py-4 text-center text-micro text-muted-foreground"
        >
          {{ t('tasks.detail.loadingFiles') }}
        </OptionGroup>

        <OptionGroup
          v-else-if="detailError"
          inset
          :divided="false"
          data-testid="task-detail-files-error"
          class="px-3 py-4 text-center text-micro text-muted-foreground"
        >
          {{ t('tasks.detail.detailUnavailable') }}
        </OptionGroup>

        <OptionGroup
          v-else-if="files.length === 0"
          inset
          :divided="false"
          class="px-3 py-4 text-center text-micro text-muted-foreground"
        >
          {{ t('tasks.detail.noFiles') }}
        </OptionGroup>

        <OptionGroup v-else>
          <div
            v-for="file in files"
            :key="file.path"
            class="flex items-center justify-between gap-2 px-3 py-2"
          >
            <div class="min-w-0 flex-1">
              <div class="truncate font-mono text-caption text-foreground">{{ file.fileName }}</div>
              <div class="font-mono text-micro text-muted-foreground tabular-nums">
                {{ formatBytes(file.size) }}
              </div>
            </div>
            <div class="flex shrink-0 items-center gap-1">
              <AppButton
                size="icon-xs"
                variant="ghost"
                :aria-label="t('tasks.actions.revealFile')"
                :title="t('tasks.actions.revealFile')"
                @click="emit('reveal', file.path)"
              >
                <FolderOpen class="size-3.5" aria-hidden="true" />
              </AppButton>
              <AppButton
                size="icon-xs"
                variant="ghost"
                :aria-label="t('tasks.actions.openFile')"
                :title="t('tasks.actions.openFile')"
                @click="emit('open', file.path)"
              >
                <ExternalLink class="size-3.5" aria-hidden="true" />
              </AppButton>
            </div>
          </div>
        </OptionGroup>
      </PanelSection>
    </template>

    <template v-if="task" #footer>
      <div class="flex items-center justify-end gap-2">
        <AppButton
          v-if="task.status === 'queued' || task.status === 'running'"
          size="sm"
          variant="outline"
          @click="emit('cancel', task.id)"
        >
          <XCircle class="size-3.5" aria-hidden="true" />
          <span>{{ t('tasks.actions.cancel') }}</span>
        </AppButton>
        <AppButton
          v-if="task.status === 'failed' || task.status === 'cancelled'"
          size="sm"
          @click="emit('retry', task.id)"
        >
          <RotateCcw class="size-3.5" aria-hidden="true" />
          <span>{{ t('tasks.actions.retry') }}</span>
        </AppButton>
      </div>
    </template>
  </DetailSheet>
</template>
