import type * as cleanModels from '@bindings/librikit/libricore/clean/models'
import type * as mergeModels from '@bindings/librikit/libricore/merge/models'
import type * as libricoreModels from '@bindings/librikit/libricore/models'
import type * as pipelineModels from '@bindings/librikit/libricore/pipeline/models'
import type * as serviceModels from '@bindings/librikit/internal/service/models'
import type * as sessionModels from '@bindings/librikit/internal/session/models'
import type * as storageModels from '@bindings/librikit/internal/storage/models'
import type { FilePreviewResult, ScannedFile } from '@/types/merge'
import type { DocumentFormat } from '@/types/recipe'
import type {
  BuiltinCleanDef,
  CleanReport,
  Diagnostic,
  DiagnosticSeverity,
  Disposition,
  Dispositions,
  Encoding,
  EncodingMethod,
  ManualSplit,
  NodeEdit,
  NodeKind,
  Outline,
  OutlineNode,
  OutlineStyle,
  OutputPreviewResult,
  PlanPreview,
  ReadWindowResult,
  RecentFile,
  RuleScore,
  SessionSnapshot,
} from '@/types/workbench'
import { toHeadingLevel } from './recipeMapper'
import { normalizeParams, responseValue } from './response'

export {
  normalizeCleanRuleSpec,
  normalizeFilterSpec,
  normalizeRecipe,
  toNativeCleanSpec,
  toNativeDispositions,
  toNativeLevel,
  toNativeRange,
  toNativeRecipe,
  toNativeRecognitionSpec,
} from './recipeMapper'

const FORMATS: readonly DocumentFormat[] = ['txt', 'md']
const ENCODING_METHODS: readonly EncodingMethod[] = ['bom', 'utf8', 'detect', 'manual']
const NODE_KINDS: readonly NodeKind[] = ['front_matter', 'heading', 'special', 'full_text']
const DISPOSITIONS: readonly Disposition[] = [
  'include',
  'exclude',
  'attach_previous',
  'attach_next',
]
const OUTLINE_STYLES: readonly OutlineStyle[] = ['flat', 'volume_chapter', 'part_volume_chapter']
const SEVERITIES: readonly DiagnosticSeverity[] = ['info', 'warning', 'error']

export function normalizeEncoding(src?: Partial<libricoreModels.Encoding> | null): Encoding {
  return {
    charset: src?.charset || 'UTF-8',
    confidence: src?.confidence ?? 1,
    method: responseValue(ENCODING_METHODS, src?.method, 'utf8'),
    hasBom: src?.hasBom,
  }
}

export function normalizeDiagnostic(src: libricoreModels.Diagnostic): Diagnostic {
  return {
    code: src.code,
    severity: responseValue(SEVERITIES, src.severity, 'info'),
    nodeId: src.nodeId || undefined,
    line: src.line,
    params: normalizeParams(src.params),
  }
}

function normalizeRuleScore(src?: libricoreModels.RuleScore | null): RuleScore {
  return {
    ruleId: src?.ruleId ?? '',
    total: src?.total ?? 0,
    continuity: src?.continuity ?? 0,
    uniformity: src?.uniformity ?? 0,
    count: src?.count ?? 0,
    coherence: src?.coherence ?? 0,
    coverage: src?.coverage ?? 0,
  }
}

function normalizeNode(src: libricoreModels.Node): OutlineNode {
  return {
    id: src.id,
    kind: responseValue(NODE_KINDS, src.kind, 'heading'),
    title: {
      raw: src.title?.raw ?? '',
      display: src.title?.display ?? '',
      ordinal: src.title?.ordinal ?? null,
      ordinalEnd: src.title?.ordinalEnd ?? null,
      line: src.title?.line ?? -1,
    },
    level: toHeadingLevel(src.level, 3),
    range: {
      startLine: src.range?.startLine ?? 0,
      endLine: src.range?.endLine ?? 0,
      start: src.range?.start ?? 0,
      end: src.range?.end ?? 0,
    },
    runes: src.runes ?? 0,
    ruleId: src.ruleId || undefined,
    confidence: src.confidence ?? 0,
    disposition: responseValue(DISPOSITIONS, src.disposition, 'include'),
  }
}

