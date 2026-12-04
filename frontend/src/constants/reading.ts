export interface ReadingThemeMetaItem {
  id: string
  labelKey: string
  sampleLine1Key: string
  sampleLine2Key: string
  surfaceColor: string
  inkColor: string
  isDark: boolean
}

export const READING_THEME_META = [
  {
    id: 'system',
    labelKey: 'settings.reading.themes.system.label',
    sampleLine1Key: 'settings.reading.themes.system.sample1',
    sampleLine2Key: 'settings.reading.themes.system.sample2',
    surfaceColor: 'var(--app-base-background)',
    inkColor: 'var(--app-base-foreground)',
    isDark: false,
  },
  {
    id: 'paper',
    labelKey: 'settings.reading.themes.paper.label',
    sampleLine1Key: 'settings.reading.themes.paper.sample1',
    sampleLine2Key: 'settings.reading.themes.paper.sample2',
    surfaceColor: 'oklch(0.985 0.004 85)',
    inkColor: 'oklch(0.22 0.012 250)',
    isDark: false,
  },
  {
    id: 'linen',
    labelKey: 'settings.reading.themes.linen.label',
    sampleLine1Key: 'settings.reading.themes.linen.sample1',
    sampleLine2Key: 'settings.reading.themes.linen.sample2',
    surfaceColor: 'oklch(0.938 0.024 78)',
    inkColor: 'oklch(0.265 0.028 58)',
    isDark: false,
  },
  {
    id: 'celadon',
    labelKey: 'settings.reading.themes.celadon.label',
    sampleLine1Key: 'settings.reading.themes.celadon.sample1',
    sampleLine2Key: 'settings.reading.themes.celadon.sample2',
    surfaceColor: 'oklch(0.932 0.028 154)',
    inkColor: 'oklch(0.235 0.028 164)',
    isDark: false,
  },
  {
    id: 'night',
    labelKey: 'settings.reading.themes.night.label',
    sampleLine1Key: 'settings.reading.themes.night.sample1',
    sampleLine2Key: 'settings.reading.themes.night.sample2',
    surfaceColor: 'oklch(0.185 0.009 250)',
    inkColor: 'oklch(0.845 0.008 85)',
    isDark: true,
  },
  {
    id: 'emerald',
    labelKey: 'settings.reading.themes.emerald.label',
    sampleLine1Key: 'settings.reading.themes.emerald.sample1',
    sampleLine2Key: 'settings.reading.themes.emerald.sample2',
    surfaceColor: 'oklch(0.145 0.018 166)',
    inkColor: 'oklch(0.765 0.068 158)',
    isDark: true,
  },
] as const satisfies readonly ReadingThemeMetaItem[]

export const READING_FONT_META = [
  { id: 'sans', labelKey: 'settings.reading.fontSans' },
  { id: 'serif', labelKey: 'settings.reading.fontSerif' },
] as const

export const READING_LINE_HEIGHT_META = [
  { id: 'compact', labelKey: 'settings.reading.lineCompact', ratio: 1.6, paragraphPyPx: 5 },
  { id: 'standard', labelKey: 'settings.reading.lineStandard', ratio: 1.8, paragraphPyPx: 7 },
  { id: 'relaxed', labelKey: 'settings.reading.lineRelaxed', ratio: 2.0, paragraphPyPx: 10 },
] as const

export const READING_WIDTH_META = [
  { id: 'narrow', labelKey: 'settings.reading.widthNarrow', maxWidthPx: 640 },
  { id: 'standard', labelKey: 'settings.reading.widthStandard', maxWidthPx: 760 },
  { id: 'wide', labelKey: 'settings.reading.widthWide', maxWidthPx: 920 },
  { id: 'full', labelKey: 'settings.reading.widthFull', maxWidthPx: null },
] as const

export const MIN_READING_FONT_SIZE = 14
export const MAX_READING_FONT_SIZE = 24
export const DEFAULT_READING_FONT_SIZE = 16

export const DEFAULT_READING_THEME = 'system' satisfies (typeof READING_THEME_META)[number]['id']
export const DEFAULT_READING_FONT = 'sans' satisfies (typeof READING_FONT_META)[number]['id']
export const DEFAULT_READING_LINE_HEIGHT =
  'standard' satisfies (typeof READING_LINE_HEIGHT_META)[number]['id']
export const DEFAULT_READING_WIDTH = 'standard' satisfies (typeof READING_WIDTH_META)[number]['id']

export function resolveReadingLineMetrics(id: string): { ratio: number; paragraphPyPx: number } {
  const hit = READING_LINE_HEIGHT_META.find((item) => item.id === id)
  return hit
    ? { ratio: hit.ratio, paragraphPyPx: hit.paragraphPyPx }
    : { ratio: 1.8, paragraphPyPx: 7 }
}

export function resolveReadingWidthPx(id: string): number | null {
  const hit = READING_WIDTH_META.find((item) => item.id === id)
  return hit ? hit.maxWidthPx : 760
}

export function resolveReadingThemeScheme(id: string): 'light' | 'dark' | undefined {
  if (id === 'system') return undefined
  const hit = READING_THEME_META.find((item) => item.id === id)
  if (!hit) return undefined
  return hit.isDark ? 'dark' : 'light'
}
