<script setup lang="ts">
import { computed } from 'vue'
import { ScissorsLineDashed } from '@lucide/vue'
import HighlightedText from '@/components/workbench/HighlightedText.vue'
import { LEADING_SPACE_RE } from '@/components/workbench/lineGutter'
import type { LiteralSearchMatcher } from '@/domain/workbench'
import { t } from '@/lib/i18n'
import type { HighlightSpan } from '@/types/search'

const props = withDefaults(
  defineProps<{
    lineNumber: number
    rawText: string
    gutterWidthClass: string
    monoFont: boolean
    showGutter?: boolean
    firstLineIndent?: boolean
    canSplit: boolean
    isTitle: boolean
    isBlank: boolean
    highlightMatcher?: LiteralSearchMatcher | null
    highlightSpans?: readonly HighlightSpan[] | null
    activeMatchCol?: number | null
  }>(),
  {
    showGutter: true,
    firstLineIndent: false,
    highlightMatcher: null,
    highlightSpans: null,
    activeMatchCol: null,
  },
)

const emit = defineEmits<{
  split: []
}>()

const displayLine = computed(() => {
  if (props.monoFont) {
    return { text: props.rawText || ' ', leadingTrim: 0 }
  }
  const stripped = props.rawText.replace(LEADING_SPACE_RE, '')
  return {
    text: stripped || ' ',
    leadingTrim: stripped ? props.rawText.length - stripped.length : props.rawText.length,
  }
})

const gutterToneClass = computed(() => {
  if (props.monoFont) return 'h-6 text-muted-foreground/70'
  if (props.isBlank) return 'h-2.5 text-transparent'
  return 'h-(--reading-gutter-height) text-muted-foreground/45'
})

const showGutterSplit = computed(
  () => props.showGutter && props.canSplit && (props.monoFont || !props.isBlank),
)

const splitAriaLabel = computed(() =>
  t('workbench.preview.splitHereAria', { line: String(props.lineNumber) }),
)
</script>

<template>
  <template v-if="showGutter">
    <button
      v-if="showGutterSplit"
      type="button"
      data-split-trigger
      :aria-label="splitAriaLabel"
      :data-testid="`source-split-line-${lineNumber}`"
      :class="[
        gutterWidthClass,
        gutterToneClass,
        'group/gutter relative inline-flex shrink-0 cursor-pointer items-center justify-end rounded-sm font-mono text-micro tabular-nums select-none transition-colors hover:bg-tone-brand-soft hover:text-tone-brand-fg focus-visible:bg-tone-brand-soft focus-visible:text-tone-brand-fg focus-visible:ring-2 focus-visible:ring-ring/40 focus-visible:outline-none active:scale-[0.96]',
      ]"
      @click="emit('split')"
    >
      <span
        class="transition-opacity duration-150 group-hover/gutter:opacity-0 group-focus-visible/gutter:opacity-0"
      >
        {{ lineNumber }}
      </span>
      <span
        class="pointer-events-none absolute inset-0 inline-flex scale-75 items-center justify-center text-tone-brand-fg opacity-0 transition-[opacity,transform] duration-150 ease-out group-hover/gutter:scale-100 group-hover/gutter:opacity-100 group-focus-visible/gutter:scale-100 group-focus-visible/gutter:opacity-100"
      >
        <ScissorsLineDashed class="size-3.5" aria-hidden="true" />
      </span>
    </button>

    <span
      v-else
      :class="[
        gutterWidthClass,
        gutterToneClass,
        'inline-flex shrink-0 items-center justify-end font-mono text-micro tabular-nums select-none',
      ]"
    >
      {{ lineNumber }}
    </span>
  </template>

  <span
    :class="[
      'min-w-0 flex-1 break-words text-foreground',
      monoFont
        ? 'whitespace-pre-wrap'
        : isTitle
          ? 'reading-surface text-reading-title font-semibold tracking-tight [text-wrap:balance]'
          : [
              'reading-surface text-reading text-justify [line-break:strict] [text-autospace:normal]',
              firstLineIndent && !isBlank && 'reading-indent',
            ],
    ]"
  >
    <HighlightedText
      :text="displayLine.text"
      :matcher="highlightMatcher"
      :spans="highlightSpans"
      :offset-shift="displayLine.leadingTrim"
      :active-match-col="activeMatchCol"
    />
  </span>
</template>