function normalizeOutline(src?: libricoreModels.Outline | null): Outline {
  return {
    content: {
      startLine: src?.content?.startLine ?? 0,
      endLine: src?.content?.endLine ?? 0,
      start: src?.content?.start ?? 0,
      end: src?.content?.end ?? 0,
    },
    nodes: Array.isArray(src?.nodes) ? src.nodes.map(normalizeNode) : [],
    style: responseValue(OUTLINE_STYLES, src?.style, 'flat'),
    rule: {
      winner: normalizeRuleScore(src?.rule?.winner),
      runnerUp: src?.rule?.runnerUp ? normalizeRuleScore(src.rule.runnerUp) : null,
    },
    diagnostics: Array.isArray(src?.diagnostics) ? src.diagnostics.map(normalizeDiagnostic) : [],
  }
}

export function normalizeDispositions(
  src?: Record<string, libricoreModels.NodeEdit | undefined> | null,
): Dispositions {
  const out: Dispositions = {}
  if (!src) return out
  for (const [id, edit] of Object.entries(src)) {
    if (!edit) continue
    const next: NodeEdit = {}
    if (edit.disposition) {
      next.disposition = responseValue(DISPOSITIONS, edit.disposition, 'include')
    }
    if (edit.titleOverride !== undefined && edit.titleOverride !== null) {
      next.titleOverride = edit.titleOverride
    }
    if (edit.levelOverride !== undefined && edit.levelOverride !== null) {
      next.levelOverride = toHeadingLevel(edit.levelOverride, 3)
    }
    out[id] = next
  }
  return out
}

function normalizeCleanReport(src?: cleanModels.Report | null): CleanReport | null {
  if (!src) return null
  return {
    rules: Array.isArray(src.rules)
      ? src.rules.map((r) => ({
          ruleId: r.ruleId,
          hits: r.hits,
          linesDel: r.linesDel,
          firstLines: Array.isArray(r.firstLines) ? [...r.firstLines] : undefined,
          err: r.err || undefined,
        }))
      : [],
    changed: Boolean(src.changed),
    sampled: Boolean(src.sampled),
    samples: Array.isArray(src.samples)
      ? src.samples.map((s) => ({
          ruleId: s.ruleId,
          line: s.line,
          before: s.before,
          after: s.after,
        }))
      : [],
    diagnostics: Array.isArray(src.diagnostics) ? src.diagnostics.map(normalizeDiagnostic) : [],
  }
}

export function normalizeManualSplits(src?: libricoreModels.ManualSplit[] | null): ManualSplit[] {
  if (!Array.isArray(src)) return []
  return src.map((sp) => ({
    line: sp.line,
    title: sp.title || undefined,
    level: sp.level ? toHeadingLevel(sp.level, 3) : undefined,
  }))
}

function normalizePlanPreview(src?: pipelineModels.PlanPreview | null): PlanPreview | null {
  if (!src) return null
  return {
    outputRoot: src.outputRoot,
    subdir: src.subdir || undefined,
    outputDir: src.outputDir,
    files: Array.isArray(src.files)
      ? src.files.map((f) => ({
          index: f.index,
          fileName: f.fileName,
          estimatedLen: f.estimatedLen,
          chapters: f.chapters,
          firstTitle: f.firstTitle || undefined,
          lastTitle: f.lastTitle || undefined,
          nodeIds: Array.isArray(f.nodeIds) ? [...f.nodeIds] : undefined,
          subPartIndex: f.subPartIndex || undefined,
          subPartTotal: f.subPartTotal || undefined,
          isToc: Boolean(f.isToc),
        }))
      : [],
    totalBytes: src.totalBytes,
    matchedNodeIds: Array.isArray(src.matchedNodeIds) ? [...src.matchedNodeIds] : undefined,
  }
}

