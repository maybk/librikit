<script setup lang="ts">
import { computed } from 'vue'
import StatusBadge from '@/components/common/StatusBadge.vue'
import { getTaskStatusMeta } from '@/presentation/task'
import type { TaskStatus } from '@/types/task'

const props = defineProps<{
  status: TaskStatus
}>()

const meta = computed(() => getTaskStatusMeta(props.status))
</script>

<template>
  <StatusBadge :tone="meta.tone" :pulse="meta.pulse" dot>
    {{ meta.label }}
  </StatusBadge>
</template>
