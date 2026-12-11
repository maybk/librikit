import type * as cleanModels from '@bindings/librikit/libricore/clean/models'
import type * as diffModels from '@bindings/librikit/libricore/diff/models'
import type * as pipelineModels from '@bindings/librikit/libricore/pipeline/models'
import * as libraryModels from '@bindings/librikit/internal/library/models'
import type * as serviceModels from '@bindings/librikit/internal/service/models'
import type * as sessionModels from '@bindings/librikit/internal/session/models'
import type { CleanRuleKind, DocumentFormat } from '@/types/recipe'
import type {
  BookReplaceRequest,
  BookReplaceResult,
  BookReplaceScope,
  BookSearchRequest,
  BookSearchResult,
} from '@/types/search'
import type {
  ApplyCleanResult,
  BookCleanReport,
  BookPlanResult,
  BookSessionSnapshot,
  BuiltinCleanDef,
  ChapterDiff,
  ChapterMutationResult,
  DiffHunk,
  DiffLine,
  DiffOp,
  OutputPreviewResult,
  PlanPreview,
  RevertChapterHunkResult,
} from '@/types/workbench'
import { normalizeRecipe } from './recipeMapper'
import { responseValue } from './response'
import {
  normalizeBookManifest,
  normalizeBookOutline,
  normalizeBookState,
  normalizeChapterEntry,
  normalizeDiagnostic,
} from './workbenchMapper'

const FORMATS: readonly DocumentFormat[] = ['txt', 'md']
const CLEAN_RULE_KINDS: readonly CleanRuleKind[] = ['replace', 'delete-line', 'delete-block']
const DIFF_OPS: readonly DiffOp[] = ['equal', 'delete', 'insert']

