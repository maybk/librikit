export interface AccentMetaItem {
  id: string
  labelKey: string
  descriptionKey: string
  swatchColor: string
  swatchForeground: string
}

export const ACCENT_META = [
  {
    id: 'kit',
    labelKey: 'settings.appearance.accent.kit.label',
    descriptionKey: 'settings.appearance.accent.kit.description',
    swatchColor: 'var(--kit-cobalt-solid)',
    swatchForeground: 'var(--kit-cobalt-on-solid)',
  },
  {
    id: 'pine',
    labelKey: 'settings.appearance.accent.pine.label',
    descriptionKey: 'settings.appearance.accent.pine.description',
    swatchColor: 'var(--kit-pine-solid)',
    swatchForeground: 'var(--kit-pine-on-solid)',
  },
  {
    id: 'ink',
    labelKey: 'settings.appearance.accent.ink.label',
    descriptionKey: 'settings.appearance.accent.ink.description',
    swatchColor: 'var(--kit-ink-solid)',
    swatchForeground: 'var(--kit-ink-on-solid)',
  },
] as const satisfies readonly AccentMetaItem[]

export const THEME_MODE_META = [
  { id: 'system', labelKey: 'settings.appearance.modeSystem' },
  { id: 'light', labelKey: 'settings.appearance.modeLight' },
  { id: 'dark', labelKey: 'settings.appearance.modeDark' },
] as const

export const DEFAULT_THEME_MODE = 'system' satisfies (typeof THEME_MODE_META)[number]['id']
export const DEFAULT_ACCENT = 'kit' satisfies (typeof ACCENT_META)[number]['id']
