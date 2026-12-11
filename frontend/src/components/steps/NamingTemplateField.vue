<script setup lang="ts">
import { computed, nextTick, ref } from 'vue'
import { Braces, RotateCcw } from '@lucide/vue'
import AppInput from '@/components/base/AppInput.vue'
import AppPopover from '@/components/base/AppPopover.vue'
import AppPopoverContent from '@/components/base/AppPopoverContent.vue'
import AppPopoverTrigger from '@/components/base/AppPopoverTrigger.vue'
import AppButton from '@/components/base/button/AppButton.vue'
import OptionGroup from '@/components/common/OptionGroup.vue'
import PanelSection from '@/components/common/PanelSection.vue'
import SelectField, { type SelectOption } from '@/components/common/SelectField.vue'
import StatusBadge from '@/components/common/StatusBadge.vue'
import { defaultNamingTemplateForSplit, renderNamingExample } from '@/domain/workbench'
import { t } from '@/lib/i18n'
import { getPresetDisplayName } from '@/presentation/task'
import type { PresetItem } from '@/types/preset'
import type { DocumentFormat, NamingSpec, SplitMode, SplitSpec } from '@/types/recipe'

const PLACEHOLDERS = [
  { token: '{index}', descKey: 'steps.output.namingVars.index' },
  { token: '{title}', descKey: 'steps.output.namingVars.title' },
  { token: '{title_range}', descKey: 'steps.output.namingVars.titleRange' },
  { token: '{name}', descKey: 'steps.output.namingVars.name' },
  { token: '{volume}', descKey: 'steps.output.namingVars.volume' },
  { token: '{volume_index}', descKey: 'steps.output.namingVars.volumeIndex' },
  { token: '{volume_chapter}', descKey: 'steps.output.namingVars.volumeChapter' },
  { token: '{range}', descKey: 'steps.output.namingVars.range' },
  { token: '{date}', descKey: 'steps.output.namingVars.date' },
] as const

const props = withDefaults(
  defineProps<{
    modelValue: NamingSpec
    namingPresets?: readonly PresetItem[]
    format?: DocumentFormat
    splitMode?: SplitMode
    splitSpec?: SplitSpec | null
    hasVolumes?: boolean
    sampleBookName?: string
    sampleTitle?: string
    sampleLastTitle?: string
    sampleVolume?: string
    showAutoReset?: boolean
    disabled?: boolean
  }>(),
  {
    namingPresets: () => [],
    format: 'txt',
    splitMode: 'none',
    splitSpec: null,
    hasVolumes: false,
    sampleBookName: '',
    sampleTitle: '',
    sampleLastTitle: '',
    sampleVolume: '',
    showAutoReset: true,
    disabled: false,
  },
)

const emit = defineEmits<{
  'update:modelValue': [value: NamingSpec]
  change: [value: NamingSpec]
}>()

const varsOpen = ref(false)
const inputCompRef = ref<{ $el?: unknown } | HTMLInputElement | null>(null)
const lastCaret = ref<{ start: number; end: number } | null>(null)

const getInputElement = (): HTMLInputElement | null => {
  const raw = inputCompRef.value
  if (raw instanceof HTMLInputElement) return raw
  if (raw && typeof raw === 'object' && '$el' in raw && raw.$el instanceof HTMLInputElement) {
    return raw.$el
  }
  return null
}

const rememberCaret = () => {
  const el = getInputElement()
  if (!el) return
  lastCaret.value = {
    start: el.selectionStart ?? el.value.length,
    end: el.selectionEnd ?? el.value.length,
  }
}

const resolvedSplitMode = computed<SplitMode>(() => props.splitSpec?.mode ?? props.splitMode)
const isAuto = computed(() => !props.modelValue.template?.trim())

const presetOptions = computed<SelectOption[]>(() => [
  { value: '', label: t('steps.output.namingPresetPlaceholder') },
  ...props.namingPresets.map((item) => ({
    value: item.id,
    label: getPresetDisplayName(item),
  })),
])

const effectiveDefault = computed(() =>
  defaultNamingTemplateForSplit(resolvedSplitMode.value, {
    everyN: props.splitSpec?.n,
  }),
)

const previewName = computed(() =>
  renderNamingExample(props.modelValue.template ?? '', {
    name: props.sampleBookName || t('steps.output.namingSamples.book'),
    title: props.sampleTitle || t('steps.output.namingSamples.title'),
    last: props.sampleLastTitle || t('steps.output.namingSamples.lastTitle'),
    volume:
      props.sampleVolume || (props.hasVolumes ? t('steps.output.namingSamples.volume') : undefined),
    format: props.format,
    splitMode: resolvedSplitMode.value,
    splitLevel: props.splitSpec?.level,
    everyN: props.splitSpec?.n,
    hasVolumes: props.hasVolumes,
    groupByVolume: props.splitSpec?.groupByVolume,
  }),
)

const update = (next: NamingSpec) => {
  emit('update:modelValue', next)
  emit('change', next)
}

