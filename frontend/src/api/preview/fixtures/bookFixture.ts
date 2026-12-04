import { createDefaultRecipe } from '@/domain/workbench'
import type { DocumentFormat, Recipe } from '@/types/recipe'
import type {
  BookManifest,
  BookOutline,
  BookSummary,
  ChapterEntry,
  Diagnostic,
  ReadingPosition,
} from '@/types/workbench'
import { parsePreviewBookFilename } from './bookMeta'

export {
  createPreviewPresets,
  PREVIEW_BUILTIN_CLEAN_DEFS,
  PREVIEW_SUPPORTED_CHARSETS,
} from './presetsFixture'

export interface PreviewBookRecord {
  book: BookManifest
  outline: BookOutline
  recipe: Recipe
  bodies: Map<string, string>
  baselines: Map<string, string>
  originalChapters: ChapterEntry[]
  originalBodies: Map<string, string>
  originalDiagnostics: Diagnostic[]
  readingPosition?: ReadingPosition | null
}

export const PREVIEW_BOOK_LINES: string[] = [
  '书名：三国演义（示例校对文本）',
  '作者：罗贯中',
  '',
  '第一卷 群雄逐鹿',
  '',
  '第一章 宴桃园豪杰三结义',
  '    话说天下大势，分久必合，合久必分。周末七国分争，并入于秦。   ',
  '    及秦灭之后，楚、汉分争，又并入于汉。汉朝自高祖斩白蛇而起义，一统天下。',
  '',
  '    最新章节请访问 www.example-novel.invalid 免费阅读！',
  '第二章 张翼德怒鞭督邮',
  '    且说董卓字仲颖，陇西临洮人也，官拜河东太守，自来骄傲。',
  '第四章 废汉帝陈留践位',
  '    却说董卓欲废少帝而立陈留王，百官皆惧其威势，不敢多言。',
  '第五章 发矫诏诸镇应曹公',
  '    曹操逃归陈留，散家财，合义兵，发矫诏于各镇诸侯，共讨国贼董卓。',
]

export function simpleHash(text: string): string {
  let h = 2166136261
  for (let i = 0; i < text.length; i += 1) {
    h ^= text.charCodeAt(i)
    h = Math.imul(h, 16777619)
  }
  return (h >>> 0).toString(16).padStart(8, '0')
}

export function countRunes(text: string): number {
  let count = 0
  for (const ch of text) {
    if (ch !== '\n' && ch !== '\r') count += 1
  }
  return count
}

export function countLines(text: string): number {
  if (!text) return 0
  return text.split('\n').length
}

export function byteLength(text: string): number {
  return new TextEncoder().encode(text).length
}

export function recomputeStats(
  outline: BookOutline,
  cleanAppliedCount: number,
  structureModified = false,
) {
  let runes = 0
  let bytes = 0
  let editedChapters = 0
  for (const ch of outline.chapters) {
    runes += ch.runes
    bytes += ch.bytes
    if (ch.edited) editedChapters += 1
  }
  return {
    chapters: outline.chapters.length,
    trashedChapters: outline.trash.length,
    runes,
    bytes,
    editedChapters,
    cleanAppliedCount,
    structureModified,
  }
}

export function toBookSummary(book: BookManifest): BookSummary {
  return {
    id: book.id,
    revision: book.revision,
    name: book.name,
    author: book.author,
    genre: book.genre,
    format: book.source.format,
    isMerged: book.source.isMerged,
    encoding: book.source.encoding.charset,
    chapters: book.stats.chapters,
    trashedChapters: book.stats.trashedChapters,
    runes: book.stats.runes,
    bytes: book.stats.bytes,
    editedChapters: book.stats.editedChapters,
    diagnosticsCount: book.diagnostics.length,
    hasErrors: book.diagnostics.some((d) => d.severity === 'error'),
    originPath: book.source.originPath,
    createdAt: book.createdAt,
    updatedAt: book.updatedAt,
    lastOpenedAt: book.lastOpenedAt,
  }
}

