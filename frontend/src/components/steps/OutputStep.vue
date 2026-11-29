<script setup lang="ts">
import { computed } from 'vue'
import { FolderOpen } from '@lucide/vue'
import AppInput from '@/components/base/AppInput.vue'
import AppSwitch from '@/components/base/AppSwitch.vue'
import AppButton from '@/components/base/button/AppButton.vue'
import OptionGroup from '@/components/common/OptionGroup.vue'
import OptionRow from '@/components/common/OptionRow.vue'
import PanelSection from '@/components/common/PanelSection.vue'
import SegmentedControl from '@/components/common/SegmentedControl.vue'
import SelectField, { type SelectOption } from '@/components/common/SelectField.vue'
import NamingTemplateField from '@/components/steps/NamingTemplateField.vue'
import OutputFormatOptions from '@/components/steps/OutputFormatOptions.vue'
import { useDebouncedRecompute } from '@/composables/useDebouncedRecompute'
import { SUPPORTED_OUTPUT_ENCODINGS } from '@/domain/workbench'
import { t } from '@/lib/i18n'
import type { PresetItem } from '@/types/preset'
import type {
  DocumentFormat,
  LineEnding,
  MarkdownOutputSpec,
  OutputSpec,
  SplitMode,
  SplitSpec,
  TXTOutputSpec,
} from '@/types/recipe'
import type { ConflictPolicy, DefaultOutputMode } from '@/types/settings'

const props = withDefaults(
  defineProps<{
    modelValue: OutputSpec
    namingPresets?: readonly PresetItem[]
    splitMode?: SplitMode
    splitSpec?: SplitSpec | null
    hasVolumes?: boolean
    sampleBookName?: string
    sampleTitle?: string
    sampleLastTitle?: string
    sampleVolume?: string
    disabled?: boolean
  }>(),
  {
    namingPresets: () => [],
    splitMode: 'none',
    splitSpec: null,
    hasVolumes: false,
    sampleBookName: '',
    sampleTitle: '',
    sampleLastTitle: '',
    sampleVolume: '',
    disabled: false,
  },
)

const emit = defineEmits<{
  'update:modelValue': [value: OutputSpec]
  change: [value: OutputSpec]
  'pick-directory': []
}>()

const formatOptions = computed(() => [
  { value: 'txt' as const, label: 'TXT', testId: 'output-format-txt' },
  { value: 'md' as const, label: 'Markdown', testId: 'output-format-md' },
])

const encodingOptions = computed<SelectOption[]>(() =>
  SUPPORTED_OUTPUT_ENCODINGS.map((enc) => ({ value: enc, label: enc })),
)

const lineEndingOptions = computed(() => [
  { value: 'system' as const, label: t('steps.output.lineEndingSystem') },
  { value: 'LF' as const, label: 'LF' },
  { value: 'CRLF' as const, label: 'CRLF' },
])

const locationOptions = computed(() => [
  { value: 'beside' as const, label: t('settings.general.outputBeside') },
  { value: 'custom' as const, label: t('settings.general.outputCustom') },
])

const conflictOptions = computed(() => [
  { value: 'rename' as const, label: t('settings.general.conflictRename') },
  { value: 'overwrite' as const, label: t('settings.general.conflictOverwrite') },
])

let pendingOutput: OutputSpec | null = null
const { trigger: triggerDebounced, cancel: cancelDebounced } = useDebouncedRecompute(() => {
  if (pendingOutput) {
    emit('change', pendingOutput)
    pendingOutput = null
  }
}, 250)

const patch = (next: Partial<OutputSpec>, debounced = false) => {
  const updated: OutputSpec = { ...props.modelValue, ...next }
  emit('update:modelValue', updated)
  if (debounced) {
    pendingOutput = updated
    triggerDebounced()
  } else {
    cancelDebounced()
    pendingOutput = null
    emit('change', updated)
  }
}

const patchTxt = (next: Partial<TXTOutputSpec>) => {
  patch({ txt: { ...props.modelValue.txt, ...next } })
}

const patchMd = (next: Partial<MarkdownOutputSpec>) => {
  patch({ markdown: { ...props.modelValue.markdown, ...next } })
}

