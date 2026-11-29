<script setup lang="ts">
import { computed, onUnmounted } from 'vue'
import { Check, Loader2, RefreshCw, Sparkles } from '@lucide/vue'
import AppButton from '@/components/base/button/AppButton.vue'
import StateText from '@/components/common/StateText.vue'
import { buildUpdateActionViewModel } from '@/presentation/update'
import { useUpdateStore } from '@/stores/useUpdateStore'

const UP_TO_DATE_BUTTON_STYLE =
  'border-tone-success-border bg-tone-success-soft text-tone-success-fg disabled:opacity-100 dark:border-tone-success-border dark:bg-tone-success-soft'

const ICON_TRANSITION_STYLE =
  '[grid-area:1/1] size-3.5 transition-[opacity,scale,filter] duration-200 ease-[cubic-bezier(0.2,0,0,1)]'

const updateStore = useUpdateStore()

const action = computed(() =>
  buildUpdateActionViewModel({
    phase: updateStore.phase,
    updateInfo: updateStore.info,
    isChecking: updateStore.isChecking,
    upToDateFeedback: updateStore.upToDateFeedback,
  }),
)

onUnmounted(() => {
  updateStore.clearUpToDateFeedback()
})
</script>

<template>
  <AppButton
    v-if="action.opensUpdater"
    size="sm"
    data-testid="about-show-update"
    :data-state="action.state"
    :aria-busy="action.busy || undefined"
    @click="updateStore.openUpdater()"
  >
    <Loader2 v-if="action.busy" class="size-3.5 motion-safe:animate-spin" aria-hidden="true" />
    <Sparkles v-else class="size-3.5" aria-hidden="true" />
    <span>{{ action.label }}</span>
  </AppButton>

  <AppButton
    v-else
    variant="outline"
    size="sm"
    data-testid="about-check-update"
    :data-state="action.state"
    :aria-busy="action.busy || undefined"
    aria-live="polite"
    :disabled="action.disabled"
    :class="action.state === 'up-to-date' ? UP_TO_DATE_BUTTON_STYLE : ''"
    @click="updateStore.check({ inline: true })"
  >
    <span class="inline-grid size-3.5 place-items-center" aria-hidden="true">
      <RefreshCw
        :class="[
          ICON_TRANSITION_STYLE,
          action.busy ? 'motion-safe:animate-spin' : '',
          action.state === 'up-to-date'
            ? 'scale-[0.25] opacity-0 blur-[4px]'
            : 'scale-100 opacity-100 blur-none',
        ]"
      />
      <Check
        :class="[
          ICON_TRANSITION_STYLE,
          action.state === 'up-to-date'
            ? 'scale-100 opacity-100 blur-none'
            : 'scale-[0.25] opacity-0 blur-[4px]',
        ]"
      />
    </span>
    <StateText :text="action.label" :transition-key="action.state" />
  </AppButton>
</template>
