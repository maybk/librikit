import type * as presetModels from '@bindings/librikit/internal/preset/models'
import type * as taskModels from '@bindings/librikit/internal/task/models'
import type { MergeHeadingMode } from '@/types/merge'
import type {
  ImportEntryStatus,
  ImportPreviewEntry,
  ImportResult,
  ImportSourceKind,
  PresetItem,
  PresetKind,
  PresetRuleLevel,
  RuleMatchHit,
} from '@/types/preset'
import type { RuleSyntax } from '@/types/recipe'
import type { TaskKind, TaskProgressEvent, TaskRecord, TaskStatus, TaskSummary } from '@/types/task'
import { responseValue } from './response'
import {
  normalizeCleanRuleSpec,
  normalizeFilterSpec,
  normalizeRecipe,
  toNativeCleanSpec,
  toNativeOutputSpec,
  toNativeRecognitionSpec,
  toNativeSplitSpec,
} from './recipeMapper'

const TASK_KINDS: readonly TaskKind[] = ['single', 'merge', 'batch']
const TASK_STATUSES: readonly TaskStatus[] = [
  'queued',
  'running',
  'completed',
  'failed',
  'cancelled',
]
const MERGE_HEADINGS: readonly MergeHeadingMode[] = ['none', 'volume', 'chapter']
const PRESET_KINDS: readonly PresetKind[] = ['rule', 'cleanset', 'naming', 'recipe']
const PRESET_LEVELS: readonly PresetRuleLevel[] = [
  'part',
  'volume',
  'chapter',
  'section',
  'special',
]
const RULE_SYNTAXES: readonly RuleSyntax[] = ['template', 'regex']
const IMPORT_STATUSES: readonly ImportEntryStatus[] = ['new', 'conflict', 'invalid']
const IMPORT_SOURCES: readonly ImportSourceKind[] = ['librikit', 'legado']

export function normalizeTaskSummary(src: taskModels.Summary): TaskSummary {
  return {
    id: src.id,
    batchId: src.batchId || undefined,
    bookId: src.bookId || undefined,
    kind: responseValue(TASK_KINDS, src.kind, 'single'),
    name: src.name,
    status: responseValue(TASK_STATUSES, src.status, 'queued'),
    stage: src.stage || undefined,
    progress: src.progress ?? 0,
    revision: src.revision ?? 0,
    attempt: src.attempt ?? 0,
    persistenceWarning: src.persistenceWarning || undefined,
    needsReview: Boolean(src.needsReview),
    outputFormat: src.outputFormat || undefined,
    splitMode: src.splitMode || undefined,
    outputDir: src.outputDir || undefined,
    fileCount: src.fileCount ?? 0,
    totalSize: src.totalSize ?? 0,
    errorCode: src.errorCode || undefined,
    errorDetail: src.errorDetail || undefined,
    createdAt: src.createdAt,
    updatedAt: src.updatedAt,
    finishedAt: src.finishedAt || undefined,
  }
}

export function normalizeTaskRecord(src: taskModels.Record): TaskRecord {
  const recipe = normalizeRecipe(src.recipe)
  const files = Array.isArray(src.files)
    ? src.files.map((f) => ({
        path: f.path,
        fileName: f.fileName,
        size: f.size,
        segmentIndex: f.segmentIndex,
      }))
    : undefined
  const summary = normalizeTaskSummary(src)
  return {
    ...summary,
    outputFormat: summary.outputFormat || recipe.output.format,
    splitMode: summary.splitMode || recipe.split.mode,
    fileCount: summary.fileCount || files?.length || 0,
    sourcePath: src.sourcePath || undefined,
    encoding: src.encoding || undefined,
    mergeInputs: Array.isArray(src.mergeInputs)
      ? src.mergeInputs.map((i) => ({
          path: i.path,
          encoding: i.encoding || undefined,
          title: i.title || undefined,
        }))
      : undefined,
    mergeOpts: src.mergeOpts
      ? {
          name: src.mergeOpts.name,
          headingMode: responseValue(MERGE_HEADINGS, src.mergeOpts.headingMode, 'none'),
          blankLinesBetween: src.mergeOpts.blankLinesBetween ?? 2,
        }
      : undefined,
    recipe,
    files,
  }
}

