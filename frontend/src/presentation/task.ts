import type { Tone } from '@/constants/tone'
import { t } from '@/lib/i18n'
import type { PresetItem } from '@/types/preset'
import type { CleanRuleKind, Recipe, SplitMode } from '@/types/recipe'
import type { TaskKind, TaskStatus } from '@/types/task'
import type { BookCleanDiffSample } from '@/types/workbench'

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

const SPLIT_MODE_KEYS: Record<SplitMode, string> = {
  none: 'steps.split.none',
  size: 'steps.split.size',
  smart: 'steps.split.smart',
  per_chapter: 'steps.split.perChapter',
  every_n: 'steps.split.everyN',
}

export function getSplitModeLabel(mode?: string): string {
  if (!mode) return '—'
  const key = SPLIT_MODE_KEYS[mode as SplitMode]
  return key ? t(key) : mode
}

const HEADING_LEVEL_KEYS: Record<string, string> = {
  '1': 'workbench.outline.levelPart',
  '2': 'workbench.outline.levelVolume',
  '3': 'workbench.outline.levelChapter',
  '4': 'workbench.outline.levelSection',
  part: 'workbench.outline.levelPart',
  volume: 'workbench.outline.levelVolume',
  chapter: 'workbench.outline.levelChapter',
  section: 'workbench.outline.levelSection',
}

export function getHeadingLevelLabel(level?: string | number): string {
  if (level === undefined || level === null || level === '') return '—'
  const key = HEADING_LEVEL_KEYS[String(level)]
  return key ? t(key) : String(level)
}

export type RuleDisplayRef = Pick<PresetItem, 'id' | 'name' | 'nameKey'>

export function getPresetDisplayName(item: RuleDisplayRef): string {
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
  'builtin:cn-number-title': 'rules.builtin.cnNumberTitle',
  'builtin:cn-short-chapter': 'rules.builtin.cnShortChapter',
  'builtin:en-chapter': 'rules.builtin.enChapter',
  'builtin:en-part': 'rules.builtin.enPart',
  'builtin:decorated': 'rules.builtin.decorated',
  'auto:derived': 'rules.builtin.autoDerived',
  'source:markdown': 'rules.builtin.markdownHeading',
  custom: 'rules.builtin.custom',
}

export function getRuleDisplayName(ruleId?: string, rules?: readonly RuleDisplayRef[]): string {
  if (!ruleId) return '—'
  const key = BUILTIN_RULE_KEYS[ruleId]
  if (key) return t(key)
  const matched = rules?.find((item) => item.id === ruleId)
  if (matched) return getPresetDisplayName(matched)
  return ruleId
}

const BUILTIN_CLEAN_KEYS: Record<string, string> = {
  'builtin:zero-width': 'clean.builtin.zeroWidth',
  'builtin:control-chars': 'clean.builtin.controlChars',
  'builtin:trailing-space': 'clean.builtin.trailingSpace',
  'builtin:blank-lines': 'clean.builtin.blankLines',
  'builtin:indent': 'clean.builtin.indent',
  'builtin:unwrap': 'clean.builtin.unwrap',
  'builtin:punct-width': 'clean.builtin.punctWidth',
  'builtin:fullwidth-ascii': 'clean.builtin.fullwidthAscii',
  'builtin:ad-lines': 'clean.builtin.adLines',
  'builtin:mojibake-scan': 'clean.builtin.mojibakeScan',
}

function getCleanUserRuleKindLabel(kind: CleanRuleKind): string {
  if (kind === 'delete-line') return t('steps.clean.userRuleKindDeleteLine')
  if (kind === 'delete-block') return t('steps.clean.userRuleKindDeleteBlock')
  return t('steps.clean.userRuleKindReplace')
}

export function getCleanRuleDisplayName(
  sample: Pick<BookCleanDiffSample, 'ruleId' | 'ruleKind' | 'rulePattern'>,
): string {
  const builtinKey = BUILTIN_CLEAN_KEYS[sample.ruleId]
  if (builtinKey) return t(builtinKey)
  if (sample.ruleKind) {
    const kindLabel = getCleanUserRuleKindLabel(sample.ruleKind)
    const snippet = sample.rulePattern?.trim()
    return snippet ? `${kindLabel} · ${snippet}` : kindLabel
  }
  return t('steps.clean.customRuleFallback')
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
