<script setup lang="ts">
import { computed, onMounted, onUnmounted, ref } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { ListChecks, Loader2, Trash2, X } from '@lucide/vue'
import AppButton from '@/components/base/button/AppButton.vue'
import DataPanel from '@/components/common/DataPanel.vue'
import EmptyState from '@/components/common/EmptyState.vue'
import FacetedFilter, { type FacetedFilterOption } from '@/components/common/FacetedFilter.vue'
import SearchField from '@/components/common/SearchField.vue'
import StatusBadge from '@/components/common/StatusBadge.vue'
import TaskDetailSheet from '@/components/tasks/TaskDetailSheet.vue'
import TaskRow from '@/components/tasks/TaskRow.vue'
import { useMeasuredVirtualizer } from '@/composables/useMeasuredVirtualizer'
import { t } from '@/lib/i18n'
import { useSystemStore } from '@/stores/useSystemStore'
import { useTasksStore } from '@/stores/useTasksStore'

const route = useRoute()
const router = useRouter()
const tasksStore = useTasksStore()
const systemStore = useSystemStore()

const query = ref('')
const statusFilter = ref<string[]>([])
const kindFilter = ref<string[]>([])
const clearingFinished = ref(false)
const scrollRef = ref<HTMLElement | null>(null)

onMounted(() => {
  if (!tasksStore.loaded) void tasksStore.loadTasks()
})

onUnmounted(() => {
  void tasksStore.selectTaskDetail(undefined)
})

const batchFilter = computed(() =>
  typeof route.query.batch === 'string' && route.query.batch.trim() ? route.query.batch.trim() : '',
)

const statusOptions = computed<FacetedFilterOption[]>(() => [
  { value: 'running', label: t('tasks.status.running'), tone: 'info' },
  { value: 'queued', label: t('tasks.status.queued'), tone: 'warning' },
  { value: 'completed', label: t('tasks.status.completed'), tone: 'success' },
  { value: 'failed', label: t('tasks.status.failed'), tone: 'danger' },
  { value: 'cancelled', label: t('tasks.status.cancelled'), tone: 'neutral' },
])

const kindOptions = computed<FacetedFilterOption[]>(() => [
  { value: 'single', label: t('tasks.kind.single') },
  { value: 'merge', label: t('tasks.kind.merge') },
  { value: 'batch', label: t('tasks.kind.batch') },
])

const filteredTasks = computed(() => {
  const q = query.value.trim().toLowerCase()
  const statuses = new Set(statusFilter.value)
  const kinds = new Set(kindFilter.value)
  return tasksStore.tasks.filter((item) => {
    if (batchFilter.value && item.batchId !== batchFilter.value) return false
    if (statuses.size > 0 && !statuses.has(item.status)) return false
    if (kinds.size > 0 && !kinds.has(item.kind)) return false
    if (q && !item.name.toLowerCase().includes(q)) return false
    return true
  })
})

const selectedTask = computed(() =>
  tasksStore.selectedDetailId ? tasksStore.getById(tasksStore.selectedDetailId) : undefined,
)

const { virtualizer, measureRow } = useMeasuredVirtualizer({
  scrollRef,
  count: () => filteredTasks.value.length,
  getItemKey: (index) => filteredTasks.value[index]?.id ?? index,
  estimateSize: () => 74,
  overscan: 8,
})

const clearBatchFilter = () => {
  void router.replace({ name: 'tasks', query: {} })
}

const handleClearFinished = async () => {
  if (clearingFinished.value) return
  clearingFinished.value = true
  try {
    await tasksStore.clearFinished()
  } finally {
    clearingFinished.value = false
  }
}
</script>

<template>
  <div class="relative flex h-full w-full overflow-hidden">
    <DataPanel page>
      <template #toolbar>
        <div class="flex flex-wrap items-center gap-2">
          <SearchField
            v-model="query"
            toolbar
            :placeholder="t('tasks.searchPlaceholder')"
            test-id="tasks-search-input"
          />
          <FacetedFilter
            v-model="statusFilter"
            :label="t('tasks.filterStatus')"
            :options="statusOptions"
            test-id="tasks-status-filter"
          />
          <FacetedFilter
            v-model="kindFilter"
            :label="t('tasks.filterKind')"
            :options="kindOptions"
            test-id="tasks-kind-filter"
          />
          <StatusBadge v-if="batchFilter" tone="brand" size="sm">
            <span>{{ t('tasks.filterBatchActive') }}</span>
            <button
              type="button"
              :aria-label="t('tasks.clearBatchFilter')"
              class="ml-1 cursor-pointer hover:opacity-75"
              @click="clearBatchFilter"
            >
              <X class="size-3" aria-hidden="true" />
            </button>
          </StatusBadge>
        </div>

        <AppButton
          v-if="tasksStore.finishedCount > 0"
          size="sm"
          variant="ghost"
          :disabled="clearingFinished"
          :aria-busy="clearingFinished || undefined"
          data-testid="tasks-clear-finished-btn"
          @click="handleClearFinished"
        >
          <Loader2
            v-if="clearingFinished"
            class="size-3.5 motion-safe:animate-spin"
            aria-hidden="true"
          />
          <Trash2 v-else class="size-3.5" aria-hidden="true" />
          <span>{{ t('tasks.clearFinishedBtn') }}</span>
        </AppButton>
      </template>

      <EmptyState
        v-if="filteredTasks.length === 0"
        :icon="ListChecks"
        :title="t('tasks.emptyTitle')"
        :description="t('tasks.emptyDesc')"
      >
        <template v-if="batchFilter" #actions>
          <AppButton size="sm" variant="outline" @click="clearBatchFilter">
            {{ t('tasks.clearBatchFilter') }}
          </AppButton>
        </template>
      </EmptyState>

      <div
        v-else
        ref="scrollRef"
        data-testid="tasks-list"
        class="min-h-0 flex-1 overflow-y-auto p-3"
      >
        <div class="relative w-full" :style="{ height: `${virtualizer.getTotalSize()}px` }">
          <div
            v-for="vRow in virtualizer.getVirtualItems()"
            :key="String(vRow.key)"
            :ref="measureRow"
            :data-index="vRow.index"
            class="absolute top-0 left-0 w-full pb-2"
            :style="{ transform: `translateY(${vRow.start}px)` }"
          >
            <TaskRow
              :task="filteredTasks[vRow.index]!"
              :selected="tasksStore.selectedDetailId === filteredTasks[vRow.index]!.id"
              @select="tasksStore.selectTaskDetail(filteredTasks[vRow.index]!.id)"
              @cancel="tasksStore.cancelTask(filteredTasks[vRow.index]!.id)"
              @retry="tasksStore.retryTask(filteredTasks[vRow.index]!.id)"
              @delete="tasksStore.deleteTask(filteredTasks[vRow.index]!.id)"
            />
          </div>
        </div>
      </div>
    </DataPanel>

    <TaskDetailSheet
      :task="selectedTask"
      :detail="tasksStore.selectedDetail"
      :detail-loading="tasksStore.detailLoading"
      :detail-error="tasksStore.detailError"
      @close="tasksStore.selectTaskDetail(undefined)"
      @cancel="tasksStore.cancelTask($event)"
      @retry="tasksStore.retryTask($event)"
      @reveal="systemStore.revealPath($event)"
      @open="systemStore.openPath($event)"
    />
  </div>
</template>