const handlePresetChange = (presetId: string) => {
  const preset = props.namingPresets.find((item) => item.id === presetId)
  update({
    presetId: presetId || undefined,
    template: preset?.template ?? '',
  })
}

const handleTemplateInput = (val: string | number) => {
  update({ presetId: undefined, template: String(val) })
}

const resetToAuto = () => {
  lastCaret.value = null
  update({ presetId: undefined, template: '' })
}

const insertToken = async (token: string) => {
  const current = props.modelValue.template ?? ''
  const caret = lastCaret.value
  let nextTemplate: string
  let nextPos: number

  if (caret && caret.start <= current.length && caret.end <= current.length) {
    nextTemplate = `${current.slice(0, caret.start)}${token}${current.slice(caret.end)}`
    nextPos = caret.start + token.length
  } else {
    nextTemplate = current ? `${current}_${token}` : token
    nextPos = nextTemplate.length
  }

  varsOpen.value = false
  update({ presetId: undefined, template: nextTemplate })
  lastCaret.value = { start: nextPos, end: nextPos }

  await nextTick()
  const el = getInputElement()
  if (el) {
    el.focus()
    el.setSelectionRange(nextPos, nextPos)
  }
}
</script>

<template>
  <PanelSection :title="t('steps.output.namingLabel')">
    <template v-if="showAutoReset" #actions>
      <StatusBadge
        v-if="isAuto"
        tone="brand"
        variant="soft"
        size="xs"
        data-testid="naming-auto-badge"
      >
        {{ t('steps.output.namingAutoBadge') }}
      </StatusBadge>
      <AppButton
        v-else
        type="button"
        variant="ghost"
        size="xs"
        :disabled="disabled"
        data-testid="naming-reset-auto-btn"
        class="h-6 px-1.5 text-micro"
        @click="resetToAuto"
      >
        <RotateCcw class="size-3" aria-hidden="true" />
        <span>{{ t('steps.output.namingResetAuto') }}</span>
      </AppButton>
    </template>

    <OptionGroup :divided="false">
      <div class="space-y-2 p-2.5">
        <SelectField
          v-if="namingPresets.length > 0"
          size="sm"
          class="w-full"
          :disabled="disabled"
          :options="presetOptions"
          :model-value="modelValue.presetId ?? ''"
          @update:model-value="handlePresetChange"
        />

        <div class="relative flex items-center">
          <AppInput
            ref="inputCompRef"
            size="sm"
            mono
            class="pr-9"
            :disabled="disabled"
            data-testid="naming-template-input"
            :placeholder="
              t('steps.output.namingDefaultPlaceholder', { template: effectiveDefault })
            "
            :model-value="modelValue.template ?? ''"
            @update:model-value="handleTemplateInput"
            @keyup="rememberCaret"
            @click="rememberCaret"
            @select="rememberCaret"
            @blur="rememberCaret"
          />

          <AppPopover v-model:open="varsOpen">
            <AppPopoverTrigger as-child>
              <button
                type="button"
                :disabled="disabled"
                :title="t('steps.output.namingInsertVarBtn')"
                :aria-label="t('steps.output.namingInsertVarBtn')"
                data-testid="naming-insert-var-trigger"
                class="absolute right-1 inline-flex size-6 cursor-pointer items-center justify-center rounded-sm text-muted-foreground transition-[color,background-color,scale] duration-150 outline-none hover:bg-muted/80 hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/40 active:scale-[0.96] disabled:pointer-events-none disabled:opacity-40"
              >
                <Braces class="size-3.5" aria-hidden="true" />
              </button>
            </AppPopoverTrigger>

            <AppPopoverContent align="end" class="w-64 p-1">
              <button
                v-for="item in PLACEHOLDERS"
                :key="item.token"
                type="button"
                :data-testid="`naming-var-${item.token.slice(1, -1)}`"
                class="flex w-full cursor-pointer items-center justify-between gap-2 rounded-sm px-2 py-1.5 text-left transition-colors hover:bg-muted/80 focus-visible:bg-muted focus-visible:outline-none"
                @click="insertToken(item.token)"
              >
                <span class="font-mono text-micro font-medium text-tone-brand-fg">
                  {{ item.token }}
                </span>
                <span class="truncate text-micro text-muted-foreground">
                  {{ t(item.descKey) }}
                </span>
              </button>
            </AppPopoverContent>
          </AppPopover>
        </div>
      </div>

      <div class="space-y-1 border-t border-border-subtle bg-surface-2/60 px-3 py-2">
        <div class="text-micro text-muted-foreground">
          {{ t('steps.output.namingPreviewLabel') }}
        </div>
        <div
          data-testid="naming-preview-example"
          class="line-clamp-3 font-mono text-caption leading-snug font-medium break-all text-foreground select-text"
          :title="previewName"
        >
          {{ previewName }}
        </div>
      </div>
    </OptionGroup>
  </PanelSection>
</template>
