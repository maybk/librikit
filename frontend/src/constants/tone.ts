export const TONES = ['neutral', 'brand', 'info', 'success', 'warning', 'danger'] as const
export type Tone = (typeof TONES)[number]

export interface ToneStyleSet {
  tone: Tone
  pill: string
  badge: string
  dot: string
  iconBox: string
  text: string
  border: string
  softBg: string
  solidBg: string
  panel: string
  surface: string
  tile: string
}

export const TONE_CLASSES: Record<Tone, ToneStyleSet> = {
  neutral: {
    tone: 'neutral',
    pill: 'bg-muted text-muted-foreground',
    badge: 'bg-tone-neutral-soft text-tone-neutral-fg border-tone-neutral-border',
    dot: 'bg-tone-neutral-solid',
    iconBox: 'bg-tone-neutral-soft text-tone-neutral-fg border-tone-neutral-border',
    text: 'text-tone-neutral-fg',
    border: 'border-tone-neutral-border',
    softBg: 'bg-tone-neutral-soft',
    solidBg: 'bg-tone-neutral-solid',
    panel: 'bg-tone-neutral-soft border-tone-neutral-border text-tone-neutral-fg',
    surface: 'ring-1 ring-border/70',
    tile: 'border-border-subtle bg-surface-2/75 text-muted-foreground hover:border-border hover:bg-muted',
  },
  brand: {
    tone: 'brand',
    pill: 'bg-tone-brand-soft text-tone-brand-fg',
    badge: 'bg-tone-brand-soft text-tone-brand-fg border-tone-brand-border',
    dot: 'bg-tone-brand-solid',
    iconBox: 'bg-tone-brand-soft text-tone-brand-fg border-tone-brand-border',
    text: 'text-tone-brand-fg',
    border: 'border-tone-brand-border',
    softBg: 'bg-tone-brand-soft',
    solidBg: 'bg-tone-brand-solid',
    panel: 'bg-tone-brand-soft border-tone-brand-border text-tone-brand-fg',
    surface: 'surface-tone-brand ring-1 ring-tone-brand-border/50',
    tile: 'border-tone-brand-border/55 bg-tone-brand-soft/75 text-tone-brand-fg hover:border-tone-brand-border hover:bg-tone-brand-soft',
  },
  info: {
    tone: 'info',
    pill: 'bg-tone-info-soft text-tone-info-fg',
    badge: 'bg-tone-info-soft text-tone-info-fg border-tone-info-border',
    dot: 'bg-tone-info-solid',
    iconBox: 'bg-tone-info-soft text-tone-info-fg border-tone-info-border',
    text: 'text-tone-info-fg',
    border: 'border-tone-info-border',
    softBg: 'bg-tone-info-soft',
    solidBg: 'bg-tone-info-solid',
    panel: 'bg-tone-info-soft border-tone-info-border text-tone-info-fg',
    surface: 'surface-tone-info ring-1 ring-tone-info-border/70',
    tile: 'border-tone-info-border/55 bg-tone-info-soft/75 text-tone-info-fg hover:border-tone-info-border hover:bg-tone-info-soft',
  },
  success: {
    tone: 'success',
    pill: 'bg-tone-success-soft text-tone-success-fg',
    badge: 'bg-tone-success-soft text-tone-success-fg border-tone-success-border',
    dot: 'bg-tone-success-solid',
    iconBox: 'bg-tone-success-soft text-tone-success-fg border-tone-success-border',
    text: 'text-tone-success-fg',
    border: 'border-tone-success-border',
    softBg: 'bg-tone-success-soft',
    solidBg: 'bg-tone-success-solid',
    panel: 'bg-tone-success-soft border-tone-success-border text-tone-success-fg',
    surface: 'surface-tone-success ring-1 ring-tone-success-border/75',
    tile: 'border-tone-success-border/55 bg-tone-success-soft/75 text-tone-success-fg hover:border-tone-success-border hover:bg-tone-success-soft',
  },
  warning: {
    tone: 'warning',
    pill: 'bg-tone-warning-soft text-tone-warning-fg',
    badge: 'bg-tone-warning-soft text-tone-warning-fg border-tone-warning-border',
    dot: 'bg-tone-warning-solid',
    iconBox: 'bg-tone-warning-soft text-tone-warning-fg border-tone-warning-border',
    text: 'text-tone-warning-fg',
    border: 'border-tone-warning-border',
    softBg: 'bg-tone-warning-soft',
    solidBg: 'bg-tone-warning-solid',
    panel: 'bg-tone-warning-soft border-tone-warning-border text-tone-warning-fg',
    surface: 'surface-tone-warning ring-1 ring-tone-warning-border/80',
    tile: 'border-tone-warning-border/55 bg-tone-warning-soft/75 text-tone-warning-fg hover:border-tone-warning-border hover:bg-tone-warning-soft',
  },
  danger: {
    tone: 'danger',
    pill: 'bg-tone-danger-soft text-tone-danger-fg',
    badge: 'bg-tone-danger-soft text-tone-danger-fg border-tone-danger-border',
    dot: 'bg-tone-danger-solid',
    iconBox: 'bg-tone-danger-soft text-tone-danger-fg border-tone-danger-border',
    text: 'text-tone-danger-fg',
    border: 'border-tone-danger-border',
    softBg: 'bg-tone-danger-soft',
    solidBg: 'bg-tone-danger-solid',
    panel: 'bg-tone-danger-soft border-tone-danger-border text-tone-danger-fg',
    surface: 'surface-tone-danger ring-1 ring-tone-danger-border/80',
    tile: 'border-tone-danger-border/55 bg-tone-danger-soft/75 text-tone-danger-fg hover:border-tone-danger-border hover:bg-tone-danger-soft',
  },
}

export function getToneClasses(tone: Tone = 'neutral'): ToneStyleSet {
  return TONE_CLASSES[tone] ?? TONE_CLASSES.neutral
}
