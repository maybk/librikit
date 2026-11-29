<script setup lang="ts">
import { computed, ref, useTemplateRef, watch, type HTMLAttributes } from 'vue'
import { Check, ListFilter, Search, X } from '@lucide/vue'
import type { Tone } from '@/constants/tone'
import AppPopover from '@/components/base/AppPopover.vue'
import AppPopoverContent from '@/components/base/AppPopoverContent.vue'
import AppPopoverTrigger from '@/components/base/AppPopoverTrigger.vue'
import StatusDot from '@/components/common/StatusDot.vue'
import { t } from '@/lib/i18n'
import { cn } from '@/lib/utils'
import { listNavigationIndex } from '@/utils/listNavigation'

export interface FacetedFilterOption<T extends string = string> {
  value: T
  label: string
  tone?: Tone
  count?: number
  disabled?: boolean
}

const modelValue = defineModel<string[]>({ default: () => [] })

const props = withDefaults(
  defineProps<{
    label: string
    options: readonly FacetedFilterOption[]
    multiple?: boolean
    maxVisibleBadges?: number
    searchThreshold?: number
    searchPlaceholder?: string
    ariaLabel?: string
    testId?: string
    portalDisabled?: boolean
    class?: HTMLAttributes['class']
  }>(),
  {
    multiple: true,
    maxVisibleBadges: 2,
    searchThreshold: 6,
    searchPlaceholder: undefined,
    ariaLabel: undefined,
    testId: undefined,
    portalDisabled: false,
    class: undefined,
  },
)

const open = ref(false)
const filterQuery = ref('')
const listRef = useTemplateRef<HTMLElement>('listRef')

watch(open, (isOpen) => {
  if (!isOpen) filterQuery.value = ''
})

const selectedSet = computed(() => new Set(modelValue.value))

const selectedOptions = computed(() =>
  props.options.filter((opt) => selectedSet.value.has(opt.value)),
)

const hasSelection = computed(() => selectedOptions.value.length > 0)

const showSearch = computed(() => props.options.length > props.searchThreshold)

const visibleOptions = computed(() => {
  const q = filterQuery.value.trim().toLowerCase()
  if (!q) return props.options
  return props.options.filter((opt) => opt.label.toLowerCase().includes(q))
})

const toggleOption = (value: string) => {
  if (!props.multiple) {
    modelValue.value = selectedSet.value.has(value) ? [] : [value]
    open.value = false
    return
  }
  const next = new Set(modelValue.value)
  if (next.has(value)) next.delete(value)
  else next.add(value)
  modelValue.value = props.options.filter((opt) => next.has(opt.value)).map((opt) => opt.value)
}

const clearSelection = () => {
  modelValue.value = []
}

const handleOptionKeydown = (event: KeyboardEvent) => {
  const buttons = Array.from(
    listRef.value?.querySelectorAll<HTMLButtonElement>('button[role="option"]:not(:disabled)') ??
      [],
  )
  if (!buttons.length) return
  const current = buttons.findIndex((el) => el === document.activeElement)
  const next = listNavigationIndex(event.key, current, buttons.length, 5)
  if (next === undefined) return
  event.preventDefault()
  buttons[next]?.focus()
}
</script>

