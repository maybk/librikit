import * as libricoreModels from '@bindings/librikit/libricore/models'
import { createDefaultRecipe } from '@/domain/workbench'
import type {
  CleanRuleKind,
  CleanRuleSpec,
  CleanSpec,
  DocumentFormat,
  FilterMatch,
  FilterOperator,
  FilterScope,
  FilterSpec,
  HeadingLevel,
  LineEnding,
  MarkdownAnchorMode,
  MarkdownHeadingMode,
  Recipe,
  RecognitionMode,
  RecognitionSpec,
  RuleSyntax,
  SplitMode,
  TxtHeadingStyle,
} from '@/types/recipe'
import type { ConflictPolicy, DefaultOutputMode } from '@/types/settings'
import type { Disposition, Range } from '@/types/workbench'
import { responseValue } from './response'

const FORMATS: readonly DocumentFormat[] = ['txt', 'md']
const RECOGNITION_MODES: readonly RecognitionMode[] = ['auto', 'manual']
const RULE_SYNTAXES: readonly RuleSyntax[] = ['template', 'regex']
const MD_HEADING_MODES: readonly MarkdownHeadingMode[] = ['use_source', 'redetect']
const CLEAN_RULE_KINDS: readonly CleanRuleKind[] = ['replace', 'delete-line', 'delete-block']
const FILTER_OPS: readonly FilterOperator[] = ['AND', 'OR']
const FILTER_MATCHES: readonly FilterMatch[] = ['contains', 'not_contains']
const FILTER_SCOPES: readonly FilterScope[] = ['title', 'body', 'all']
const SPLIT_MODES: readonly SplitMode[] = ['none', 'size', 'smart', 'per_chapter', 'every_n']
const LINE_ENDINGS: readonly LineEnding[] = ['LF', 'CRLF', 'system']
const TXT_STYLES: readonly TxtHeadingStyle[] = ['keep', 'display', 'numbered']
const MD_ANCHORS: readonly MarkdownAnchorMode[] = ['auto', 'explicit']
const OUTPUT_MODES: readonly DefaultOutputMode[] = ['beside', 'custom']
const CONFLICTS: readonly ConflictPolicy[] = ['rename', 'overwrite']

export function toHeadingLevel(value: unknown, fallback: HeadingLevel = 3): HeadingLevel {
  if (value === 1 || value === 2 || value === 3 || value === 4) return value
  return fallback
}

export function normalizeCleanRuleSpec(src: libricoreModels.CleanRuleSpec): CleanRuleSpec {
  return {
    id: src.id || undefined,
    ref: src.ref || undefined,
    kind: src.kind ? responseValue(CLEAN_RULE_KINDS, src.kind, 'replace') : undefined,
    enabled: Boolean(src.enabled),
    pattern: src.pattern || undefined,
    replacement: src.replacement,
    start: src.start || undefined,
    end: src.end || undefined,
    untilHeading: src.untilHeading,
    regex: src.regex,
    caseSensitive: src.caseSensitive,
    params: src.params ? { ...src.params } : undefined,
  }
}

export function normalizeFilterSpec(src?: libricoreModels.FilterSpec | null): FilterSpec | null {
  if (!src) return null
  return {
    operator: responseValue(FILTER_OPS, src.operator, 'AND'),
    conditions: Array.isArray(src.conditions)
      ? src.conditions.map((c) => ({
          match: responseValue(FILTER_MATCHES, c.match, 'contains'),
          scope: responseValue(FILTER_SCOPES, c.scope, 'title'),
          keyword: c.keyword,
          regex: c.regex,
          caseSensitive: c.caseSensitive,
          wholeWord: c.wholeWord,
        }))
      : [],
  }
}

export function normalizeRecipe(src?: libricoreModels.Recipe | null): Recipe {
  const def = createDefaultRecipe()
  if (!src) return def
  return {
    version: src.version || def.version,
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
      markdownHeadings: src.recognition?.markdownHeadings
        ? responseValue(MD_HEADING_MODES, src.recognition.markdownHeadings, 'use_source')
        : 'use_source',
    },
    clean: {
      set: src.clean?.set || undefined,
      rules: Array.isArray(src.clean?.rules)
        ? src.clean.rules.map(normalizeCleanRuleSpec)
        : undefined,
    },
    filter: normalizeFilterSpec(src.filter),
    split: {
      mode: responseValue(SPLIT_MODES, src.split?.mode, 'none'),
      maxBytes: src.split?.maxBytes ?? def.split.maxBytes,
      level: src.split?.level ? toHeadingLevel(src.split.level, 3) : def.split.level,
      n: src.split?.n ?? def.split.n,
      groupByVolume: Boolean(src.split?.groupByVolume),
    },
    output: {
      format: responseValue(FORMATS, src.output?.format, 'txt'),
      encoding: src.output?.encoding || def.output.encoding,
      lineEnding: responseValue(LINE_ENDINGS, src.output?.lineEnding, 'system'),
      txt: src.output?.txt
        ? {
            headingStyle: src.output.txt.headingStyle
              ? responseValue(TXT_STYLES, src.output.txt.headingStyle, 'keep')
              : 'keep',
            chapterBlankLines: src.output.txt.chapterBlankLines ?? 1,
          }
        : def.output.txt,
      markdown: src.output?.markdown
        ? {
            inlineToc: Boolean(src.output.markdown.inlineToc),
            separateToc: Boolean(src.output.markdown.separateToc),
            anchors: src.output.markdown.anchors
              ? responseValue(MD_ANCHORS, src.output.markdown.anchors, 'auto')
              : 'auto',
            paragraphSpacing: src.output.markdown.paragraphSpacing ?? 1,
            stripIndent: src.output.markdown.stripIndent ?? true,
            escapeSyntax: src.output.markdown.escapeSyntax ?? true,
            bookTitle: Boolean(src.output.markdown.bookTitle),
          }
        : def.output.markdown,
      naming: {
        presetId: src.output?.naming?.presetId || undefined,
        template: src.output?.naming?.template ?? '',
      },
      location: {
        mode: responseValue(OUTPUT_MODES, src.output?.location?.mode, 'beside'),
        path: src.output?.location?.path ?? '',
        createSubdir: src.output?.location?.createSubdir ?? true,
      },
      conflict: responseValue(CONFLICTS, src.output?.conflict, 'rename'),
    },
  }
}