export function normalizeSnapshot(src: sessionModels.Snapshot): SessionSnapshot {
  return {
    id: src.id,
    revision: src.revision,
    isMerge: Boolean(src.isMerge),
    source: {
      path: src.source?.path || undefined,
      name: src.source?.name ?? '',
      format: responseValue(FORMATS, src.source?.format, 'txt'),
      size: src.source?.size ?? 0,
      encoding: normalizeEncoding(src.source?.encoding),
    },
    stats: {
      runes: src.stats?.runes ?? 0,
      lines: src.stats?.lines ?? 0,
      bytes: src.stats?.bytes ?? 0,
      chapters: src.stats?.chapters ?? 0,
    },
    outline: normalizeOutline(src.outline),
    diagnostics: Array.isArray(src.diagnostics) ? src.diagnostics.map(normalizeDiagnostic) : [],
    edits: normalizeDispositions(src.edits),
    manualSplits: normalizeManualSplits(src.manualSplits),
    droppedEdits: src.droppedEdits ?? 0,
    clean: normalizeCleanReport(src.clean),
    plan: normalizePlanPreview(src.plan),
    planError: src.planError || undefined,
  }
}

export function normalizeReadWindow(src: serviceModels.ReadWindowResult): ReadWindowResult {
  return {
    startLine: src.startLine ?? 0,
    endLine: src.endLine ?? -1,
    totalLines: src.totalLines ?? 0,
    text: src.text ?? '',
    hasPrev: Boolean(src.hasPrev),
    truncated: Boolean(src.truncated),
    nextLine: typeof src.nextLine === 'number' ? src.nextLine : -1,
  }
}

export function normalizeOutputPreview(
  src: serviceModels.OutputPreviewResult,
): OutputPreviewResult {
  return {
    fileIndex: src.fileIndex ?? 0,
    fileName: src.fileName ?? '',
    isToc: Boolean(src.isToc),
    format: responseValue(FORMATS, src.format, 'txt'),
    encoding: src.encoding || 'UTF-8',
    lineEnding: src.lineEnding || 'LF',
    text: src.text ?? '',
    truncated: Boolean(src.truncated),
    estimatedLen: src.estimatedLen ?? 0,
    chapters: src.chapters ?? 0,
    firstTitle: src.firstTitle || undefined,
    lastTitle: src.lastTitle || undefined,
  }
}

export function normalizeFilePreview(src: serviceModels.FilePreviewResult): FilePreviewResult {
  return {
    path: src.path ?? '',
    name: src.name ?? '',
    encoding: normalizeEncoding(src.encoding),
    totalLines: src.totalLines ?? 0,
    text: src.text ?? '',
    truncated: Boolean(src.truncated),
  }
}

export function normalizeRecentFile(src: storageModels.RecentFile): RecentFile {
  return {
    path: src.path,
    name: src.name,
    author: src.author || undefined,
    genre: src.genre || undefined,
    format: src.format || undefined,
    size: src.size ?? 0,
    openedAt: src.openedAt,
    summary: src.summary
      ? {
          encoding: src.summary.encoding || 'UTF-8',
          chapters: src.summary.chapters ?? 0,
          runes: src.summary.runes ?? 0,
          diagnosticsCount: src.summary.diagnosticsCount ?? 0,
          hasErrors: Boolean(src.summary.hasErrors),
        }
      : undefined,
  }
}

export function normalizeBuiltinCleanDef(src: cleanModels.BuiltinDef): BuiltinCleanDef {
  return {
    id: src.id,
    nameKey: src.nameKey,
    defaultEnabled: Boolean(src.defaultEnabled),
    detectOnly: Boolean(src.detectOnly),
    defaultParams: src.defaultParams ? { ...src.defaultParams } : undefined,
  }
}

export function normalizeScannedFile(src: mergeModels.ScannedFile): ScannedFile {
  return {
    path: src.path,
    name: src.name,
    format: responseValue(FORMATS, src.format, 'txt'),
    size: src.size,
    encoding: normalizeEncoding(src.encoding),
  }
}
