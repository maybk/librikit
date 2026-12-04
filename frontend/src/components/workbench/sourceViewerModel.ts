import { computed } from 'vue'
import type { VirtualItem } from '@tanstack/vue-virtual'
import {
  getLineGutterWidthClass,
  type ReadingLayoutMetrics,
} from '@/components/workbench/lineGutter'
import { resolveReadingLineMetrics, resolveReadingWidthPx } from '@/constants/reading'
import { createLiteralSearchMatcher } from '@/domain/workbench'
import { t } from '@/lib/i18n'
import type { TextHighlightSpec } from '@/types/search'
import type { ReadingSettings } from '@/types/settings'
import type { ChapterEntry } from '@/types/workbench'

export interface SourceViewerPropsLike {
  chapter: ChapterEntry | null
  prevChapter: ChapterEntry | null
  nextChapter: ChapterEntry | null
  lines: readonly string[]
  startLine: number
  totalLines: number
  truncated: boolean
  loading: boolean
  loadMoreError: boolean
  autoLoadCapped: boolean
  highlightLine: number | null
  textHighlight: TextHighlightSpec | null
  readingSettings: ReadingSettings | null
  monoFont: boolean
  focusMode: boolean
  busy: boolean
}

export function useSourceViewerModel(
  props: SourceViewerPropsLike,
  getVirtualItems: () => VirtualItem[],
  getContextState: () => { open: boolean; line: number },
) {
  const effectiveTotalLines = computed(() =>
    Math.max(props.totalLines, props.chapter?.lines ?? 0, props.startLine + props.lines.length),
  )
  const showGutter = computed(() => props.monoFont)
  const firstLineIndent = computed(
    () => !props.monoFont && Boolean(props.readingSettings?.firstLineIndent),
  )

  const readingMetrics = computed<ReadingLayoutMetrics>(() => {
    const r = props.readingSettings
    const { ratio, paragraphPyPx } = resolveReadingLineMetrics(r?.lineHeight ?? 'standard')
    return {
      fontSize: r?.fontSize ?? 16,
      lineHeightRatio: ratio,
      paragraphPyPx,
      maxWidthPx: props.focusMode ? resolveReadingWidthPx(r?.contentWidth ?? 'standard') : null,
      firstLineIndent: Boolean(r?.firstLineIndent),
    }
  })

  const typographyKey = computed(() => {
    const m = readingMetrics.value
    const family = props.readingSettings?.fontFamily ?? 'sans'
    return `${family}:${m.fontSize}:${m.lineHeightRatio}:${m.maxWidthPx ?? 'full'}:${m.firstLineIndent ? 1 : 0}:${props.focusMode ? 1 : 0}`
  })

  const canSplitLine = (actualLine: number): boolean => {
    if (!props.chapter || props.busy) return false
    const minLine = props.chapter.hasTitleLine ? 0 : 1
    return actualLine >= minLine && actualLine < effectiveTotalLines.value
  }

  const gutterWidthClass = computed(() =>
    getLineGutterWidthClass(Math.max(1, effectiveTotalLines.value)),
  )
  const showChapterHeading = computed(() =>
    Boolean(props.chapter?.hasTitleLine && props.chapter.title && props.startLine === 0),
  )
  const showChapterEndNav = computed(
    () =>
      props.focusMode &&
      !props.monoFont &&
      !props.loading &&
      !props.truncated &&
      Boolean(props.prevChapter || props.nextChapter),
  )

  const highlightMatcher = computed(() =>
    props.textHighlight?.mode === 'literal'
      ? createLiteralSearchMatcher(props.textHighlight.query, props.textHighlight.matchCase)
      : null,
  )
  const highlightSpansByLine = computed(() =>
    props.textHighlight?.mode === 'spans' ? props.textHighlight.lineSpans : null,
  )
  const isHeadingSearchFocus = computed(() => Boolean(props.textHighlight?.activeInTitle))

  const visibleRows = computed(() => {
    const ctx = getContextState()
    const activeLine = props.textHighlight?.activeLine ?? null
    const activeCol = props.textHighlight?.activeMatchCol ?? null
    const activeInTitle = Boolean(props.textHighlight?.activeInTitle)
    return getVirtualItems().map((vRow) => {
      const actualLine = props.startLine + vRow.index
      const rawText = props.lines[vRow.index] ?? ''
      return {
        key: String(vRow.key),
        index: vRow.index,
        start: vRow.start,
        actualLine,
        lineNumber: actualLine + 1,
        rawText,
        isBlank: rawText.trim().length === 0,
        canSplit: canSplitLine(actualLine),
        isHighlighted: props.highlightLine === actualLine,
        isSearchFocus: !activeInTitle && activeLine === actualLine,
        highlightSpans: highlightSpansByLine.value?.get(actualLine) ?? null,
        activeMatchCol: !activeInTitle && activeLine === actualLine ? activeCol : null,
        contextActive: ctx.open && ctx.line === actualLine,
      }
    })
  })

  const footerNotice = computed(() => {
    if (props.loadMoreError) {
      return {
        message: t('workbench.preview.loadMoreErrorNotice'),
        button: t('workbench.preview.retryLoadMore'),
      }
    }
    if (props.autoLoadCapped) {
      return {
        message: t('workbench.preview.autoLoadCappedNotice'),
        button: t('workbench.preview.loadNextSegment'),
      }
    }
    return {
      message: t('workbench.preview.truncatedNotice'),
      button: t('workbench.preview.loadMore'),
    }
  })

  return {
    effectiveTotalLines,
    showGutter,
    firstLineIndent,
    readingMetrics,
    typographyKey,
    canSplitLine,
    gutterWidthClass,
    showChapterHeading,
    showChapterEndNav,
    highlightMatcher,
    highlightSpansByLine,
    isHeadingSearchFocus,
    visibleRows,
    footerNotice,
  }
}
