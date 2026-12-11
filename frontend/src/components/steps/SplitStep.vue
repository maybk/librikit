<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import AppNumberField from '@/components/base/AppNumberField.vue'
import AppRadioGroup from '@/components/base/AppRadioGroup.vue'
import AppRadioGroupItem from '@/components/base/AppRadioGroupItem.vue'
import AppSwitch from '@/components/base/AppSwitch.vue'
import OptionGroup from '@/components/common/OptionGroup.vue'
import OptionRow from '@/components/common/OptionRow.vue'
import PanelSection from '@/components/common/PanelSection.vue'
import SegmentedControl from '@/components/common/SegmentedControl.vue'
import SelectField, { type SelectOption } from '@/components/common/SelectField.vue'
import { useDebouncedRecompute } from '@/composables/useDebouncedRecompute'
import { t } from '@/lib/i18n'
import { getSplitModeLabel } from '@/presentation/task'
import type { HeadingLevel, SplitMode, SplitSpec } from '@/types/recipe'

const props = withDefaults(
  defineProps<{
    modelValue: SplitSpec
    hasVolumes?: boolean
    disabled?: boolean
  }>(),
  { hasVolumes: true, disabled: false },
)

const emit = defineEmits<{
  'update:modelValue': [value: SplitSpec]
  change: [value: SplitSpec]
}>()

const sizeUnit = ref<'KB' | 'MB'>(
  (props.modelValue.maxBytes ?? 1024 * 1024) >= 1024 * 1024 ? 'MB' : 'KB',
)

watch(
  () => props.modelValue.maxBytes,
  (bytes) => {
    if (!bytes) return
    if (bytes >= 1024 * 1024 && bytes % (1024 * 1024) === 0) sizeUnit.value = 'MB'
  },
)

const modeOptions = computed(() => [
  {
    value: 'none' as const,
    label: getSplitModeLabel('none'),
    testId: 'split-mode-none',
    span: 'col-span-2',
  },
  {
    value: 'size' as const,
    label: getSplitModeLabel('size'),
    testId: 'split-mode-size',
    span: 'col-span-2',
  },
  {
    value: 'smart' as const,
    label: getSplitModeLabel('smart'),
    testId: 'split-mode-smart',
    span: 'col-span-2',
  },
  {
    value: 'per_chapter' as const,
    label: getSplitModeLabel('per_chapter'),
    testId: 'split-mode-chapter',
    span: 'col-span-3',
  },
  {
    value: 'every_n' as const,
    label: getSplitModeLabel('every_n'),
    testId: 'split-mode-every-n',
    span: 'col-span-3',
  },
])

const unitOptions = computed(() => [
  { value: 'KB' as const, label: t('steps.split.unitKB') },
  { value: 'MB' as const, label: t('steps.split.unitMB') },
])

const levelOptions = computed<SelectOption[]>(() => [
  { value: '3', label: t('workbench.outline.levelChapter') },
  { value: '2', label: t('workbench.outline.levelVolume') },
  { value: '1', label: t('workbench.outline.levelPart') },
])

const displaySizeValue = computed(() => {
  const bytes = props.modelValue.maxBytes ?? 1024 * 1024
  return sizeUnit.value === 'MB'
    ? Number((bytes / (1024 * 1024)).toFixed(2))
    : Math.round(bytes / 1024)
})

const supportsVolumeGrouping = computed(
  () =>
    (props.modelValue.mode === 'per_chapter' && (props.modelValue.level ?? 3) === 3) ||
    props.modelValue.mode === 'every_n',
)

let pendingSplit: SplitSpec | null = null
const { trigger: triggerDebounced, cancel: cancelDebounced } = useDebouncedRecompute(() => {
  if (pendingSplit) {
    emit('change', pendingSplit)
    pendingSplit = null
  }
}, 200)

const emitSplit = (next: SplitSpec, debounced = false) => {
  emit('update:modelValue', next)
  if (debounced) {
    pendingSplit = next
    triggerDebounced()
    return
  }
  cancelDebounced()
  pendingSplit = null
  emit('change', next)
}

const handleModeChange = (value: unknown) => {
  if (props.disabled) return
  const mode = String(value) as SplitMode
  emitSplit({
    ...props.modelValue,
    mode,
    maxBytes: props.modelValue.maxBytes || 1024 * 1024,
    level: props.modelValue.level || 3,
    n: props.modelValue.n || 50,
  })
}

const handleSizeChange = (val: number | undefined) => {
  if (typeof val !== 'number' || !Number.isFinite(val) || val <= 0) return
  const factor = sizeUnit.value === 'MB' ? 1024 * 1024 : 1024
  emitSplit({ ...props.modelValue, maxBytes: Math.round(val * factor) }, true)
}

const handleUnitChange = (unit: 'KB' | 'MB') => {
  const current = displaySizeValue.value
  sizeUnit.value = unit
  const factor = unit === 'MB' ? 1024 * 1024 : 1024
  emitSplit({ ...props.modelValue, maxBytes: Math.round(Math.max(1, current) * factor) })
}

