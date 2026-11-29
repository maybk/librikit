<script setup lang="ts">
import { computed } from 'vue'
import { ChevronRight } from '@lucide/vue'
import { t } from '@/lib/i18n'

const props = withDefaults(
  defineProps<{
    collapsed: boolean
    shortcutModifier?: string
  }>(),
  { shortcutModifier: 'Ctrl+' },
)

const emit = defineEmits<{
  toggle: []
}>()

const label = computed(() =>
  props.collapsed ? t('workbench.preview.showStepPanel') : t('workbench.preview.hideStepPanel'),
)

const tooltip = computed(() => `${label.value} (${props.shortcutModifier}\\)`)
</script>

<template>
  <div class="pointer-events-none relative z-20 w-0 shrink-0">
    <button
      type="button"
      data-testid="workbench-toggle-step-panel"
      :aria-expanded="!collapsed"
      :aria-label="label"
      :title="tooltip"
      :class="[
        'pointer-events-auto absolute top-1/2 flex -translate-y-1/2 cursor-pointer items-center justify-center border border-border bg-card/90 text-muted-foreground shadow-[var(--shadow-control)] backdrop-blur-sm transition-[opacity,background-color,color,border-color,box-shadow,transform] duration-150 ease-out outline-none before:absolute before:-inset-x-1.5 before:-inset-y-1.5 before:content-[\'\'] hover:border-border-strong hover:bg-card hover:text-foreground hover:opacity-100 hover:shadow-sm focus-visible:opacity-100 focus-visible:ring-2 focus-visible:ring-ring/45 active:scale-[0.96]',
        collapsed
          ? 'right-0 h-12 w-5 rounded-l-full rounded-r-none border-r-0 pl-0.5 opacity-80'
          : 'left-0 h-11 w-4 -translate-x-1/2 rounded-full opacity-65',
      ]"
      @click="emit('toggle')"
    >
      <ChevronRight
        :class="['size-3.5 transition-transform duration-150 ease-out', collapsed && 'rotate-180']"
        aria-hidden="true"
      />
    </button>
  </div>
</template>
