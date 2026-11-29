<script setup lang="ts">
import { BookOpenText, BookPlus } from '@lucide/vue'
import AppButton from '@/components/base/button/AppButton.vue'
import EmptyState from '@/components/common/EmptyState.vue'
import { t } from '@/lib/i18n'

withDefaults(
  defineProps<{
    busy?: boolean
  }>(),
  { busy: false },
)

const emit = defineEmits<{
  'add-book': []
}>()
</script>

<template>
  <section
    data-testid="workbench-hub-empty"
    class="flex flex-1 flex-col items-center justify-center rounded-2xl border border-dashed border-border-strong bg-card px-6 py-10 shadow-[var(--shadow-card)]"
  >
    <EmptyState
      :icon="BookOpenText"
      :title="t('workbench.emptyTitle')"
      :description="t('workbench.emptyDesc')"
    >
      <template #actions>
        <AppButton
          size="sm"
          data-testid="workbench-add-book-btn"
          :disabled="busy"
          @click="emit('add-book')"
        >
          <BookPlus class="size-3.5" aria-hidden="true" />
          <span>{{ t('workbench.addBookBtn') }}</span>
        </AppButton>
      </template>
    </EmptyState>
  </section>
</template>
