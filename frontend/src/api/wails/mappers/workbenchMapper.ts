import type * as libricoreModels from '@bindings/librikit/libricore/models'
import type * as libraryModels from '@bindings/librikit/internal/library/models'
import type * as serviceModels from '@bindings/librikit/internal/service/models'
import type {
  DocumentFormat,
  MarkdownHeadingMode,
  RecognitionMode,
  RuleSyntax,
} from '@/types/recipe'
import type {
  BookManifest,
  BookOutline,
  BookState,
  BookSummary,
  ChapterEditContent,
  ChapterEntry,
  ChapterWindow,
  Diagnostic,
  DiagnosticAction,
  DiagnosticCandidate,
  DiagnosticScope,
  DiagnosticSeverity,
  Encoding,
  EncodingMethod,
  ImportPathsResult,
  MergeChaptersResult,
  NodeKind,
  OutlineStyle,
  ReRecognizeImpact,
  RuleScore,
  SplitChapterResult,
  TrashedChapter,
} from '@/types/workbench'
import { toHeadingLevel } from './recipeMapper'
import { normalizeParams, responseValue } from './response'

export {
  normalizeCleanRuleSpec,
  normalizeFilterSpec,
  normalizeRecipe,
  toNativeCleanSpec,
  toNativeLevel,
  toNativeRecipe,
  toNativeRecognitionSpec,
} from './recipeMapper'

const FORMATS: readonly DocumentFormat[] = ['txt', 'md']
const ENCODING_METHODS: readonly EncodingMethod[] = ['bom', 'utf8', 'detect', 'manual']
const NODE_KINDS: readonly NodeKind[] = ['front_matter', 'heading', 'special', 'full_text']
const OUTLINE_STYLES: readonly OutlineStyle[] = ['flat', 'volume_chapter', 'part_volume_chapter']
const SEVERITIES: readonly DiagnosticSeverity[] = ['info', 'warning', 'error']
const DIAG_SCOPES: readonly DiagnosticScope[] = ['book', 'chapter']
const RECOGNITION_MODES: readonly RecognitionMode[] = ['auto', 'manual']
const RULE_SYNTAXES: readonly RuleSyntax[] = ['template', 'regex']
const MD_HEADING_MODES: readonly MarkdownHeadingMode[] = ['use_source', 'redetect']

export function normalizeEncoding(src?: Partial<libricoreModels.Encoding> | null): Encoding {
  return {
    charset: src?.charset || 'UTF-8',
    confidence: src?.confidence ?? 1,
    method: responseValue(ENCODING_METHODS, src?.method, 'utf8'),
    hasBom: src?.hasBom,
  }
}

function normalizeCandidates(
  src?: (libricoreModels.DiagnosticCandidate | null)[] | null,
): DiagnosticCandidate[] | undefined {
  if (!Array.isArray(src) || src.length === 0) return undefined
  const out: DiagnosticCandidate[] = []
  for (const item of src) {
    if (!item || typeof item.line !== 'number' || !item.text) continue
    out.push({
      line: item.line,
      text: item.text,
      ruleId: item.ruleId || undefined,
      ordinal: item.ordinal ?? null,
    })
  }
  return out.length > 0 ? out : undefined
}

function normalizeActions(
  src?: (libricoreModels.DiagnosticAction | null)[] | null,
): DiagnosticAction[] | undefined {
  if (!Array.isArray(src) || src.length === 0) return undefined
  const out: DiagnosticAction[] = []
  for (const item of src) {
    if (!item || !item.kind) continue
    const chapterIds = Array.isArray(item.chapterIds)
      ? item.chapterIds.filter((id): id is string => typeof id === 'string' && id.length > 0)
      : []
    out.push({
      kind: item.kind,
      line: typeof item.line === 'number' ? item.line : undefined,
      title: item.title || undefined,
      level:
        typeof item.level === 'number' && item.level > 0
          ? toHeadingLevel(item.level, 3)
          : undefined,
      ruleId: item.ruleId || undefined,
      chapterIds: chapterIds.length > 0 ? chapterIds : undefined,
    })
  }
  return out.length > 0 ? out : undefined
}

