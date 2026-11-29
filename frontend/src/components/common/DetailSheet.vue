<script setup lang="ts">
import type { HTMLAttributes } from 'vue'
import { X } from '@lucide/vue'
import { useDetailSheet } from '@/composables/useDetailSheet'
import { cn } from '@/lib/utils'
import { hasOpenOverlay } from '@/utils/dom'

const props = defineProps<{
  /** 当前展示条目的 ID；为空时关闭抽屉。 */
  itemId?: string
  closeLabel: string
  testId?: string
  bodyClass?: HTMLAttributes['class']
}>()

const emit = defineEmits<{ close: [] }>()

const { setSheet, regionId } = useDetailSheet(
  () => props.itemId,
  () => emit('close'),
)

const handleEscape = () => {
  if (typeof document !== 'undefined' && hasOpenOverlay(document)) return
  emit('close')
}
</script>

<template>
  <Transition
    enter-active-class="transition-[translate,opacity] duration-200 ease-out"
    enter-from-class="translate-x-full opacity-0"
    enter-to-class="translate-x-0 opacity-100"
    leave-active-class="transition-[translate,opacity] duration-150 ease-out"
    leave-from-class="translate-x-0 opacity-100"
    leave-to-class="translate-x-full opacity-0"
  >
    <aside
      v-if="itemId"
      :ref="setSheet"
      :data-testid="testId"
      role="region"
      :aria-labelledby="regionId"
      tabindex="-1"
      class="absolute inset-y-0 right-0 z-20 flex h-full w-(--layout-sheet-width) max-w-[85vw] flex-col border-l border-border bg-card shadow-[var(--shadow-overlay)] outline-none"
      @keydown.esc.stop.prevent="handleEscape"
    >
      <div
        class="flex items-center justify-between gap-3 border-b border-border-subtle px-5 py-3.5"
      >
        <slot name="header" :title-id="regionId" />
        <button
          type="button"
          :aria-label="closeLabel"
          class="inline-flex size-7 shrink-0 cursor-pointer items-center justify-center rounded-lg text-muted-foreground transition-[color,background-color,scale] duration-150 outline-none hover:bg-muted hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/40 active:scale-[0.96]"
          @click="emit('close')"
        >
          <X class="size-4" aria-hidden="true" />
        </button>
      </div>
      <div
        :class="
          cn(
            'dialog-scroll-body flex-1 space-y-4 overflow-y-auto px-5 py-4 text-caption [scrollbar-gutter:stable]',
            bodyClass,
          )
        "
      >
        <slot />
      </div>
      <div v-if="$slots.footer" class="border-t border-border-subtle bg-muted/40 px-5 py-3">
        <slot name="footer" />
      </div>
    </aside>
  </Transition>
</template>
