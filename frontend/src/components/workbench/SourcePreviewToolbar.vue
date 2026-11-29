<script setup lang="ts">
import { computed } from 'vue'
import { BookOpen, ChevronLeft, ChevronRight, Pilcrow } from '@lucide/vue'
import AppButton from '@/components/base/button/AppButton.vue'
import SegmentedControl from '@/components/common/SegmentedControl.vue'
import StatusBadge from '@/components/common/StatusBadge.vue'
import type { MergedHostMeta } from '@/domain/workbench'
import { t } from '@/lib/i18n'
import { formatCount } from '@/presentation/format'
import type { OutlineNode, PreviewViewMode } from '@/types/workbench'

const props = withDefaults(
  defineProps<{
    node: OutlineNode | null
    nodeTitle?: string
    previewMode: PreviewViewMode
    monoFont: boolean
    canPrevChapter?: boolean
    canNextChapter?: boolean
    mergedMeta?: MergedHostMeta | null
  }>(),
  {
    nodeTitle: '',
    canPrevChapter: false,
    canNextChapter: false,
    mergedMeta: null,
  },
)

const emit = defineEmits<{
  'update:previewMode': [mode: PreviewViewMode]
  'toggle-font': []
  'prev-chapter': []
  'next-chapter': []
}>()

const modeOptions = computed(() => [
  {
    value: 'source' as const,
    label: t('workbench.preview.modeSource'),
    testId: 'preview-mode-source',
  },
  {
    value: 'diff' as const,
    label: t('workbench.preview.modeDiff'),
    testId: 'preview-toggle-diff',
  },
  {
    value: 'output' as const,
    label: t('workbench.preview.modeOutput'),
    testId: 'preview-mode-output',
  },
])

const headingLabel = computed(() => {
  if (props.nodeTitle) return props.nodeTitle
  if (!props.node) return ''
  if (props.node.title.display || props.node.title.raw) {
    return props.node.title.display || props.node.title.raw
  }
  if (props.node.kind === 'front_matter') return t('workbench.outline.frontMatter')
  if (props.node.kind === 'full_text') return t('workbench.outline.fullText')
  return ''
})

const lineSpanLabel = computed(() => {
  if (!props.node) return ''
  return t('workbench.preview.lineSpan', {
    start: String(props.node.range.startLine + 1),
    end: String(props.node.range.endLine + 1),
  })
})

const headingTooltip = computed(() => {
  if (!headingLabel.value) return undefined
  return lineSpanLabel.value ? `${headingLabel.value} · ${lineSpanLabel.value}` : headingLabel.value
})
</script>

<template>
  <div
    class="@container flex h-11 shrink-0 items-center justify-between gap-2 border-b border-border bg-card/85 px-3"
  >
    <div class="flex min-w-0 flex-1 items-center gap-2 overflow-hidden">
      <div v-if="previewMode === 'source' && node" class="flex shrink-0 items-center gap-0.5">
        <AppButton
          type="button"
          variant="ghost"
          size="icon-xs"
          :disabled="!canPrevChapter"
          :aria-label="t('workbench.preview.prevChapterAria')"
          :title="t('workbench.preview.prevChapterAria')"
          data-testid="preview-prev-chapter"
          @click="emit('prev-chapter')"
        >
          <ChevronLeft class="size-3.5" aria-hidden="true" />
        </AppButton>
        <AppButton
          type="button"
          variant="ghost"
          size="icon-xs"
          :disabled="!canNextChapter"
          :aria-label="t('workbench.preview.nextChapterAria')"
          :title="t('workbench.preview.nextChapterAria')"
          data-testid="preview-next-chapter"
          @click="emit('next-chapter')"
        >
          <ChevronRight class="size-3.5" aria-hidden="true" />
        </AppButton>
      </div>

      <span
        class="min-w-0 truncate text-caption font-semibold text-foreground"
        :title="headingTooltip"
      >
        {{
          previewMode === 'source'
            ? headingLabel || t('workbench.preview.title')
            : previewMode === 'diff'
              ? t('workbench.preview.modeDiff')
              : t('workbench.preview.modeOutput')
        }}
      </span>

      <span
        v-if="previewMode === 'source' && lineSpanLabel"
        class="hidden shrink-0 font-mono text-micro text-muted-foreground tabular-nums @[640px]:inline"
      >
        {{ lineSpanLabel }}
      </span>

      <StatusBadge
        v-if="previewMode === 'source' && mergedMeta"
        tone="info"
        variant="soft"
        size="xs"
        data-testid="preview-merged-badge"
        class="hidden shrink-0 @[460px]:inline-flex"
      >
        {{
          t('workbench.preview.mergedBadge', {
            count: String(mergedMeta.attachedCount),
            runes: formatCount(mergedMeta.totalRunes),
          })
        }}
      </StatusBadge>
    </div>

    <div class="flex shrink-0 items-center gap-1.5">
      <AppButton
        v-if="previewMode === 'source'"
        type="button"
        variant="ghost"
        size="xs"
        :aria-pressed="monoFont"
        :aria-label="t('workbench.preview.fontToggleAria')"
        :title="
          monoFont
            ? t('workbench.preview.fontSwitchToReading')
            : t('workbench.preview.fontSwitchToMono')
        "
        data-testid="preview-font-toggle"
        class="h-7 px-2"
        @click="emit('toggle-font')"
      >
        <Pilcrow v-if="monoFont" class="size-3.5" aria-hidden="true" />
        <BookOpen v-else class="size-3.5" aria-hidden="true" />
        <span class="hidden @[520px]:inline">
          {{ monoFont ? t('workbench.preview.fontMono') : t('workbench.preview.fontReading') }}
        </span>
      </AppButton>

      <SegmentedControl
        size="xs"
        :model-value="previewMode"
        :options="modeOptions"
        :aria-label="t('workbench.preview.modeAria')"
        @update:model-value="emit('update:previewMode', $event)"
      />
    </div>
  </div>
</template>