export function normalizePlanPreview(src?: pipelineModels.PlanPreview | null): PlanPreview | null {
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

export function normalizeBookCleanReport(src: libraryModels.BookCleanReport): BookCleanReport {
  return {
    rules: Array.isArray(src.rules)
      ? src.rules.map((r) => ({
          ruleId: r.ruleId,
          hits: r.hits,
          linesDel: r.linesDel,
          firstHits: Array.isArray(r.firstHits)
            ? r.firstHits.map((h) => ({ chapterId: h.chapterId, line: h.line }))
            : undefined,
          err: r.err || undefined,
        }))
      : [],
    changed: Boolean(src.changed),
    changedChapters: src.changedChapters ?? 0,
    samples: Array.isArray(src.samples)
      ? src.samples.map((s) => ({
          chapterId: s.chapterId,
          chapterTitle: s.chapterTitle,
          ruleId: s.ruleId,
          ruleKind: s.ruleKind ? responseValue(CLEAN_RULE_KINDS, s.ruleKind, 'replace') : undefined,
          rulePattern: s.rulePattern || undefined,
          line: s.line,
          before: s.before,
          after: s.after,
        }))
      : [],
    diagnostics: Array.isArray(src.diagnostics) ? src.diagnostics.map(normalizeDiagnostic) : [],
  }
}

export function normalizeBookPlanResult(src: sessionModels.PlanResult): BookPlanResult {
  return {
    bookId: src.bookId ?? '',
    bookRevision: src.bookRevision ?? 0,
    plan: normalizePlanPreview(src.plan),
    planError: src.planError || undefined,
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

export function normalizeBuiltinCleanDef(src: cleanModels.BuiltinDef): BuiltinCleanDef {
  return {
    id: src.id,
    nameKey: src.nameKey,
    defaultEnabled: Boolean(src.defaultEnabled),
    detectOnly: Boolean(src.detectOnly),
    defaultParams: src.defaultParams ? { ...src.defaultParams } : undefined,
  }
}

export function normalizeBookSessionSnapshot(
  src: serviceModels.BookSessionSnapshot,
): BookSessionSnapshot {
  const pos = src.readingPosition
  const readingPosition =
    pos && typeof pos.chapterId === 'string' && pos.chapterId
      ? {
          chapterId: pos.chapterId,
          line: typeof pos.line === 'number' && pos.line >= 0 ? Math.trunc(pos.line) : 0,
          updatedAt: pos.updatedAt ?? '',
        }
      : null
  return {
    book: normalizeBookManifest(src.book),
    outline: normalizeBookOutline(src.outline),
    recipe: normalizeRecipe(src.recipe),
    readingPosition,
    plan: normalizePlanPreview(src.plan),
    planError: src.planError || undefined,
  }
}

export function normalizeApplyCleanResult(src: serviceModels.ApplyCleanResult): ApplyCleanResult {
  return {
    state: normalizeBookState(src.state),
    report: normalizeBookCleanReport(src.report),
  }
}

function normalizeDiffLine(src: diffModels.Line): DiffLine {
  return {
    op: responseValue(DIFF_OPS, src.op, 'equal'),
    oldLine: src.oldLine ?? -1,
    newLine: src.newLine ?? -1,
    text: src.text ?? '',
    spans: Array.isArray(src.spans)
      ? src.spans.map((s) => ({
          op: responseValue(DIFF_OPS, s.op, 'equal'),
          text: s.text ?? '',
        }))
      : undefined,
  }
}

function normalizeDiffHunk(src: diffModels.Hunk): DiffHunk {
  return {
    index: src.index ?? 0,
    oldStart: src.oldStart ?? 0,
    oldLines: src.oldLines ?? 0,
    newStart: src.newStart ?? 0,
    newLines: src.newLines ?? 0,
    lines: Array.isArray(src.lines) ? src.lines.map(normalizeDiffLine) : [],
  }
}

export function normalizeChapterDiff(src: libraryModels.ChapterDiff): ChapterDiff {
  return {
    bookId: src.bookId ?? '',
    bookRevision: src.bookRevision ?? 0,
    chapterId: src.chapterId ?? '',
    canRevert: Boolean(src.canRevert),
    titleChanged: Boolean(src.titleChanged),
    originalTitle: src.originalTitle || undefined,
    currentTitle: src.currentTitle || undefined,
    bodyChanged: Boolean(src.bodyChanged),
    addedLines: src.addedLines ?? 0,
    deletedLines: src.deletedLines ?? 0,
    truncated: Boolean(src.truncated),
    hunks: Array.isArray(src.hunks) ? src.hunks.map(normalizeDiffHunk) : [],
  }
}

export function normalizeChapterMutationResult(
  src: libraryModels.ChapterMutationResult,
): ChapterMutationResult {
  return {
    book: normalizeBookManifest(src.book),
    chapter: normalizeChapterEntry(src.chapter),
  }
}

export function normalizeRevertChapterHunkResult(
  src: serviceModels.RevertChapterHunkResult,
): RevertChapterHunkResult {
  return {
    book: normalizeBookManifest(src.book),
    chapter: normalizeChapterEntry(src.chapter),
    diff: normalizeChapterDiff(src.diff),
  }
}

export function toNativeBookSearchRequest(req: BookSearchRequest): libraryModels.BookSearchRequest {
  return {
    query: req.query,
    matchCase: req.matchCase || undefined,
    regex: req.regex || undefined,
    chapterId: req.chapterId || undefined,
    maxMatches: req.maxMatches || undefined,
  }
}

const NATIVE_REPLACE_SCOPE: Record<BookReplaceScope, libraryModels.BookReplaceScope> = {
  all: libraryModels.BookReplaceScope.ReplaceScopeAll,
  chapter: libraryModels.BookReplaceScope.ReplaceScopeChapter,
  match: libraryModels.BookReplaceScope.ReplaceScopeMatch,
}

export function toNativeBookReplaceRequest(
  req: BookReplaceRequest,
): libraryModels.BookReplaceRequest {
  return {
    scope: NATIVE_REPLACE_SCOPE[req.scope],
    query: req.query,
    replacement: req.replacement,
    matchCase: req.matchCase || undefined,
    regex: req.regex || undefined,
    chapterId: req.chapterId || undefined,
    line: req.line !== undefined ? req.line : undefined,
    inTitle: req.inTitle || undefined,
    matchCol: req.matchCol !== undefined ? req.matchCol : undefined,
    expectedRevision: req.expectedRevision || undefined,
  }
}

export function normalizeBookReplaceResult(
  src: libraryModels.BookReplaceResult,
): BookReplaceResult {
  return {
    state: normalizeBookState(src.state),
    replacedMatches: src.replacedMatches ?? 0,
    replacedChapters: src.replacedChapters ?? 0,
    replacedTitles: src.replacedTitles ?? 0,
    skippedEmptyTitles: src.skippedEmptyTitles ?? 0,
    changedChapterIds: Array.isArray(src.changedChapterIds)
      ? src.changedChapterIds.filter((id): id is string => typeof id === 'string' && id.length > 0)
      : [],
  }
}

export function normalizeBookSearchResult(src: libraryModels.BookSearchResult): BookSearchResult {
  return {
    bookId: src.bookId ?? '',
    bookRevision: src.bookRevision ?? 0,
    query: src.query ?? '',
    totalMatches: src.totalMatches ?? 0,
    returnedMatches: src.returnedMatches ?? 0,
    matchedChapters: src.matchedChapters ?? 0,
    truncated: Boolean(src.truncated),
    groups: Array.isArray(src.groups)
      ? src.groups.map((g) => ({
          chapterId: g.chapterId ?? '',
          chapterTitle: g.chapterTitle ?? '',
          chapterIndex: g.chapterIndex ?? 0,
          totalInBook: g.totalInBook ?? 0,
          matches: Array.isArray(g.matches)
            ? g.matches.map((m) => ({
                chapterId: m.chapterId ?? '',
                line: m.line ?? 0,
                inTitle: Boolean(m.inTitle),
                before: m.before ?? '',
                match: m.match ?? '',
                after: m.after ?? '',
                matchCol: m.matchCol ?? 0,
                start: m.start ?? 0,
                end: m.end ?? 0,
              }))
            : [],
        }))
      : [],
  }
}
