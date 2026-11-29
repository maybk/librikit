<script setup lang="ts">
import { computed } from 'vue'
import AppNumberField from '@/components/base/AppNumberField.vue'
import AppSwitch from '@/components/base/AppSwitch.vue'
import OptionRow from '@/components/common/OptionRow.vue'
import SegmentedControl from '@/components/common/SegmentedControl.vue'
import SelectField, { type SelectOption } from '@/components/common/SelectField.vue'
import { t } from '@/lib/i18n'
import type {
  DocumentFormat,
  MarkdownAnchorMode,
  MarkdownOutputSpec,
  TXTOutputSpec,
  TxtHeadingStyle,
} from '@/types/recipe'

const props = withDefaults(
  defineProps<{
    format: DocumentFormat
    txt?: TXTOutputSpec | null
    markdown?: MarkdownOutputSpec | null
    disabled?: boolean
  }>(),
  {
    txt: undefined,
    markdown: undefined,
    disabled: false,
  },
)

const emit = defineEmits<{
  'patch-txt': [patch: Partial<TXTOutputSpec>]
  'patch-md': [patch: Partial<MarkdownOutputSpec>]
}>()

const txtStyleOptions = computed<SelectOption[]>(() => [
  { value: 'keep', label: t('steps.output.txtKeep') },
  { value: 'display', label: t('steps.output.txtDisplay') },
  { value: 'numbered', label: t('steps.output.txtNumbered') },
])

const anchorOptions = computed(() => [
  { value: 'auto' as const, label: t('steps.output.mdAnchorsAuto') },
  { value: 'explicit' as const, label: t('steps.output.mdAnchorsExplicit') },
])

const isTxtKeep = computed(() => (props.txt?.headingStyle ?? 'keep') === 'keep')

const handleBlankLines = (val: number | undefined) => {
  if (typeof val !== 'number' || !Number.isFinite(val)) return
  emit('patch-txt', { chapterBlankLines: Math.min(3, Math.max(0, Math.round(val))) })
}
</script>

<template>
  <template v-if="format === 'txt'">
    <OptionRow :label="t('steps.output.txtHeadingStyle')" :disabled="disabled" compact>
      <SelectField
        size="sm"
        class="w-36"
        :disabled="disabled"
        :options="txtStyleOptions"
        :model-value="txt?.headingStyle ?? 'keep'"
        @update:model-value="emit('patch-txt', { headingStyle: $event as TxtHeadingStyle })"
      />
    </OptionRow>

    <OptionRow
      :label="t('steps.output.txtBlankLines')"
      :help-text="isTxtKeep ? t('steps.output.txtBlankLinesKeepHint') : undefined"
      :disabled="disabled || isTxtKeep"
      compact
    >
      <AppNumberField
        :min="0"
        :max="3"
        :step="1"
        size="xs"
        class="w-24"
        :disabled="disabled || isTxtKeep"
        :aria-label="t('steps.output.txtBlankLines')"
        :decrement-label="t('common.decrease')"
        :increment-label="t('common.increase')"
        :model-value="txt?.chapterBlankLines ?? 1"
        @update:model-value="handleBlankLines"
      />
    </OptionRow>
  </template>

  <template v-else>
    <OptionRow :label="t('steps.output.mdBookTitle')" :disabled="disabled" compact>
      <AppSwitch
        size="sm"
        :disabled="disabled"
        :aria-label="t('steps.output.mdBookTitle')"
        :model-value="Boolean(markdown?.bookTitle)"
        @update:model-value="emit('patch-md', { bookTitle: $event })"
      />
    </OptionRow>

    <OptionRow :label="t('steps.output.mdInlineToc')" :disabled="disabled" compact>
      <AppSwitch
        size="sm"
        :disabled="disabled"
        :aria-label="t('steps.output.mdInlineToc')"
        :model-value="Boolean(markdown?.inlineToc)"
        @update:model-value="emit('patch-md', { inlineToc: $event })"
      />
    </OptionRow>

    <OptionRow :label="t('steps.output.mdSeparateToc')" :disabled="disabled" compact>
      <AppSwitch
        size="sm"
        :disabled="disabled"
        :aria-label="t('steps.output.mdSeparateToc')"
        :model-value="Boolean(markdown?.separateToc)"
        @update:model-value="emit('patch-md', { separateToc: $event })"
      />
    </OptionRow>

    <OptionRow :label="t('steps.output.mdAnchors')" :disabled="disabled" compact>
      <SegmentedControl
        size="xs"
        :disabled="disabled"
        :options="anchorOptions"
        :model-value="markdown?.anchors ?? 'auto'"
        @update:model-value="emit('patch-md', { anchors: $event as MarkdownAnchorMode })"
      />
    </OptionRow>

    <OptionRow :label="t('steps.output.mdStripIndent')" :disabled="disabled" compact>
      <AppSwitch
        size="sm"
        :disabled="disabled"
        :aria-label="t('steps.output.mdStripIndent')"
        :model-value="Boolean(markdown?.stripIndent ?? true)"
        @update:model-value="emit('patch-md', { stripIndent: $event })"
      />
    </OptionRow>

    <OptionRow :label="t('steps.output.mdEscapeSyntax')" :disabled="disabled" compact>
      <AppSwitch
        size="sm"
        :disabled="disabled"
        :aria-label="t('steps.output.mdEscapeSyntax')"
        :model-value="Boolean(markdown?.escapeSyntax ?? true)"
        @update:model-value="emit('patch-md', { escapeSyntax: $event })"
      />
    </OptionRow>
  </template>
</template>