const handleFormatChange = (format: DocumentFormat) => {
  patch({
    format,
    lineEnding: format === 'md' ? 'LF' : props.modelValue.lineEnding,
  })
}

const handleLocationMode = (mode: DefaultOutputMode) => {
  patch({ location: { ...props.modelValue.location, mode } })
}
</script>

<template>
  <div class="space-y-4">
    <PanelSection :title="t('steps.output.formatLabel')">
      <SegmentedControl
        :model-value="modelValue.format"
        :options="formatOptions"
        :disabled="disabled"
        block
        @update:model-value="handleFormatChange"
      />

      <OptionGroup>
        <OptionRow :label="t('steps.output.encodingLabel')" :disabled="disabled" compact>
          <SelectField
            size="sm"
            class="w-36"
            :disabled="disabled"
            :options="encodingOptions"
            :model-value="modelValue.encoding"
            @update:model-value="patch({ encoding: $event })"
          />
        </OptionRow>

        <OptionRow :label="t('steps.output.lineEndingLabel')" :disabled="disabled" compact>
          <SegmentedControl
            size="xs"
            :disabled="disabled"
            :options="lineEndingOptions"
            :model-value="modelValue.lineEnding"
            @update:model-value="patch({ lineEnding: $event as LineEnding })"
          />
        </OptionRow>

        <OutputFormatOptions
          :format="modelValue.format"
          :txt="modelValue.txt"
          :markdown="modelValue.markdown"
          :disabled="disabled"
          @patch-txt="patchTxt"
          @patch-md="patchMd"
        />
      </OptionGroup>
    </PanelSection>

    <NamingTemplateField
      :model-value="modelValue.naming"
      :naming-presets="namingPresets"
      :format="modelValue.format"
      :split-mode="splitMode"
      :split-spec="splitSpec"
      :has-volumes="hasVolumes"
      :sample-book-name="sampleBookName"
      :sample-title="sampleTitle"
      :sample-last-title="sampleLastTitle"
      :sample-volume="sampleVolume"
      :disabled="disabled"
      @update:model-value="patch({ naming: $event }, true)"
    />

    <PanelSection :title="t('steps.output.saveSectionLabel')">
      <OptionGroup>
        <OptionRow :label="t('steps.output.locationLabel')" :disabled="disabled" stacked>
          <div class="space-y-2">
            <SegmentedControl
              size="xs"
              block
              :disabled="disabled"
              :options="locationOptions"
              :model-value="modelValue.location.mode"
              @update:model-value="handleLocationMode"
            />
            <div v-if="modelValue.location.mode === 'custom'" class="flex items-center gap-1.5">
              <AppInput
                size="sm"
                mono
                :disabled="disabled"
                :placeholder="t('settings.general.noPathSelected')"
                :model-value="modelValue.location.path ?? ''"
                @update:model-value="
                  patch({ location: { ...modelValue.location, path: String($event) } }, true)
                "
              />
              <AppButton
                type="button"
                variant="outline"
                size="icon-sm"
                :disabled="disabled"
                :aria-label="t('settings.general.chooseDir')"
                :title="t('settings.general.chooseDir')"
                @click="emit('pick-directory')"
              >
                <FolderOpen class="size-3.5" aria-hidden="true" />
              </AppButton>
            </div>
          </div>
        </OptionRow>

        <OptionRow :label="t('steps.output.createSubdirLabel')" :disabled="disabled" compact>
          <AppSwitch
            size="sm"
            :disabled="disabled"
            :aria-label="t('steps.output.createSubdirLabel')"
            :model-value="Boolean(modelValue.location.createSubdir ?? true)"
            @update:model-value="
              patch({ location: { ...modelValue.location, createSubdir: $event } })
            "
          />
        </OptionRow>

        <OptionRow :label="t('steps.output.conflictLabel')" :disabled="disabled" compact>
          <SegmentedControl
            size="xs"
            :disabled="disabled"
            :options="conflictOptions"
            :model-value="modelValue.conflict"
            @update:model-value="patch({ conflict: $event as ConflictPolicy })"
          />
        </OptionRow>
      </OptionGroup>
    </PanelSection>
  </div>
</template>