export function normalizeDiagnostic(src: libricoreModels.Diagnostic): Diagnostic {
  const scope = src.scope ? responseValue(DIAG_SCOPES, src.scope, 'chapter') : undefined
  return {
    code: src.code,
    severity: responseValue(SEVERITIES, src.severity, 'info'),
    scope,
    source: src.source || undefined,
    nodeId: src.nodeId || undefined,
    line: src.line,
    params: normalizeParams(src.params),
    candidates: normalizeCandidates(src.candidates),
    actions: normalizeActions(src.actions),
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

export function normalizeChapterEntry(src: libraryModels.ChapterEntry): ChapterEntry {
  return {
    id: src.id,
    kind: responseValue(NODE_KINDS, src.kind, 'heading'),
    title: src.title ?? '',
    rawTitle: src.rawTitle || undefined,
    originalDisplay: src.originalDisplay || undefined,
    ordinal: src.ordinal ?? null,
    ordinalEnd: src.ordinalEnd ?? null,
    level: toHeadingLevel(src.level, 3),
    hasTitleLine: Boolean(src.hasTitleLine),
    runes: src.runes ?? 0,
    lines: src.lines ?? 0,
    bytes: src.bytes ?? 0,
    contentSha256: src.contentSha256 ?? '',
    originalSha256: src.originalSha256 || undefined,
    ruleId: src.ruleId || undefined,
    confidence: src.confidence ?? 0,
    edited: Boolean(src.edited),
    cleaned: Boolean(src.cleaned),
    updatedAt: src.updatedAt ?? '',
  }
}

function normalizeTrashedChapter(src: libraryModels.TrashedChapter): TrashedChapter {
  return {
    ...normalizeChapterEntry(src),
    deletedAt: src.deletedAt ?? '',
    originalIndex: src.originalIndex ?? 0,
  }
}

export function normalizeBookOutline(src?: libraryModels.BookOutline | null): BookOutline {
  return {
    schemaVersion: src?.schemaVersion ?? 1,
    chapters: Array.isArray(src?.chapters) ? src.chapters.map(normalizeChapterEntry) : [],
    trash: Array.isArray(src?.trash) ? src.trash.map(normalizeTrashedChapter) : [],
  }
}

export function normalizeBookManifest(src: libraryModels.BookManifest): BookManifest {
  return {
    schemaVersion: src.schemaVersion ?? 1,
    id: src.id,
    revision: src.revision ?? 0,
    sourceRevision: src.sourceRevision ?? 1,
    name: src.name ?? '',
    author: src.author || undefined,
    genre: src.genre || undefined,
    source: {
      originPath: src.source?.originPath || undefined,
      originDir: src.source?.originDir || undefined,
      fileName: src.source?.fileName ?? '',
      format: responseValue(FORMATS, src.source?.format, 'txt'),
      isMerged: Boolean(src.source?.isMerged),
      encoding: normalizeEncoding(src.source?.encoding),
      originalSize: src.source?.originalSize ?? 0,
      originalSha256: src.source?.originalSha256 ?? '',
    },
    recognition: {
      mode: responseValue(RECOGNITION_MODES, src.recognition?.mode, 'auto'),
      rules: Array.isArray(src.recognition?.rules) ? [...src.recognition.rules] : undefined,
      custom: src.recognition?.custom
        ? {
            syntax: responseValue(RULE_SYNTAXES, src.recognition.custom.syntax, 'template'),
            pattern: src.recognition.custom.pattern,
            level: src.recognition.custom.level
              ? toHeadingLevel(src.recognition.custom.level, 3)
              : undefined,
            maxTitleRunes: src.recognition.custom.maxTitleRunes,
          }
        : null,
      markdownHeadings: responseValue(
        MD_HEADING_MODES,
        src.recognition?.markdownHeadings,
        'use_source',
      ),
    },
    ruleSummary: {
      winner: normalizeRuleScore(src.ruleSummary?.winner),
      runnerUp: src.ruleSummary?.runnerUp ? normalizeRuleScore(src.ruleSummary.runnerUp) : null,
    },
    outlineStyle: responseValue(OUTLINE_STYLES, src.outlineStyle, 'flat'),
    diagnostics: Array.isArray(src.diagnostics) ? src.diagnostics.map(normalizeDiagnostic) : [],
    stats: {
      chapters: src.stats?.chapters ?? 0,
      trashedChapters: src.stats?.trashedChapters ?? 0,
      runes: src.stats?.runes ?? 0,
      bytes: src.stats?.bytes ?? 0,
      editedChapters: src.stats?.editedChapters ?? 0,
      cleanAppliedCount: src.stats?.cleanAppliedCount ?? 0,
      structureModified: Boolean(src.stats?.structureModified),
    },
    createdAt: src.createdAt ?? '',
    updatedAt: src.updatedAt ?? '',
    lastOpenedAt: src.lastOpenedAt ?? '',
  }
}

export function normalizeBookSummary(src: libraryModels.BookSummary): BookSummary {
  return {
    id: src.id,
    revision: src.revision ?? 0,
    name: src.name ?? '',
    author: src.author || undefined,
    genre: src.genre || undefined,
    format: responseValue(FORMATS, src.format, 'txt'),
    isMerged: Boolean(src.isMerged),
    encoding: src.encoding || 'UTF-8',
    chapters: src.chapters ?? 0,
    trashedChapters: src.trashedChapters ?? 0,
    runes: src.runes ?? 0,
    bytes: src.bytes ?? 0,
    editedChapters: src.editedChapters ?? 0,
    diagnosticsCount: src.diagnosticsCount ?? 0,
    hasErrors: Boolean(src.hasErrors),
    originPath: src.originPath || undefined,
    createdAt: src.createdAt ?? '',
    updatedAt: src.updatedAt ?? '',
    lastOpenedAt: src.lastOpenedAt ?? '',
  }
}

export function normalizeBookState(src: libraryModels.BookState): BookState {
  return {
    book: normalizeBookManifest(src.book),
    outline: normalizeBookOutline(src.outline),
  }
}

export function normalizeChapterWindow(src: libraryModels.ChapterWindow): ChapterWindow {
  return {
    chapterId: src.chapterId ?? '',
    startLine: src.startLine ?? 0,
    endLine: src.endLine ?? -1,
    totalLines: src.totalLines ?? 0,
    lines: Array.isArray(src.lines) ? [...src.lines] : [],
    hasPrev: Boolean(src.hasPrev),
    truncated: Boolean(src.truncated),
    nextLine: typeof src.nextLine === 'number' ? src.nextLine : 0,
  }
}

export function normalizeChapterEditContent(
  src: libraryModels.ChapterEditContent,
): ChapterEditContent {
  return {
    chapter: normalizeChapterEntry(src.chapter),
    text: src.text ?? '',
    bookRevision: src.bookRevision ?? 0,
  }
}

export function normalizeReRecognizeImpact(
  src: libraryModels.ReRecognizeImpact,
): ReRecognizeImpact {
  return {
    editedChapters: src.editedChapters ?? 0,
    trashedChapters: src.trashedChapters ?? 0,
    cleanAppliedCount: src.cleanAppliedCount ?? 0,
    runningTasks: src.runningTasks ?? 0,
  }
}

export function normalizeImportPathsResult(
  src: libraryModels.ImportPathsResult,
): ImportPathsResult {
  return {
    imported: Array.isArray(src.imported) ? src.imported.map(normalizeBookSummary) : [],
    failed: Array.isArray(src.failed)
      ? src.failed.map((f) => ({ path: f.path, error: f.error }))
      : [],
  }
}

export function normalizeSplitChapterResult(
  src: serviceModels.SplitChapterResult,
): SplitChapterResult {
  return {
    state: normalizeBookState(src.state),
    newChapterId: src.newChapterId ?? '',
  }
}

export function normalizeMergeChaptersResult(
  src: serviceModels.MergeChaptersResult,
): MergeChaptersResult {
  return {
    state: normalizeBookState(src.state),
    hostChapterId: src.hostChapterId ?? '',
  }
}