const NATIVE_FORMAT: Record<DocumentFormat, libricoreModels.Format> = {
  txt: libricoreModels.Format.FormatTXT,
  md: libricoreModels.Format.FormatMarkdown,
}

export function toNativeRecognitionSpec(spec: RecognitionSpec): libricoreModels.RecognitionSpec {
  return {
    mode: spec.mode,
    rules: spec.rules ? [...spec.rules] : null,
    custom: spec.custom
      ? {
          syntax: spec.custom.syntax,
          pattern: spec.custom.pattern,
          level: spec.custom.level ? NATIVE_LEVEL[spec.custom.level] : undefined,
          maxTitleRunes: spec.custom.maxTitleRunes,
        }
      : null,
    markdownHeadings: spec.markdownHeadings,
  }
}

export function toNativeCleanSpec(spec: CleanSpec): libricoreModels.CleanSpec {
  return {
    set: spec.set,
    rules: spec.rules
      ? spec.rules.map((r) => ({
          ...r,
          params: r.params ? { ...r.params } : null,
        }))
      : null,
  }
}

export function toNativeSplitSpec(spec: Recipe['split']): libricoreModels.SplitSpec {
  return {
    mode: spec.mode,
    maxBytes: spec.maxBytes,
    level: spec.level ? NATIVE_LEVEL[spec.level] : undefined,
    n: spec.n,
    groupByVolume: Boolean(spec.groupByVolume),
  }
}

export function toNativeOutputSpec(spec: Recipe['output']): libricoreModels.OutputSpec {
  return {
    format: NATIVE_FORMAT[spec.format],
    encoding: spec.encoding,
    lineEnding: spec.lineEnding,
    txt: spec.txt ? { ...spec.txt } : null,
    markdown: spec.markdown ? { ...spec.markdown } : null,
    naming: { ...spec.naming },
    location: { ...spec.location },
    conflict: spec.conflict,
  }
}

export function toNativeRecipe(recipe: Recipe): libricoreModels.Recipe {
  return {
    version: recipe.version,
    recognition: toNativeRecognitionSpec(recipe.recognition),
    clean: toNativeCleanSpec(recipe.clean),
    filter: recipe.filter
      ? {
          operator: recipe.filter.operator,
          conditions: recipe.filter.conditions.map((c) => ({ ...c })),
        }
      : null,
    split: toNativeSplitSpec(recipe.split),
    output: toNativeOutputSpec(recipe.output),
  }
}

export function toNativeRange(range: Range): libricoreModels.Range {
  return {
    startLine: range.startLine,
    endLine: range.endLine,
    start: range.start,
    end: range.end,
  }
}

const NATIVE_DISPOSITION: Record<Disposition, libricoreModels.Disposition> = {
  include: libricoreModels.Disposition.DispositionInclude,
  exclude: libricoreModels.Disposition.DispositionExclude,
  attach_previous: libricoreModels.Disposition.DispositionAttachPrevious,
  attach_next: libricoreModels.Disposition.DispositionAttachNext,
}

export function toNativeDispositions(
  updates: Record<string, Disposition>,
): Record<string, libricoreModels.Disposition> {
  const out: Record<string, libricoreModels.Disposition> = {}
  for (const [id, disp] of Object.entries(updates)) {
    out[id] = NATIVE_DISPOSITION[disp]
  }
  return out
}

const NATIVE_LEVEL: Record<HeadingLevel, libricoreModels.Level> = {
  1: libricoreModels.Level.LevelPart,
  2: libricoreModels.Level.LevelVolume,
  3: libricoreModels.Level.LevelChapter,
  4: libricoreModels.Level.LevelSection,
}

export function toNativeLevel(level: HeadingLevel | null): libricoreModels.Level | null {
  return level ? NATIVE_LEVEL[level] : null
}
