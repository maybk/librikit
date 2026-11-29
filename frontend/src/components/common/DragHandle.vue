<script setup lang="ts">
import { nextTick, useTemplateRef } from 'vue'
import { GripVertical } from '@lucide/vue'
import { cn } from '@/lib/utils'

const props = withDefaults(
  defineProps<{
    label: string
    disabled?: boolean
    canMoveUp?: boolean
    canMoveDown?: boolean
    size?: 'sm' | 'md'
    testId?: string
  }>(),
  {
    disabled: false,
    canMoveUp: false,
    canMoveDown: false,
    size: 'md',
    testId: 'drag-handle',
  },
)

const emit = defineEmits<{
  moveUp: []
  moveDown: []
}>()

const buttonRef = useTemplateRef<HTMLButtonElement>('buttonRef')

const handleKeydown = (event: KeyboardEvent) => {
  if (props.disabled) return
  if (event.key === 'ArrowUp' && props.canMoveUp) {
    event.preventDefault()
    emit('moveUp')
    void nextTick(() => buttonRef.value?.focus())
  } else if (event.key === 'ArrowDown' && props.canMoveDown) {
    event.preventDefault()
    emit('moveDown')
    void nextTick(() => buttonRef.value?.focus())
  }
}
</script>

<template>
  <button
    ref="buttonRef"
    type="button"
    :data-testid="testId"
    :data-drag-handle="disabled ? undefined : ''"
    :disabled="disabled"
    :tabindex="disabled ? -1 : 0"
    :aria-label="label"
    :title="disabled ? undefined : label"
    :class="
      cn(
        'inline-flex shrink-0 items-center justify-center rounded-md text-muted-foreground/55 transition-colors outline-none select-none focus-visible:ring-2 focus-visible:ring-ring/40 enabled:cursor-grab enabled:hover:bg-muted enabled:hover:text-foreground enabled:active:cursor-grabbing disabled:pointer-events-none disabled:opacity-25',
        size === 'sm' ? 'size-5' : 'size-6',
      )
    "
    @click.stop
    @keydown="handleKeydown"
  >
    <GripVertical :class="size === 'sm' ? 'size-3.5' : 'size-4'" aria-hidden="true" />
  </button>
</template>
