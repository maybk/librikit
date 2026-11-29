<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { FileOutput, Loader2 } from '@lucide/vue'
import InlineAlert from '@/components/common/InlineAlert.vue'
import SelectField, { type SelectOption } from '@/components/common/SelectField.vue'
import StatusBadge from '@/components/common/StatusBadge.vue'
import {
  estimateSourceLineHeight,
  getLineGutterWidthClass,
} from '@/components/workbench/lineGutter'
import { useDelayedLoading } from '@/composables/useDelayedLoading'
import { useMeasuredVirtualizer } from '@/composables/useMeasuredVirtualizer'
import { t } from '@/lib/i18n'
import { formatBytes, formatCount } from '@/presentation/format'
import type { OutputPreviewTarget } from '@/stores/helpers/workbenchPreview'
import type { OutputPreviewResult, PlannedFile } from '@/types/workbench'

const props = withDefaults(
  defineProps<{
    files: readonly PlannedFile[]
    activeTarget?: OutputPreviewTarget | null
    preview?: OutputPreviewResult | null
    loading?: boolean
    blockingMessage?: string | null
  }>(),
  {
    activeTarget: null,
    preview: null,
    loading: false,
    blockingMessage: null,
  },
)

const emit = defineEmits<{
  'select-target': [target: OutputPreviewTarget]
}>()

const scrollRef = ref<HTMLElement | null>(null)

const encodeTarget = (fileIndex: number, isToc: boolean) => `${isToc ? 'toc' : 'seg'}:${fileIndex}`

const activeValue = computed(() => {
  if (props.activeTarget) {
    return encodeTarget(props.activeTarget.fileIndex, props.activeTarget.isToc)
  }
  const first = props.files[0]
  return first ? encodeTarget(first.index, Boolean(first.isToc)) : ''
})

const fileOptions = computed<SelectOption[]>(() =>
  props.files.map((f) => ({
    value: encodeTarget(f.index, Boolean(f.isToc)),
    label: f.isToc ? `[${t('workbench.outputBar.tocBadge')}] ${f.fileName}` : f.fileName,
  })),
)

const lines = computed(() => {
  const text = props.preview?.text ?? ''
  if (!text) return []
  return text.split('\n')
})

const gutterWidthClass = computed(() => getLineGutterWidthClass(lines.value.length))

const titleRangeText = computed(() => {
  const p = props.preview
  if (!p || p.isToc) return ''
  if (p.firstTitle && p.lastTitle && p.firstTitle !== p.lastTitle) {
    return `${p.firstTitle} ~ ${p.lastTitle}`
  }
  return p.firstTitle || ''
})

const showSlowLoading = useDelayedLoading(() => props.loading)
const hasContent = computed(() => Boolean(props.preview) && lines.value.length > 0)

const { virtualizer, measureRow, remeasure } = useMeasuredVirtualizer({
  scrollRef,
  count: () => lines.value.length,
  getItemKey: (index) =>
    `${props.preview?.fileName ?? ''}:${props.preview?.isToc ? 'toc' : 'seg'}:${index}`,
  estimateSize: (index) =>
    estimateSourceLineHeight(lines.value[index] ?? '', {
      monoFont: true,
      containerWidth: scrollRef.value?.clientWidth,
    }),
  overscan: 20,
})

watch(
  () => [props.preview?.fileName, props.preview?.text] as const,
  () => {
    if (scrollRef.value) scrollRef.value.scrollTop = 0
    virtualizer.value.scrollToOffset(0)
    remeasure()
  },
  { flush: 'post' },
)

const handleSelectFile = (val: string) => {
  const [kind, idxStr] = val.split(':')
  const fileIndex = Number.parseInt(idxStr ?? '0', 10)
  if (!Number.isFinite(fileIndex)) return
  emit('select-target', { fileIndex, isToc: kind === 'toc' })
}
</script>

