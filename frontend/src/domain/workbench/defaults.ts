import type { PresetItem, PresetKind } from '@/types/preset'
import type { CleanRuleSpec, DocumentFormat, HeadingLevel, Recipe, SplitMode } from '@/types/recipe'
import type { ConflictPolicy, DefaultOutput } from '@/types/settings'
import type { BuiltinCleanDef } from '@/types/workbench'
import { deepClone } from '@/utils/clone'

/** 与后端 `libricore/textio.SupportedOutputCharsets()` 保持一致的规范输出编码名称。 */
export const SUPPORTED_OUTPUT_ENCODINGS = ['UTF-8', 'UTF-8 BOM', 'GB18030', 'UTF-16LE'] as const

export const DEFAULT_CLEAN_RULES: readonly CleanRuleSpec[] = [
  { ref: 'builtin:zero-width', enabled: true },
  { ref: 'builtin:control-chars', enabled: true },
  { ref: 'builtin:trailing-space', enabled: true },
  { ref: 'builtin:blank-lines', enabled: true, params: { max: 1 } },
  { ref: 'builtin:indent', enabled: false, params: { mode: 'keep' } },
  { ref: 'builtin:unwrap', enabled: false, params: { factor: 0.4 } },
  { ref: 'builtin:punct-width', enabled: false, params: { scope: 'cjk-only' } },
  { ref: 'builtin:fullwidth-ascii', enabled: false },
  { ref: 'builtin:ad-lines', enabled: false },
  { ref: 'builtin:mojibake-scan', enabled: true, params: { threshold: 4 } },
]

export function createDefaultRecipe(defaults?: {
  defaultOutput?: DefaultOutput
  conflict?: ConflictPolicy
}): Recipe {
  return {
    version: 1,
    recognition: {
      mode: 'auto',
      markdownHeadings: 'use_source',
    },
    clean: {
      rules: DEFAULT_CLEAN_RULES.map((rule) => ({
        ...rule,
        params: rule.params ? { ...rule.params } : undefined,
      })),
    },
    filter: null,
    split: {
      mode: 'none',
      maxBytes: 1024 * 1024,
      level: 3,
      n: 50,
      groupByVolume: false,
    },
    output: {
      format: 'txt',
      encoding: 'UTF-8',
      lineEnding: 'system',
      txt: {
        headingStyle: 'keep',
        chapterBlankLines: 1,
      },
      markdown: {
        inlineToc: false,
        separateToc: false,
        anchors: 'auto',
        paragraphSpacing: 1,
        stripIndent: true,
        escapeSyntax: true,
        bookTitle: false,
      },
      naming: {
        template: '',
      },
      location: {
        mode: defaults?.defaultOutput?.mode ?? 'beside',
        path: defaults?.defaultOutput?.path ?? '',
        createSubdir: true,
      },
      conflict: defaults?.conflict ?? 'rename',
    },
  }
}

export function cloneRecipe(recipe: Recipe): Recipe {
  return deepClone(recipe)
}

export function buildCleanRulesFromDefs(defs: readonly BuiltinCleanDef[]): CleanRuleSpec[] {
  return defs.map((def) => ({
    ref: def.id,
    enabled: def.defaultEnabled,
    params: def.defaultParams ? deepClone(def.defaultParams) : undefined,
  }))
}

export interface PresetDraftSources {
  defaultCleanSet?: PresetItem
  defaultRecipePreset?: PresetItem
  builtinCleanDefs?: readonly BuiltinCleanDef[]
}

/** 构造预设页新建草稿，优先复用后端下发的内置预设与清洗规则定义，避免前后端默认值漂移。 */
export function createPresetDraft(kind: PresetKind, sources?: PresetDraftSources): PresetItem {
  const base = {
    schema: 'librikit/preset',
    version: 1,
    id: '',
    name: '',
    builtin: false,
    enabled: true,
  } as const

  switch (kind) {
    case 'rule':
      return { ...base, kind, level: 'chapter', syntax: 'template', pattern: '' }
    case 'cleanset': {
      const rules = sources?.defaultCleanSet?.rules?.length
        ? deepClone(sources.defaultCleanSet.rules)
        : sources?.builtinCleanDefs?.length
          ? buildCleanRulesFromDefs(sources.builtinCleanDefs)
          : createDefaultRecipe().clean.rules
      return { ...base, kind, rules }
    }
    case 'naming':
      return { ...base, kind, template: '{name}_{index}' }
    case 'recipe': {
      const fallback = createDefaultRecipe()
      const tpl = sources?.defaultRecipePreset
      return {
        ...base,
        kind,
        recognition: tpl?.recognition ? deepClone(tpl.recognition) : fallback.recognition,
        clean: tpl?.clean ? deepClone(tpl.clean) : fallback.clean,
        filter: tpl?.filter ? deepClone(tpl.filter) : null,
        split: tpl?.split ? deepClone(tpl.split) : fallback.split,
        output: tpl?.output ? deepClone(tpl.output) : fallback.output,
      }
    }
  }
}