<template>
  <AppPopover v-model:open="open">
    <div
      :class="
        cn(
          'inline-flex h-8 shrink-0 items-center rounded-lg text-caption font-medium whitespace-nowrap transition-[border-color,background-color,color,box-shadow] duration-150 select-none has-[button:focus-visible]:border-ring has-[button:focus-visible]:ring-3 has-[button:focus-visible]:ring-ring/20',
          hasSelection
            ? 'border border-input bg-card text-foreground shadow-[var(--shadow-control)] hover:border-border dark:bg-background/55'
            : 'border border-dashed border-input bg-card/45 text-muted-foreground hover:border-border hover:bg-muted/55 hover:text-foreground dark:bg-background/35',
          props.class,
        )
      "
    >
      <AppPopoverTrigger as-child>
        <button
          type="button"
          :data-testid="props.testId"
          :aria-label="props.ariaLabel || props.label"
          :class="[
            'inline-flex h-full cursor-pointer items-center gap-1.5 outline-none',
            hasSelection ? 'pr-1.5 pl-2.5' : 'px-2.5',
          ]"
        >
          <ListFilter
            :class="[
              'size-3.5 shrink-0 transition-colors',
              hasSelection ? 'text-tone-brand-fg' : 'text-muted-foreground',
            ]"
            aria-hidden="true"
          />
          <span>{{ props.label }}</span>

          <template v-if="hasSelection">
            <span class="mx-0.5 h-3.5 w-px shrink-0 bg-border" aria-hidden="true" />
            <span
              v-if="selectedOptions.length > props.maxVisibleBadges"
              class="inline-flex h-5 items-center rounded-sm bg-tone-brand-soft px-1.5 text-micro font-medium text-tone-brand-fg tabular-nums"
            >
              {{ t('common.filterSelectedCount', { count: selectedOptions.length }) }}
            </span>
            <span v-else class="inline-flex items-center gap-1">
              <span
                v-for="opt in selectedOptions"
                :key="opt.value"
                class="inline-flex h-5 items-center gap-1 rounded-sm bg-muted/85 px-1.5 text-micro font-medium text-foreground"
              >
                <StatusDot v-if="opt.tone" :tone="opt.tone" />
                <span>{{ opt.label }}</span>
              </span>
            </span>
          </template>
        </button>
      </AppPopoverTrigger>

      <button
        v-if="hasSelection"
        type="button"
        :data-testid="props.testId ? `${props.testId}-clear` : undefined"
        :aria-label="`${t('common.clearFilter')}: ${props.label}`"
        :title="t('common.clearFilter')"
        class="mr-1 inline-flex size-5 shrink-0 cursor-pointer items-center justify-center rounded-sm text-muted-foreground transition-[color,background-color,scale] duration-150 outline-none hover:bg-muted hover:text-foreground active:scale-[0.95]"
        @click="clearSelection"
      >
        <X class="size-3" aria-hidden="true" />
      </button>
    </div>

    <AppPopoverContent :portal-disabled="props.portalDisabled" class="w-52 p-0">
      <div
        v-if="showSearch"
        class="flex h-8 items-center gap-1.5 border-b border-border-subtle px-2.5"
      >
        <Search class="size-3.5 shrink-0 text-muted-foreground" aria-hidden="true" />
        <input
          v-model="filterQuery"
          type="text"
          :data-testid="props.testId ? `${props.testId}-search` : undefined"
          :placeholder="props.searchPlaceholder || t('common.filterSearchPlaceholder')"
          :aria-label="props.searchPlaceholder || t('common.filterSearchPlaceholder')"
          class="h-full min-w-0 flex-1 bg-transparent text-caption text-foreground outline-none placeholder:text-caption placeholder:text-muted-foreground/55"
        />
        <button
          v-if="filterQuery"
          type="button"
          :aria-label="t('common.clearSearch')"
          class="inline-flex size-4 shrink-0 cursor-pointer items-center justify-center rounded text-muted-foreground hover:bg-muted hover:text-foreground"
          @click="filterQuery = ''"
        >
          <X class="size-3" aria-hidden="true" />
        </button>
      </div>

      <div
        ref="listRef"
        role="listbox"
        :aria-label="props.ariaLabel || props.label"
        :aria-multiselectable="props.multiple"
        class="max-h-60 space-y-0.5 overflow-y-auto p-1"
        @keydown="handleOptionKeydown"
      >
        <div
          v-if="visibleOptions.length === 0"
          class="px-2 py-4 text-center text-caption text-muted-foreground"
        >
          {{ t('common.filterEmpty') }}
        </div>

        <button
          v-for="opt in visibleOptions"
          :key="opt.value"
          type="button"
          role="option"
          :disabled="opt.disabled"
          :aria-selected="selectedSet.has(opt.value)"
          :data-testid="props.testId ? `${props.testId}-option-${opt.value}` : undefined"
          class="flex h-7.5 w-full cursor-pointer items-center gap-2 rounded-lg px-2 text-left text-caption transition-colors outline-none hover:bg-muted/70 focus-visible:bg-muted/70 disabled:pointer-events-none disabled:opacity-50"
          @click="toggleOption(opt.value)"
        >
          <span
            :class="[
              'inline-flex size-3.5 shrink-0 items-center justify-center rounded-xs border transition-colors',
              selectedSet.has(opt.value)
                ? 'border-primary bg-primary text-primary-foreground'
                : 'border-input bg-background/60',
            ]"
            aria-hidden="true"
          >
            <Check v-if="selectedSet.has(opt.value)" class="size-2.5 stroke-[2.75]" />
          </span>

          <StatusDot v-if="opt.tone" :tone="opt.tone" />

          <span class="min-w-0 flex-1 truncate font-medium text-foreground">
            {{ opt.label }}
          </span>

          <span
            v-if="opt.count !== undefined"
            class="shrink-0 font-mono text-micro text-muted-foreground tabular-nums"
          >
            {{ opt.count }}
          </span>
        </button>
      </div>

      <div v-if="hasSelection" class="border-t border-border-subtle p-1">
        <button
          type="button"
          :data-testid="props.testId ? `${props.testId}-reset` : undefined"
          class="flex h-7 w-full cursor-pointer items-center justify-center rounded-lg text-caption font-medium text-muted-foreground transition-colors outline-none hover:bg-muted/70 hover:text-foreground focus-visible:bg-muted/70"
          @click="clearSelection"
        >
          {{ t('common.clearFilter') }}
        </button>
      </div>
    </AppPopoverContent>
  </AppPopover>
</template>