<template>
  <div data-testid="output-file-preview" class="flex min-h-0 flex-1 flex-col bg-background">
    <div
      class="flex flex-wrap items-center justify-between gap-2 border-b border-border-subtle bg-surface-0/75 px-3 py-2"
    >
      <div class="flex min-w-0 flex-1 items-center gap-2">
        <FileOutput class="size-3.5 shrink-0 text-tone-brand-fg" aria-hidden="true" />
        <SelectField
          v-if="fileOptions.length > 0"
          size="sm"
          class="min-w-0 max-w-md flex-1"
          :options="fileOptions"
          :model-value="activeValue"
          :aria-label="t('workbench.preview.outputFileSelectAria')"
          test-id="output-preview-file-select"
          @update:model-value="handleSelectFile"
        />
      </div>

      <div v-if="preview" class="flex shrink-0 flex-wrap items-center gap-1.5 text-micro">
        <StatusBadge tone="neutral" variant="soft" size="xs" mono>
          {{ preview.format.toUpperCase() }}
        </StatusBadge>
        <StatusBadge tone="neutral" variant="soft" size="xs" mono>
          {{ preview.encoding }} · {{ preview.lineEnding }}
        </StatusBadge>
        <span class="font-mono text-muted-foreground tabular-nums">
          {{
            preview.isToc
              ? t('workbench.preview.outputTocMeta')
              : t('workbench.preview.outputChaptersMeta', { count: formatCount(preview.chapters) })
          }}
        </span>
        <span class="font-mono text-muted-foreground tabular-nums">
          {{ formatBytes(preview.estimatedLen) }}
        </span>
      </div>
    </div>

    <div
      v-if="titleRangeText"
      class="truncate border-b border-border-subtle bg-surface-2/40 px-4 py-1.5 text-micro text-muted-foreground"
      :title="titleRangeText"
    >
      {{ titleRangeText }}
    </div>

    <div v-if="blockingMessage" class="p-4">
      <InlineAlert tone="danger" :message="blockingMessage" />
    </div>

    <div v-else-if="hasContent" class="relative flex min-h-0 flex-1 flex-col">
      <div
        ref="scrollRef"
        :class="[
          'min-h-0 flex-1 overflow-x-hidden overflow-y-auto px-1.5 py-2 transition-opacity duration-150',
          showSlowLoading && 'opacity-65',
        ]"
      >
        <div class="relative w-full" :style="{ height: `${virtualizer.getTotalSize()}px` }">
          <div
            v-for="vRow in virtualizer.getVirtualItems()"
            :key="String(vRow.key)"
            :ref="measureRow"
            :data-index="vRow.index"
            class="absolute top-0 left-0 flex min-h-6 w-full items-start gap-3.5 rounded-sm py-0.5 pl-1.5 pr-3 font-mono text-caption leading-6"
            :style="{ transform: `translateY(${vRow.start}px)` }"
          >
            <span
              :class="[
                gutterWidthClass,
                'inline-flex h-6 shrink-0 items-center justify-end text-micro text-muted-foreground/65 tabular-nums select-none',
              ]"
            >
              {{ vRow.index + 1 }}
            </span>
            <span class="min-w-0 flex-1 whitespace-pre-wrap break-words text-foreground">{{
              lines[vRow.index] || ' '
            }}</span>
          </div>
        </div>

        <div
          v-if="preview?.truncated"
          class="mx-1.5 mt-3 rounded-lg border border-border bg-card px-3.5 py-2 text-caption text-muted-foreground"
        >
          {{ t('workbench.preview.outputTruncatedNotice') }}
        </div>
      </div>

      <div
        v-if="showSlowLoading"
        data-testid="output-preview-loading-overlay"
        class="pointer-events-none absolute top-3 right-3 flex items-center justify-center rounded-md border border-border bg-card/90 p-1.5 text-muted-foreground shadow-sm backdrop-blur-xs"
      >
        <Loader2 class="size-3.5 motion-safe:animate-spin" aria-hidden="true" />
      </div>
    </div>

    <div
      v-else-if="loading"
      class="flex min-h-0 flex-1 items-center justify-center text-muted-foreground"
    >
      <Loader2 v-if="showSlowLoading" class="size-5 motion-safe:animate-spin" aria-hidden="true" />
    </div>

    <div
      v-else
      class="flex min-h-0 flex-1 items-center justify-center px-6 text-center text-caption text-muted-foreground"
    >
      {{ t('workbench.preview.outputEmpty') }}
    </div>
  </div>
</template>
