<script setup lang="ts">
import { useTemplateRef, type HTMLAttributes } from 'vue'
import { Search, X } from '@lucide/vue'
import AppInput, { type AppInputSize } from '@/components/base/AppInput.vue'
import { t } from '@/lib/i18n'
import { cn } from '@/lib/utils'

export type SearchFieldSize = AppInputSize | 'xs'
export type SearchFieldVariant = 'default' | 'flat'

const modelValue = defineModel<string>({ required: true })

const props = withDefaults(
  defineProps<{
    placeholder?: string
    size?: SearchFieldSize
    variant?: SearchFieldVariant
    toolbar?: boolean
    invalid?: boolean
    disabled?: boolean
    hideIcon?: boolean
    clearable?: boolean
    inputType?: 'search' | 'text'
    clearLabel?: string
    testId?: string
    class?: HTMLAttributes['class']
  }>(),
  {
    placeholder: undefined,
    size: 'sm',
    variant: 'default',
    toolbar: false,
    invalid: false,
    disabled: false,
    hideIcon: false,
    clearable: true,
    inputType: 'search',
    clearLabel: undefined,
    testId: undefined,
    class: undefined,
  },
)

const emit = defineEmits<{
  keydown: [event: KeyboardEvent]
}>()

const rootRef = useTemplateRef<HTMLElement>('rootRef')

const focus = (selectAll = false) => {
  const input = rootRef.value?.querySelector('input')
  if (!(input instanceof HTMLInputElement)) return
  input.focus()
  if (selectAll && input.value) input.select()
}

defineExpose({ focus })
</script>

<template>
  <div
    ref="rootRef"
    :class="
      cn(
        'flex min-w-0 items-center border transition-[border-color,box-shadow,background-color] duration-150',
        props.variant === 'flat'
          ? [
              'gap-1 rounded-sm bg-card shadow-none dark:bg-background/55 dark:has-[input:focus-visible]:bg-card',
              props.invalid
                ? 'border-tone-danger-border has-[input:focus-visible]:border-tone-danger-solid has-[input:focus-visible]:ring-1 has-[input:focus-visible]:ring-tone-danger-soft'
                : [
                    'border-input has-[input:focus-visible]:border-ring has-[input:focus-visible]:ring-1 has-[input:focus-visible]:ring-ring/25',
                    !props.disabled && 'hover:border-border-strong',
                  ],
            ]
          : [
              'gap-1.5 rounded-lg bg-card shadow-[var(--shadow-control)] dark:bg-background/55 dark:has-[input:focus-visible]:bg-card',
              props.invalid
                ? 'border-tone-danger-border has-[input:focus-visible]:border-tone-danger-solid has-[input:focus-visible]:ring-3 has-[input:focus-visible]:ring-tone-danger-soft'
                : [
                    'border-input has-[input:focus-visible]:border-ring has-[input:focus-visible]:ring-3 has-[input:focus-visible]:ring-ring/20',
                    !props.disabled && 'hover:border-border',
                  ],
            ],
        props.disabled && 'cursor-not-allowed',
        props.size === 'xs'
          ? ['h-6.5', $slots.suffix ? 'pr-0.5 pl-2' : 'px-2']
          : [props.size === 'sm' ? 'h-8' : 'h-9', $slots.suffix ? 'pr-1 pl-2.5' : 'px-2.5'],
        props.toolbar && ($slots.suffix ? 'max-w-72 min-w-48 flex-1' : 'max-w-56 min-w-40 flex-1'),
        props.class,
      )
    "
  >
    <Search
      v-if="!props.hideIcon"
      class="size-3.5 shrink-0 text-muted-foreground"
      aria-hidden="true"
    />
    <AppInput
      :model-value="modelValue"
      :type="props.inputType"
      :size="props.size === 'default' ? 'default' : 'sm'"
      :disabled="props.disabled"
      :data-testid="props.testId"
      :placeholder="props.placeholder || t('common.searchPlaceholder')"
      :aria-label="props.placeholder || t('common.searchPlaceholder')"
      :aria-invalid="props.invalid || undefined"
      class="h-full flex-1 border-0 bg-transparent px-0 py-0 shadow-none focus-visible:border-transparent focus-visible:ring-0 disabled:bg-transparent dark:bg-transparent dark:focus-visible:bg-transparent dark:disabled:bg-transparent [&::-webkit-search-cancel-button]:hidden [&::-webkit-search-decoration]:hidden"
      @update:model-value="modelValue = String($event)"
      @keydown="emit('keydown', $event)"
    />
    <button
      v-if="props.clearable && modelValue && !props.disabled"
      type="button"
      :aria-label="props.clearLabel || t('common.clearSearch')"
      :class="[
        'relative inline-flex size-5 shrink-0 cursor-pointer items-center justify-center rounded-sm text-muted-foreground transition-[color,background-color,scale] duration-150 outline-none hover:bg-muted hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/40 active:scale-[0.96]',
        !$slots.suffix && 'after:absolute after:-inset-1',
      ]"
      @click="modelValue = ''"
    >
      <X class="size-3" aria-hidden="true" />
    </button>
    <slot name="suffix" />
  </div>
</template>