const handleLevelChange = (val: string) => {
  const level = Number.parseInt(val, 10)
  if (level === 1 || level === 2 || level === 3 || level === 4) {
    emitSplit({ ...props.modelValue, level: level as HeadingLevel })
  }
}

const handleEveryNChange = (val: number | undefined) => {
  if (typeof val !== 'number' || !Number.isFinite(val)) return
  const n = Math.round(val)
  if (n >= 1) {
    emitSplit({ ...props.modelValue, n: Math.min(10000, n) }, true)
  }
}

const handleGroupByVolumeChange = (checked: boolean) => {
  emitSplit({ ...props.modelValue, groupByVolume: checked })
}
</script>

<template>
  <div class="space-y-4">
    <PanelSection :title="t('steps.split.modeLabel')">
      <AppRadioGroup
        :model-value="modelValue.mode"
        :disabled="disabled"
        :aria-label="t('steps.split.modeAria')"
        class="grid w-full grid-cols-6 gap-1 rounded-lg bg-muted/90 p-1 ring-1 ring-black/[0.04] dark:ring-white/[0.06]"
        @update:model-value="handleModeChange"
      >
        <AppRadioGroupItem
          v-for="opt in modeOptions"
          :key="opt.value"
          :value="opt.value"
          :data-testid="opt.testId"
          :aria-label="opt.label"
          :class="[
            opt.span,
            'inline-flex h-7 cursor-pointer items-center justify-center rounded-sm px-2 text-caption font-medium whitespace-nowrap text-muted-foreground transition-[color,background-color,box-shadow,scale] duration-150 ease-out outline-none select-none hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/50 active:data-[state=unchecked]:scale-[0.96] disabled:cursor-not-allowed disabled:opacity-50 data-[state=checked]:bg-card data-[state=checked]:text-foreground data-[state=checked]:shadow-[var(--shadow-card)]',
          ]"
        >
          {{ opt.label }}
        </AppRadioGroupItem>
      </AppRadioGroup>
    </PanelSection>

    <PanelSection v-if="modelValue.mode !== 'none'" :title="t('steps.split.optionsLabel')">
      <OptionGroup>
        <OptionRow
          v-if="modelValue.mode === 'size' || modelValue.mode === 'smart'"
          :label="t('steps.split.maxSizeLabel')"
          :disabled="disabled"
          stacked
        >
          <div class="flex items-center gap-2">
            <AppNumberField
              :min="sizeUnit === 'MB' ? 0.1 : 1"
              :step="sizeUnit === 'MB' ? 0.5 : 100"
              :format-options="
                sizeUnit === 'MB' ? { maximumFractionDigits: 2 } : { maximumFractionDigits: 0 }
              "
              size="sm"
              class="min-w-0 flex-1"
              :disabled="disabled"
              test-id="split-size-input"
              :aria-label="t('steps.split.maxSizeLabel')"
              :decrement-label="t('common.decrease')"
              :increment-label="t('common.increase')"
              :model-value="displaySizeValue"
              @update:model-value="handleSizeChange"
            />
            <SegmentedControl
              :model-value="sizeUnit"
              :options="unitOptions"
              :disabled="disabled"
              size="sm"
              @update:model-value="handleUnitChange"
            />
          </div>
        </OptionRow>

        <OptionRow
          v-if="modelValue.mode === 'per_chapter'"
          :label="t('steps.split.levelLabel')"
          :disabled="disabled"
        >
          <SelectField
            size="sm"
            class="w-32"
            :disabled="disabled"
            :options="levelOptions"
            :model-value="String(modelValue.level ?? 3)"
            test-id="split-level-select"
            @update:model-value="handleLevelChange"
          />
        </OptionRow>

        <OptionRow
          v-if="modelValue.mode === 'every_n'"
          :label="t('steps.split.everyNLabel')"
          :description="(modelValue.n ?? 50) === 1 ? t('steps.split.everyNOneHint') : undefined"
          :disabled="disabled"
        >
          <AppNumberField
            :min="1"
            :max="10000"
            :step="1"
            size="xs"
            class="w-26"
            :disabled="disabled"
            test-id="split-every-n-input"
            :aria-label="t('steps.split.everyNLabel')"
            :decrement-label="t('common.decrease')"
            :increment-label="t('common.increase')"
            :model-value="modelValue.n ?? 50"
            @update:model-value="handleEveryNChange"
          />
        </OptionRow>

        <OptionRow
          v-if="supportsVolumeGrouping"
          :label="t('steps.split.groupByVolumeLabel')"
          :description="
            hasVolumes
              ? t('steps.split.groupByVolumeHint')
              : t('steps.split.groupByVolumeNoVolumeHint')
          "
          :disabled="disabled"
        >
          <AppSwitch
            size="sm"
            :disabled="disabled"
            :aria-label="t('steps.split.groupByVolumeLabel')"
            data-testid="split-group-by-volume-switch"
            :model-value="Boolean(modelValue.groupByVolume)"
            @update:model-value="handleGroupByVolumeChange"
          />
        </OptionRow>
      </OptionGroup>
    </PanelSection>
  </div>
</template>
