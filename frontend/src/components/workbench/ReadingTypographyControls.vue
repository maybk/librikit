<script setup lang="ts">
import { computed } from 'vue'
import { Minus, Plus, RotateCcw } from '@lucide/vue'
import AppButton from '@/components/base/button/AppButton.vue'
import AppSwitch from '@/components/base/AppSwitch.vue'
import SegmentedControl from '@/components/common/SegmentedControl.vue'
import {
  MAX_READING_FONT_SIZE,
  MIN_READING_FONT_SIZE,
  READING_FONT_META,
  READING_LINE_HEIGHT_META,
  READING_WIDTH_META,
} from '@/constants/reading'
import { createDefaultReadingSettings } from '@/domain/settings'
import { t } from '@/lib/i18n'
import type { ReadingSettings, ReadingSettingsPatch } from '@/types/settings'

const props = withDefaults(
  defineProps<{
    reading: ReadingSettings
    compact?: boolean
    showReset?: boolean
  }>(),
  { compact: false, showReset: true },
)

const emit = defineEmits<{
  update: [patch: ReadingSettingsPatch]
}>()

const fontOptions = computed(() =>
  READING_FONT_META.map((item) => ({
    value: item.id,
    label: t(item.labelKey),
    testId: `reading-font-${item.id}`,
  })),
)

const lineHeightOptions = computed(() =>
  READING_LINE_HEIGHT_META.map((item) => ({
    value: item.id,
    label: t(item.labelKey),
    testId: `reading-line-${item.id}`,
  })),
)

const widthOptions = computed(() =>
  READING_WIDTH_META.map((item) => ({
    value: item.id,
    label: t(item.labelKey),
    testId: `reading-width-${item.id}`,
  })),
)

const canDecreaseFont = computed(() => props.reading.fontSize > MIN_READING_FONT_SIZE)
const canIncreaseFont = computed(() => props.reading.fontSize < MAX_READING_FONT_SIZE)

const isDefault = computed(() => {
  const def = createDefaultReadingSettings()
  return (
    props.reading.fontFamily === def.fontFamily &&
    props.reading.fontSize === def.fontSize &&
    props.reading.lineHeight === def.lineHeight &&
    props.reading.contentWidth === def.contentWidth &&
    props.reading.firstLineIndent === def.firstLineIndent
  )
})

const stepFontSize = (delta: number) => {
  const next = Math.max(
    MIN_READING_FONT_SIZE,
    Math.min(MAX_READING_FONT_SIZE, props.reading.fontSize + delta),
  )
  if (next !== props.reading.fontSize) {
    emit('update', { fontSize: next })
  }
}

const handleReset = () => {
  const def = createDefaultReadingSettings()
  emit('update', {
    fontFamily: def.fontFamily,
    fontSize: def.fontSize,
    lineHeight: def.lineHeight,
    contentWidth: def.contentWidth,
    firstLineIndent: def.firstLineIndent,
  })
}
</script>

<template>
  <div :class="compact ? 'space-y-3.5' : 'space-y-4'">
    <div class="flex items-center justify-between gap-3">
      <span class="text-caption font-medium text-foreground">
        {{ t('settings.reading.fontSizeLabel') }}
      </span>
      <div class="flex items-center gap-1.5">
        <AppButton
          type="button"
          variant="outline"
          size="icon-xs"
          :disabled="!canDecreaseFont"
          :aria-label="t('settings.reading.fontSizeDecreaseAria')"
          data-testid="reading-font-size-dec"
          @click="stepFontSize(-1)"
        >
          <Minus class="size-3.5" aria-hidden="true" />
        </AppButton>
        <span
          data-testid="reading-font-size-value"
          class="w-11 text-center font-mono text-caption font-medium text-foreground tabular-nums"
        >
          {{ reading.fontSize }}px
        </span>
        <AppButton
          type="button"
          variant="outline"
          size="icon-xs"
          :disabled="!canIncreaseFont"
          :aria-label="t('settings.reading.fontSizeIncreaseAria')"
          data-testid="reading-font-size-inc"
          @click="stepFontSize(1)"
        >
          <Plus class="size-3.5" aria-hidden="true" />
        </AppButton>
      </div>
    </div>

    <div class="space-y-1.5">
      <span class="block text-caption font-medium text-foreground">
        {{ t('settings.reading.fontLabel') }}
      </span>
      <SegmentedControl
        block
        size="xs"
        :model-value="reading.fontFamily"
        :options="fontOptions"
        :aria-label="t('settings.reading.fontAria')"
        @update:model-value="emit('update', { fontFamily: $event })"
      />
    </div>

    <div class="space-y-1.5">
      <span class="block text-caption font-medium text-foreground">
        {{ t('settings.reading.lineHeightLabel') }}
      </span>
      <SegmentedControl
        block
        size="xs"
        :model-value="reading.lineHeight"
        :options="lineHeightOptions"
        :aria-label="t('settings.reading.lineHeightAria')"
        @update:model-value="emit('update', { lineHeight: $event })"
      />
    </div>

    <div class="space-y-1.5">
      <span class="block text-caption font-medium text-foreground">
        {{ t('settings.reading.widthLabel') }}
      </span>
      <SegmentedControl
        block
        size="xs"
        :model-value="reading.contentWidth"
        :options="widthOptions"
        :aria-label="t('settings.reading.widthAria')"
        @update:model-value="emit('update', { contentWidth: $event })"
      />
    </div>

    <div class="flex items-center justify-between gap-3 pt-0.5">
      <span class="min-w-0">
        <span class="block text-caption font-medium text-foreground">
          {{ t('settings.reading.firstLineIndentLabel') }}
        </span>
        <span v-if="!compact" class="mt-0.5 block text-micro text-muted-foreground">
          {{ t('settings.reading.firstLineIndentHelp') }}
        </span>
      </span>
      <AppSwitch
        :model-value="reading.firstLineIndent"
        :aria-label="t('settings.reading.firstLineIndentLabel')"
        data-testid="reading-first-line-indent"
        @update:model-value="emit('update', { firstLineIndent: $event })"
      />
    </div>

    <div v-if="showReset" class="flex justify-end border-t border-border-subtle pt-2.5">
      <AppButton
        type="button"
        variant="ghost"
        size="xs"
        :disabled="isDefault"
        data-testid="reading-typography-reset"
        class="text-muted-foreground hover:text-foreground"
        @click="handleReset"
      >
        <RotateCcw class="size-3" aria-hidden="true" />
        <span>{{ t('settings.reading.resetBtn') }}</span>
      </AppButton>
    </div>
  </div>
</template>