function buildSeedChapters(now: string): {
  chapters: ChapterEntry[]
  bodies: Map<string, string>
  diagnostics: Diagnostic[]
} {
  const specs: Array<{
    id: string
    kind: ChapterEntry['kind']
    title: string
    level: ChapterEntry['level']
    hasTitleLine: boolean
    ordinal?: number | null
    ruleId?: string
    confidence: number
    body: string
  }> = [
    {
      id: 'ch-front',
      kind: 'front_matter',
      title: '前言',
      level: 3,
      hasTitleLine: false,
      ordinal: null,
      confidence: 1,
      body: '书名：三国演义（示例校对文本）\n作者：罗贯中\n',
    },
    {
      id: 'ch-vol-1',
      kind: 'heading',
      title: '第一卷 群雄逐鹿',
      level: 2,
      hasTitleLine: true,
      ordinal: 1,
      ruleId: 'builtin:cn-volume',
      confidence: 0.99,
      body: '',
    },
    {
      id: 'ch-1',
      kind: 'heading',
      title: '第一章 宴桃园豪杰三结义',
      level: 3,
      hasTitleLine: true,
      ordinal: 1,
      ruleId: 'builtin:cn-chapter',
      confidence: 0.98,
      body: [
        '    话说天下大势，分久必合，合久必分。周末七国分争，并入于秦。   ',
        '    及秦灭之后，楚、汉分争，又并入于汉。汉朝自高祖斩白蛇而起义，一统天下。',
        '',
        '',
        '    最新章节请访问 www.example-novel.invalid 免费阅读！',
      ].join('\n'),
    },
    {
      id: 'ch-2',
      kind: 'heading',
      title: '第二章 张翼德怒鞭督邮',
      level: 3,
      hasTitleLine: true,
      ordinal: 2,
      ruleId: 'builtin:cn-chapter',
      confidence: 0.98,
      body: [
        '    且说董卓字仲颖，陇西临洮人也，官拜河东太守，自来骄傲。',
        '    玄德、云长、翼德三人义气相投，誓同生死，不求同年同月同日生，只愿同年同月同日死。',
      ].join('\n'),
    },
    {
      id: 'ch-4',
      kind: 'heading',
      title: '第四章 废汉帝陈留践位',
      level: 3,
      hasTitleLine: true,
      ordinal: 4,
      ruleId: 'builtin:cn-chapter',
      confidence: 0.96,
      body: [
        '    却说董卓欲废少帝而立陈留王，百官皆惧其威势，不敢多言。',
        '    唯独丁原义子吕布，英勇无双，手持方天画戟，威震朝堂。',
      ].join('\n'),
    },
    {
      id: 'ch-suspicious',
      kind: 'heading',
      title: '第三章 他在酒馆里随口提起的一段旧事。',
      level: 3,
      hasTitleLine: true,
      ordinal: 3,
      ruleId: 'builtin:cn-chapter',
      confidence: 0.42,
      body: '    众人闻言皆笑，复举杯共饮，谈及天下兴亡，各自唏嘘不已。',
    },
    {
      id: 'ch-5',
      kind: 'heading',
      title: '第五章 发矫诏诸镇应曹公',
      level: 3,
      hasTitleLine: true,
      ordinal: 5,
      ruleId: 'builtin:cn-chapter',
      confidence: 0.98,
      body: [
        '    曹操逃归陈留，散家财，合义兵，发矫诏于各镇诸侯，共讨国贼董卓。',
        '    十八路诸侯云集酸枣，推袁绍为盟主，声势浩大。',
      ].join('\n'),
    },
  ]

  const bodies = new Map<string, string>()
  const chapters: ChapterEntry[] = specs.map((spec) => {
    bodies.set(spec.id, spec.body)
    const bodyRunes = countRunes(spec.body)
    const titleRunes = spec.hasTitleLine ? countRunes(spec.title) : 0
    return {
      id: spec.id,
      kind: spec.kind,
      title: spec.title,
      rawTitle: spec.hasTitleLine ? spec.title : undefined,
      originalDisplay: spec.title,
      ordinal: spec.ordinal ?? null,
      level: spec.level,
      hasTitleLine: spec.hasTitleLine,
      runes: bodyRunes + titleRunes,
      lines: countLines(spec.body),
      bytes: byteLength(spec.body),
      contentSha256: simpleHash(spec.body),
      originalSha256: simpleHash(spec.body),
      ruleId: spec.ruleId,
      confidence: spec.confidence,
      edited: false,
      cleaned: false,
      updatedAt: now,
    }
  })

  const diagnostics: Diagnostic[] = [
    {
      code: 'outline.ordinal_gap',
      severity: 'warning',
      nodeId: 'ch-4',
      line: -1,
      params: { after: '第二章 张翼德怒鞭督邮', before: '第四章 废汉帝陈留践位', missing: '3' },
    },
    {
      code: 'outline.suspicious_title',
      severity: 'warning',
      nodeId: 'ch-suspicious',
      line: -1,
      params: { title: '第三章 他在酒馆里随口提起的一段旧事。' },
    },
    {
      code: 'outline.ordinal_reorder',
      severity: 'warning',
      nodeId: 'ch-suspicious',
      line: -1,
      params: { from: '4', to: '3' },
    },
  ]

  return { chapters, bodies, diagnostics }
}

