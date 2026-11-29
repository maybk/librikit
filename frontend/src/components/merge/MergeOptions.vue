<script setup lang="ts">
import { computed } from 'vue'
import { ArrowRight, Loader2 } from '@lucide/vue'
import AppInput from '@/components/base/AppInput.vue'
import AppNumberField from '@/components/base/AppNumberField.vue'
import AppButton from '@/components/base/button/AppButton.vue'
import OptionGroup from '@/components/common/OptionGroup.vue'
import OptionRow from '@/components/common/OptionRow.vue'
import PanelSection from '@/components/common/PanelSection.vue'
import SegmentedControl from '@/components/common/SegmentedControl.vue'
import SideRail from '@/components/common/SideRail.vue'
import { t } from '@/lib/i18n'
import type { MergeHeadingMode } from '@/types/merge'

const props = withDefaults(
  defineProps<{
    bookName: string
    headingMode: MergeHeadingMode
    blankLinesBetween: number
    sampleFileName?: string
    allMarkdown?: boolean
    disabled?: boolean
    opening?: boolean
  }>(),
  { sampleFileName: '', allMarkdown: false, disabled: false, opening: false },
)

const emit = defineEmits<{
  'update:bookName': [value: string]
  'update:headingMode': [value: MergeHeadingMode]
  'update:blankLinesBetween': [value: number]
  preview: []
}>()

const headingOptions = computed(() => [
  { value: 'none' as const, label: t('merge.headingNone') },
  { value: 'volume' as const, label: t('merge.headingVolume') },
  { value: 'chapter' as const, label: t('merge.headingChapter') },
])

const VOLUME_TITLE_RE = /^\u7b2c.*\u5377/
const CHAPTER_TITLE_RE = /^\u7b2c.*[\u7ae0\u56de\u8282\u8bdd]/

const headingSample = computed(() => {
  if (props.headingMode === 'none' || !props.sampleFileName) return ''
  const stem = props.sampleFileName.replace(/\.(txt|md|markdown)$/i, '').trim()
  if (!stem) return ''
  if (props.allMarkdown) {
    return props.headingMode === 'volume' ? `# ${stem}` : `## ${stem}`
  }
  if (props.headingMode === 'volume') {
    return VOLUME_TITLE_RE.test(stem)
      ? stem
      : t('merge.headingVolumeSample', { index: '1', title: stem })
  }
  return CHAPTER_TITLE_RE.test(stem)
    ? stem
    : t('merge.headingChapterSample', { index: '1', title: stem })
})

const handleBlankLines = (val: number | undefined) => {
  if (typeof val !== 'number' || !Number.isFinite(val)) return
  emit('update:blankLinesBetween', Math.min(5, Math.max(0, Math.round(val))))
}
</script>

<template>
  <SideRail :title="t('merge.optionsTitle')" body-class="space-y-4">
    <PanelSection :title="t('merge.bookNameLabel')">
      <AppInput
        size="sm"
        :model-value="bookName"
        :placeholder="t('merge.bookNamePlaceholder')"
        data-testid="merge-book-name-input"
        @update:model-value="emit('update:bookName', String($event))"
      />
    </PanelSection>

    <OptionGroup inset>
      <OptionRow :label="t('merge.headingModeLabel')" stacked>
        <div class="space-y-2">
          <SegmentedControl
            size="xs"
            block
            :model-value="headingMode"
            :options="headingOptions"
            :aria-label="t('merge.headingModeAria')"
            @update:model-value="emit('update:headingMode', $event)"
          />
          <div
            v-if="headingSample"
            data-testid="merge-heading-sample"
            class="space-y-0.5 rounded-md border border-border-subtle bg-surface-2/60 px-2.5 py-1.5"
          >
            <div class="text-micro text-muted-foreground">{{ t('merge.headingExampleLabel') }}</div>
            <div class="truncate font-mono text-caption text-foreground" :title="headingSample">
              {{ headingSample }}
            </div>
          </div>
        </div>
      </OptionRow>

      <OptionRow :label="t('merge.blankLinesLabel')">
        <AppNumberField
          :min="0"
          :max="5"
          :step="1"
          size="xs"
          class="w-24"
          :aria-label="t('merge.blankLinesLabel')"
          :decrement-label="t('common.decrease')"
          :increment-label="t('common.increase')"
          :model-value="props.blankLinesBetween"
          @update:model-value="handleBlankLines"
        />
      </OptionRow>
    </OptionGroup>

    <template #footer>
      <AppButton
        type="button"
        :disabled="disabled || opening"
        data-testid="merge-preview-btn"
        class="w-full"
        @click="emit('preview')"
      >
        <Loader2 v-if="opening" class="size-4 motion-safe:animate-spin" aria-hidden="true" />
        <ArrowRight v-else class="size-4" aria-hidden="true" />
        <span>{{ opening ? t('merge.openingBtn') : t('merge.previewMergeBtn') }}</span>
      </AppButton>
    </template>
  </SideRail>
</template>