export function sanitizeFilenameStem(raw: string): string {
  const withoutControls = Array.from(raw)
    .filter((ch) => ch.charCodeAt(0) >= 32)
    .join('')
  const cleaned = withoutControls
    .replace(/[<>:"/\\|?*]/g, '_')
    .replace(/_+/g, '_')
    .replace(/\s+/g, ' ')
    .trim()
    .replace(/^[._\s]+|[._\s]+$/g, '')
  return cleaned || 'untitled'
}

export interface DefaultNamingOptions {
  everyN?: number
}

export function defaultNamingTemplateForSplit(
  mode?: SplitMode,
  options?: DefaultNamingOptions,
): string {
  const everyN = options?.everyN ?? 50

  switch (mode) {
    case undefined:
    case 'none':
      return '{name}'
    case 'size':
      return '{name}_{index}'
    case 'smart':
      return '{index}_{title_range}'
    case 'per_chapter':
      return '{index}_{title}'
    case 'every_n':
      return everyN === 1 ? '{index}_{title}' : '{index}_{title_range}'
    default:
      return '{name}_{index}'
  }
}

function adaptivePad(
  value: number,
  total: number,
  minWidth: number,
  explicitWidth?: string,
): string {
  const pad = explicitWidth
    ? Math.min(10, Math.max(1, Number.parseInt(explicitWidth, 10) || minWidth))
    : Math.max(minWidth, String(Math.max(1, total)).length)
  return String(Math.max(0, value)).padStart(pad, '0')
}

interface TemplateToken {
  isPlaceholder: boolean
  text: string
}

const CONNECTOR_START = /^[_\-\s·~]+/
const CONNECTOR_END = /[_\-\s·~]+$/

function assembleTemplateTokens(tokens: TemplateToken[]): string {
  const work = tokens.map((tok) => ({ ...tok }))
  const hasContentBefore = (idx: number) => work.slice(0, idx).some((tok) => tok.text.length > 0)
  const hasContentAfter = (idx: number) => work.slice(idx + 1).some((tok) => tok.text.length > 0)
  const findPrevLit = (idx: number) => {
    for (let j = idx - 1; j >= 0; j -= 1) {
      if (!work[j]!.text) continue
      return work[j]!.isPlaceholder ? -1 : j
    }
    return -1
  }
  const findNextLit = (idx: number) => {
    for (let j = idx + 1; j < work.length; j += 1) {
      if (!work[j]!.text) continue
      return work[j]!.isPlaceholder ? -1 : j
    }
    return -1
  }

  for (let i = 0; i < work.length; i += 1) {
    if (!work[i]!.isPlaceholder || work[i]!.text.length > 0) continue
    const prevLit = findPrevLit(i)
    const nextLit = findNextLit(i)
    const before = hasContentBefore(i)
    const after = hasContentAfter(i)
    if (!before && nextLit >= 0) {
      work[nextLit]!.text = work[nextLit]!.text.replace(CONNECTOR_START, '')
    } else if (!after && prevLit >= 0) {
      work[prevLit]!.text = work[prevLit]!.text.replace(CONNECTOR_END, '')
    } else if (
      prevLit >= 0 &&
      nextLit >= 0 &&
      CONNECTOR_END.test(work[prevLit]!.text) &&
      CONNECTOR_START.test(work[nextLit]!.text)
    ) {
      work[nextLit]!.text = work[nextLit]!.text.replace(CONNECTOR_START, '')
    } else if (prevLit >= 0 && CONNECTOR_END.test(work[prevLit]!.text)) {
      work[prevLit]!.text = work[prevLit]!.text.replace(CONNECTOR_END, '')
    } else if (nextLit >= 0 && CONNECTOR_START.test(work[nextLit]!.text)) {
      work[nextLit]!.text = work[nextLit]!.text.replace(CONNECTOR_START, '')
    }
  }
  return work.map((tok) => tok.text).join('')
}

export function renderNamingExample(
  template: string,
  options?: {
    name?: string
    index?: number
    total?: number
    title?: string
    last?: string
    titleRange?: string
    range?: string
    part?: string
    volume?: string
    volumeIndex?: number
    volumeTotal?: number
    volumeChapter?: number
    volumeCount?: number
    format?: DocumentFormat
    splitMode?: SplitMode
    splitLevel?: HeadingLevel
    everyN?: number
    hasVolumes?: boolean
    groupByVolume?: boolean
  },
): string {
  const name = options?.name?.trim() || 'Book'
  const index = options?.index ?? 1
  const total = options?.total ?? 120
  const title = options?.title?.trim() || 'Chapter 1'
  const last = options?.last?.trim() || 'Chapter 50'
  const titleRange = options?.titleRange?.trim() || `${title}~${last}`
  const range = options?.range?.trim() || '1-50'
  const part = options?.part?.trim() ?? ''
  const hasVolumes = options?.hasVolumes ?? Boolean(options?.volume?.trim())
  const volume = options?.volume?.trim() || (hasVolumes ? 'Vol 1' : '')
  const volumeIndex = options?.volumeIndex ?? (hasVolumes ? 1 : 0)
  const volumeTotal = options?.volumeTotal ?? (hasVolumes ? 2 : 0)
  const volumeChapter = options?.volumeChapter ?? 1
  const volumeCount = options?.volumeCount ?? 20
  const ext = options?.format === 'md' ? '.md' : '.txt'
  const now = new Date()
  const date = [
    now.getFullYear(),
    String(now.getMonth() + 1).padStart(2, '0'),
    String(now.getDate()).padStart(2, '0'),
  ].join('')

  const indexMinWidth =
    options?.splitMode === 'per_chapter' && (options?.splitLevel === 1 || options?.splitLevel === 2)
      ? 2
      : 3

  const rawTemplate =
    template.trim() ||
    defaultNamingTemplateForSplit(options?.splitMode, {
      everyN: options?.everyN,
    })

  const tokens: TemplateToken[] = []
  let hasExplicitExt = false
  const regex = /\{([^}]+)\}/g
  let cursor = 0
  for (const match of rawTemplate.matchAll(regex)) {
    const start = match.index ?? 0
    if (start > cursor) {
      tokens.push({ isPlaceholder: false, text: rawTemplate.slice(cursor, start) })
    }
    const expr = (match[1] ?? '').trim()
    const [keyRaw, widthStr] = expr.split(':')
    const key = (keyRaw ?? '').trim()
    let resolved = ''
    switch (key) {
      case 'name':
        resolved = name
        break
      case 'index':
        resolved = adaptivePad(index, total, indexMinWidth, widthStr)
        break
      case 'total':
        resolved = String(total)
        break
      case 'title':
        resolved = title
        break
      case 'last':
        resolved = last
        break
      case 'title_range':
        resolved = titleRange || title
        break
      case 'range':
        resolved = range
        break
      case 'part':
        resolved = part
        break
      case 'volume':
        resolved = volume
        break
      case 'volume_index':
        resolved = volumeIndex > 0 ? adaptivePad(volumeIndex, volumeTotal, 2, widthStr) : ''
        break
      case 'volume_chapter':
        resolved =
          volumeIndex > 0
            ? adaptivePad(volumeChapter, volumeCount, 3, widthStr)
            : adaptivePad(index, total, indexMinWidth, widthStr)
        break
      case 'date':
        resolved = date
        break
      case 'ext':
        hasExplicitExt = true
        cursor = start + match[0].length
        continue
      default:
        resolved = match[0]
        break
    }
    tokens.push({ isPlaceholder: true, text: resolved })
    cursor = start + match[0].length
  }
  if (cursor < rawTemplate.length) {
    tokens.push({ isPlaceholder: false, text: rawTemplate.slice(cursor) })
  }

  let stem = assembleTemplateTokens(tokens)
  if (!hasExplicitExt && stem.toLowerCase().endsWith(ext)) {
    stem = stem.slice(0, -ext.length)
  }
  const fileName = `${sanitizeFilenameStem(stem)}${ext}`

  const canGroupByVolume =
    Boolean(options?.groupByVolume) &&
    hasVolumes &&
    volumeIndex > 0 &&
    (options?.splitMode === 'every_n' ||
      (options?.splitMode === 'per_chapter' && (options?.splitLevel ?? 3) === 3))
  if (canGroupByVolume) {
    const dirPrefix = adaptivePad(volumeIndex, volumeTotal, 2)
    const dirName = sanitizeFilenameStem(volume ? `${dirPrefix}_${volume}` : dirPrefix)
    return `${dirName}/${fileName}`
  }
  return fileName
}