export function normalizeTaskProgress(src: Partial<taskModels.ProgressEvent>): TaskProgressEvent {
  return {
    taskId: src.taskId ?? '',
    attempt: src.attempt ?? 0,
    revision: src.revision ?? 0,
    stage: src.stage ?? '',
    progress: src.progress ?? 0,
  }
}

export function normalizePresetItem(src: presetModels.Item): PresetItem {
  const rec =
    src.kind === 'recipe'
      ? normalizeRecipe({
          version: 1,
          recognition: src.recognition ?? undefined,
          clean: src.clean ?? undefined,
          filter: src.filter ?? undefined,
          split: src.split ?? undefined,
          output: src.output ?? undefined,
        } as Parameters<typeof normalizeRecipe>[0])
      : null

  return {
    schema: src.schema || 'librikit/preset',
    version: src.version || 1,
    kind: responseValue(PRESET_KINDS, src.kind, 'rule'),
    id: src.id,
    name: src.name || undefined,
    nameKey: src.nameKey || undefined,
    builtin: Boolean(src.builtin),
    enabled: Boolean(src.enabled),
    order: src.order ?? 0,
    createdAt: src.createdAt || undefined,
    updatedAt: src.updatedAt || undefined,
    level: src.level ? responseValue(PRESET_LEVELS, src.level, 'chapter') : undefined,
    syntax: src.syntax ? responseValue(RULE_SYNTAXES, src.syntax, 'regex') : undefined,
    pattern: src.pattern || undefined,
    example: src.example || undefined,
    maxTitleRunes: src.maxTitleRunes || undefined,
    ignoreCase: src.ignoreCase,
    rules: Array.isArray(src.rules) ? src.rules.map(normalizeCleanRuleSpec) : undefined,
    template: src.template || undefined,
    recognition: rec ? rec.recognition : undefined,
    clean: rec ? rec.clean : undefined,
    filter: src.filter ? normalizeFilterSpec(src.filter) : undefined,
    split: rec ? rec.split : undefined,
    output: rec ? rec.output : undefined,
    brokenRefs: Array.isArray(src.brokenRefs) ? [...src.brokenRefs] : undefined,
  }
}

export function toNativePresetItem(item: PresetItem): presetModels.Item {
  return {
    schema: item.schema,
    version: item.version,
    kind: item.kind,
    id: item.id,
    name: item.name,
    nameKey: item.nameKey,
    builtin: item.builtin,
    enabled: item.enabled,
    order: item.order,
    createdAt: item.createdAt,
    updatedAt: item.updatedAt,
    level: item.level,
    syntax: item.syntax,
    pattern: item.pattern,
    example: item.example,
    maxTitleRunes: item.maxTitleRunes,
    ignoreCase: item.ignoreCase,
    rules: item.rules
      ? item.rules.map((r) => ({ ...r, params: r.params ? { ...r.params } : null }))
      : null,
    template: item.template,
    recognition: item.recognition ? toNativeRecognitionSpec(item.recognition) : null,
    clean: item.clean ? toNativeCleanSpec(item.clean) : null,
    filter: item.filter
      ? {
          operator: item.filter.operator,
          conditions: item.filter.conditions.map((c) => ({ ...c })),
        }
      : null,
    split: item.split ? toNativeSplitSpec(item.split) : null,
    output: item.output ? toNativeOutputSpec(item.output) : null,
    brokenRefs: item.brokenRefs ? [...item.brokenRefs] : null,
  }
}

export function normalizeRuleMatchHit(src: presetModels.RuleMatchHit): RuleMatchHit {
  return {
    line: src.line,
    raw: src.raw,
    display: src.display,
    ordinal: src.ordinal ?? null,
  }
}

export function normalizeImportPreviewEntry(
  src: presetModels.ImportPreviewEntry,
): ImportPreviewEntry {
  return {
    item: normalizePresetItem(src.item),
    status: responseValue(IMPORT_STATUSES, src.status, 'new'),
    sourceKind: responseValue(IMPORT_SOURCES, src.sourceKind, 'librikit'),
    warning: src.warning || undefined,
  }
}

export function normalizeImportResult(src: presetModels.ImportResult): ImportResult {
  return {
    imported: Array.isArray(src.imported) ? src.imported.map(normalizePresetItem) : [],
    skipped: src.skipped ?? 0,
  }
}