let previewBookSeq = 1000

export function createPreviewBookRecord(opts: {
  id?: string
  originPath?: string
  name?: string
  author?: string
  genre?: string
  format?: DocumentFormat
  encoding?: string
  isMerged?: boolean
  openedAt?: string
}): PreviewBookRecord {
  const now = opts.openedAt ?? new Date().toISOString()
  const path = opts.originPath ?? '/Users/demo/Books/三国演义_节选.txt'
  const fileName = path.split(/[\\/]/).pop() || 'book.txt'
  const parsed = parsePreviewBookFilename(path)
  const format: DocumentFormat =
    opts.format ?? (fileName.toLowerCase().endsWith('.md') ? 'md' : 'txt')
  const name = opts.name?.trim() || parsed.name || fileName.replace(/\.(txt|md|markdown)$/i, '')
  const author = opts.author !== undefined ? opts.author : parsed.author
  const genre = opts.genre ?? ''
  const charset = opts.encoding || 'GB18030'

  const seeded = buildSeedChapters(now)
  const outline: BookOutline = {
    schemaVersion: 1,
    chapters: seeded.chapters,
    trash: [],
  }
  const book: BookManifest = {
    schemaVersion: 1,
    id: opts.id ?? `01944000-0000-7000-8000-${String(++previewBookSeq).padStart(12, '0')}`,
    revision: 1,
    sourceRevision: 1,
    name,
    author: author || undefined,
    genre: genre || undefined,
    source: {
      originPath: opts.isMerged ? undefined : path,
      originDir: '/Users/demo/Books',
      fileName,
      format,
      isMerged: Boolean(opts.isMerged),
      encoding: {
        charset,
        confidence: charset === 'GB18030' ? 0.96 : 1,
        method: opts.encoding ? 'manual' : 'detect',
      },
      originalSize: 184320,
      originalSha256: simpleHash(path + name),
    },
    recognition: createDefaultRecipe().recognition,
    ruleSummary: {
      winner: {
        ruleId: 'builtin:cn-chapter',
        total: 0.94,
        continuity: 0.88,
        uniformity: 0.92,
        count: 0.96,
        coherence: 0.95,
        coverage: 0.98,
      },
      runnerUp: {
        ruleId: 'builtin:number-title',
        total: 0.31,
        continuity: 0.25,
        uniformity: 0.4,
        count: 0.3,
        coherence: 0.35,
        coverage: 0.28,
      },
    },
    outlineStyle: 'volume_chapter',
    diagnostics: seeded.diagnostics,
    stats: recomputeStats(outline, 0),
    createdAt: now,
    updatedAt: now,
    lastOpenedAt: now,
  }

  return {
    book,
    outline,
    recipe: createDefaultRecipe(),
    bodies: seeded.bodies,
    baselines: new Map<string, string>(),
    originalChapters: structuredClone(seeded.chapters),
    originalBodies: new Map(seeded.bodies),
    originalDiagnostics: structuredClone(seeded.diagnostics),
  }
}

export function createSeedPreviewLibrary(): PreviewBookRecord[] {
  return [
    createPreviewBookRecord({
      id: '01944000-0000-7000-8000-000000000001',
      originPath: '/Users/demo/Books/三国演义_节选.txt',
      name: '三国演义_节选',
      author: '罗贯中',
      genre: 'lishi',
      format: 'txt',
      encoding: 'GB18030',
      openedAt: new Date(Date.now() - 15 * 60 * 1000).toISOString(),
    }),
    createPreviewBookRecord({
      id: '01944000-0000-7000-8000-000000000002',
      originPath: '/Users/demo/Books/Pride_and_Prejudice.txt',
      name: 'Pride_and_Prejudice',
      author: 'Jane Austen',
      genre: 'wenxue',
      format: 'txt',
      encoding: 'UTF-8',
      openedAt: new Date(Date.now() - 3 * 60 * 60 * 1000).toISOString(),
    }),
    createPreviewBookRecord({
      id: '01944000-0000-7000-8000-000000000003',
      originPath: '/Users/demo/Books/技术长文整理.md',
      name: '技术长文整理',
      author: '',
      genre: 'other',
      format: 'md',
      encoding: 'UTF-8',
      openedAt: new Date(Date.now() - 26 * 60 * 60 * 1000).toISOString(),
    }),
  ]
}
