<script setup lang="ts">
import { Check } from '@lucide/vue'
import AppRadioGroup from '@/components/base/AppRadioGroup.vue'
import AppRadioGroupItem from '@/components/base/AppRadioGroupItem.vue'
import { READING_THEME_META } from '@/constants/reading'
import { t } from '@/lib/i18n'
import type { ReadingThemeId } from '@/types/appearance'

const props = withDefaults(
  defineProps<{
    modelValue: ReadingThemeId
    columns?: 2 | 3
  }>(),
  { columns: 2 },
)

const emit = defineEmits<{
  'update:modelValue': [theme: ReadingThemeId]
}>()

const handleSelect = (raw: unknown) => {
  const hit = READING_THEME_META.find((item) => item.id === raw)?.id
  if (hit) emit('update:modelValue', hit)
}
</script>

<template>
  <AppRadioGroup
    :model-value="props.modelValue"
    data-testid="reading-theme-grid"
    :aria-label="t('settings.reading.themeAria')"
    :class="['grid gap-2.5', columns === 3 ? 'grid-cols-2 sm:grid-cols-3' : 'grid-cols-2']"
    @update:model-value="handleSelect"
  >
    <AppRadioGroupItem
      v-for="item in READING_THEME_META"
      :key="item.id"
      :value="item.id"
      :data-testid="`reading-theme-${item.id}`"
      class="group flex cursor-pointer flex-col overflow-hidden rounded-lg border border-border bg-card p-1.5 text-left transition-[border-color,box-shadow,scale] duration-150 outline-none hover:border-border-strong focus-visible:ring-2 focus-visible:ring-ring/50 active:scale-[0.96] data-[state=checked]:border-tone-brand-border data-[state=checked]:ring-1 data-[state=checked]:ring-tone-brand-border"
    >
      <div
        class="relative flex h-16 flex-col items-center justify-center rounded-sm px-2 text-center ring-1 ring-black/10 dark:ring-white/10"
        :style="{ backgroundColor: item.surfaceColor, color: item.inkColor }"
      >
        <span class="block w-full truncate text-micro leading-relaxed font-medium">
          {{ t(item.sampleLine1Key) }}
        </span>
        <span class="block w-full truncate text-micro leading-relaxed opacity-90">
          {{ t(item.sampleLine2Key) }}
        </span>
        <span
          v-if="props.modelValue === item.id"
          class="absolute right-1.5 bottom-1.5 inline-flex size-4 items-center justify-center rounded-full bg-tone-brand-solid text-primary-foreground shadow-xs"
          aria-hidden="true"
        >
          <Check class="size-2.5 stroke-[2.5]" />
        </span>
      </div>
      <span class="mt-1.5 block truncate px-0.5 text-center text-micro font-medium text-foreground">
        {{ t(item.labelKey) }}
      </span>
    </AppRadioGroupItem>
  </AppRadioGroup>
</template>
