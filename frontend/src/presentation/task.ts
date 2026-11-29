import type { Tone } from '@/constants/tone'
import { t } from '@/lib/i18n'
import type { PresetItem } from '@/types/preset'
import type { Recipe } from '@/types/recipe'
import type { TaskKind, TaskStatus } from '@/types/task'
import type { Disposition } from '@/types/workbench'

export interface TaskStatusMeta {
  tone: Tone
  label: string
  pulse?: boolean
}

export function getTaskStatusMeta(status: TaskStatus): TaskStatusMeta {
  switch (status) {
    case 'running':
      return { tone: 'info', label: t('tasks.status.running'), pulse: true }
    case 'completed':
      return { tone: 'success', label: t('tasks.status.completed') }
    case 'failed':
      return { tone: 'danger', label: t('tasks.status.failed') }
    case 'cancelled':
      return { tone: 'neutral', label: t('tasks.status.cancelled') }
    default:
      return { tone: 'warning', label: t('tasks.status.queued') }
  }
}

export function getTaskKindLabel(kind: TaskKind): string {
  switch (kind) {
    case 'merge':
      return t('tasks.kind.merge')
    case 'batch':
      return t('tasks.kind.batch')
    default:
      return t('tasks.kind.single')
  }
}

export function getDispositionLabel(disposition: Disposition): string {
  switch (disposition) {
    case 'exclude':
      return t('workbench.disposition.exclude')
    case 'attach_previous':
      return t('workbench.disposition.attachPrevious')
    case 'attach_next':
      return t('workbench.disposition.attachNext')
    default:
      return t('workbench.disposition.include')
  }
}

export function getPresetDisplayName(item: Pick<PresetItem, 'id' | 'name' | 'nameKey'>): string {
  if (item.nameKey) return t(item.nameKey)
  return item.name?.trim() || item.id
}

const BUILTIN_RULE_KEYS: Record<string, string> = {
  'builtin:cn-chapter': 'rules.builtin.cnChapter',
  'builtin:cn-hui': 'rules.builtin.cnHui',
  'builtin:cn-volume': 'rules.builtin.cnVolume',
  'builtin:cn-part': 'rules.builtin.cnPart',
  'builtin:cn-section': 'rules.builtin.cnSection',
  'builtin:cn-episode': 'rules.builtin.cnEpisode',
  'builtin:special': 'rules.builtin.special',
  'builtin:number-title': 'rules.builtin.numberTitle',
  'builtin:en-chapter': 'rules.builtin.enChapter',
  'builtin:en-part': 'rules.builtin.enPart',
  'builtin:decorated': 'rules.builtin.decorated',
  'auto:derived': 'rules.builtin.autoDerived',
  'source:markdown': 'rules.builtin.markdownHeading',
  custom: 'rules.builtin.custom',
}

export function getRuleDisplayName(ruleId?: string): string {
  if (!ruleId) return '—'
  const key = BUILTIN_RULE_KEYS[ruleId]
  return key ? t(key) : ruleId
}

export interface RecipeStepTabItem {
  value: 'recognition' | 'clean' | 'filter' | 'split' | 'output'
  label: string
  testId?: string
  indicator: Tone | 'none'
  indicatorLabel: string
}

export type RecipeStepSource = {
  [K in keyof Recipe]?: Recipe[K] | null
}

export function buildRecipeStepTabs(
  recipe: RecipeStepSource,
  options: { cleanHits?: number; withTestIds?: boolean } = {},
): RecipeStepTabItem[] {
  const activeHint = t('steps.tabs.statusActive')
  const cleanHits = options.cleanHits ?? 0
  const hasCustomClean = (recipe.clean?.rules ?? []).some((rule) => !rule.ref && rule.enabled)
  const outputCustomized =
    recipe.output?.format === 'md' ||
    Boolean(recipe.output?.naming.template?.trim()) ||
    recipe.output?.location.mode === 'custom'

  const items: RecipeStepTabItem[] = [
    {
      value: 'recognition',
      label: t('steps.tabs.recognition'),
      indicator: recipe.recognition?.mode === 'manual' ? 'brand' : 'none',
      indicatorLabel: activeHint,
    },
    {
      value: 'clean',
      label: t('steps.tabs.clean'),
      indicator: cleanHits > 0 || hasCustomClean ? 'brand' : 'none',
      indicatorLabel:
        cleanHits > 0 ? t('steps.tabs.statusHits', { count: String(cleanHits) }) : activeHint,
    },
    {
      value: 'filter',
      label: t('steps.tabs.filter'),
      indicator: recipe.filter && recipe.filter.conditions.length > 0 ? 'brand' : 'none',
      indicatorLabel: activeHint,
    },
    {
      value: 'split',
      label: t('steps.tabs.split'),
      indicator: recipe.split?.mode && recipe.split.mode !== 'none' ? 'brand' : 'none',
      indicatorLabel: activeHint,
    },
    {
      value: 'output',
      label: t('steps.tabs.output'),
      indicator: outputCustomized ? 'brand' : 'none',
      indicatorLabel: activeHint,
    },
  ]

  if (options.withTestIds) {
    return items.map((item) => ({ ...item, testId: `step-tab-${item.value}` }))
  }
  return items
}
