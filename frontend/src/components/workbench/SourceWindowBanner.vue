<script setup lang="ts">
import { Loader2 } from '@lucide/vue'
import AppButton from '@/components/base/button/AppButton.vue'

withDefaults(
  defineProps<{
    message: string
    buttonLabel: string
    loading?: boolean
    showSpinner?: boolean
    testId: string
  }>(),
  { loading: false, showSpinner: false },
)

const emit = defineEmits<{ action: [] }>()
</script>

<template>
  <div
    class="mx-1.5 flex items-center justify-between gap-3 rounded-lg border border-border bg-card px-3.5 py-2 text-caption"
  >
    <span class="text-muted-foreground">{{ message }}</span>
    <AppButton
      size="xs"
      variant="outline"
      :disabled="loading"
      :data-testid="testId"
      @click="emit('action')"
    >
      <Loader2
        v-if="showSpinner && loading"
        class="size-3.5 motion-safe:animate-spin"
        aria-hidden="true"
      />
      <span>{{ buttonLabel }}</span>
    </AppButton>
  </div>
</template>
