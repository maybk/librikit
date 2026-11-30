import { isKnownBookGenre } from '@/constants/bookGenres'
import { resolvedLocale, t } from '@/lib/i18n'
import type { ChapterEntry } from '@/types/workbench'
import { formatBytes, formatDisplayPath, formatParentDir } from '@/utils/format'

export { formatBytes, formatDisplayPath, formatParentDir }

export function formatChapterTitle(
  chapter?: Pick<ChapterEntry, 'title' | 'kind'> | null,
  overrideTitle?: string | null,
): string {
  const explicit = (overrideTitle ?? '').trim()
  if (explicit) return explicit
  const title = (chapter?.title ?? '').trim()
  if (title) return title
  if (chapter?.kind === 'front_matter') return t('workbench.outline.frontMatter')
  if (chapter?.kind === 'full_text') return t('workbench.outline.fullText')
  return t('workbench.outline.untitledChapter')
}

export function formatBookGenre(genre?: string): string {
  const trimmed = (genre ?? '').trim()
  if (!trimmed) return ''
  if (isKnownBookGenre(trimmed)) {
    return t(`workbench.genres.${trimmed}`)
  }
  return trimmed
}

export function formatCount(value?: number): string {
  const num = typeof value === 'number' && Number.isFinite(value) ? Math.max(0, value) : 0
  return new Intl.NumberFormat(resolvedLocale.value).format(num)
}

export function formatPercent(ratio?: number): string {
  const num = typeof ratio === 'number' && Number.isFinite(ratio) ? ratio : 0
  return new Intl.NumberFormat(resolvedLocale.value, {
    style: 'percent',
    maximumFractionDigits: 0,
  }).format(num)
}

export function formatRunesCount(runes?: number): string {
  return t('workbench.stats.runesCount', { count: formatCount(runes) })
}

export function formatCompactRunes(runes?: number): string {
  const num = typeof runes === 'number' && Number.isFinite(runes) ? Math.max(0, runes) : 0
  if (num < 10_000) return formatRunesCount(num)
  if (resolvedLocale.value.startsWith('zh')) {
    return t('workbench.stats.runesWan', { count: (num / 10_000).toFixed(1) })
  }
  const compact = new Intl.NumberFormat(resolvedLocale.value, {
    notation: 'compact',
    maximumFractionDigits: 1,
  }).format(num)
  return t('workbench.stats.runesCount', { count: compact })
}

export function formatDateTime(iso?: string): string {
  if (!iso) return '—'
  const date = new Date(iso)
  if (Number.isNaN(date.getTime())) return iso
  return new Intl.DateTimeFormat(resolvedLocale.value, {
    month: 'short',
    day: 'numeric',
    hour: '2-digit',
    minute: '2-digit',
  }).format(date)
}
