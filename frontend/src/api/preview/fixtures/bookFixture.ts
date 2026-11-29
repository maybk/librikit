import { buildCleanRulesFromDefs, createDefaultRecipe } from '@/domain/workbench'
import type { PresetItem } from '@/types/preset'
import type { CleanRuleSpec } from '@/types/recipe'
import type {
  BuiltinCleanDef,
  CleanReport,
  Diagnostic,
  OutlineNode,
  RecentFile,
  SessionSnapshot,
} from '@/types/workbench'

export const PREVIEW_SUPPORTED_CHARSETS = [
  'UTF-8',
  'GB18030',
  'GBK',
  'Big5',
  'Shift_JIS',
  'EUC-KR',
  'UTF-16LE',
  'UTF-16BE',
] as const

export const PREVIEW_BUILTIN_CLEAN_DEFS: BuiltinCleanDef[] = [
  { id: 'builtin:zero-width', nameKey: 'clean.builtin.zeroWidth', defaultEnabled: true },
  { id: 'builtin:control-chars', nameKey: 'clean.builtin.controlChars', defaultEnabled: true },
  { id: 'builtin:trailing-space', nameKey: 'clean.builtin.trailingSpace', defaultEnabled: true },
  {
    id: 'builtin:blank-lines',
    nameKey: 'clean.builtin.blankLines',
    defaultEnabled: true,
    defaultParams: { max: 1 },
  },
  {
    id: 'builtin:indent',
    nameKey: 'clean.builtin.indent',
    defaultEnabled: false,
    defaultParams: { mode: 'keep' },
  },
  {
    id: 'builtin:unwrap',
    nameKey: 'clean.builtin.unwrap',
    defaultEnabled: false,
    defaultParams: { factor: 0.4 },
  },
  {
    id: 'builtin:punct-width',
    nameKey: 'clean.builtin.punctWidth',
    defaultEnabled: false,
    defaultParams: { scope: 'cjk-only' },
  },
  { id: 'builtin:fullwidth-ascii', nameKey: 'clean.builtin.fullwidthAscii', defaultEnabled: false },
  { id: 'builtin:ad-lines', nameKey: 'clean.builtin.adLines', defaultEnabled: false },
  {
    id: 'builtin:mojibake-scan',
    nameKey: 'clean.builtin.mojibakeScan',
    defaultEnabled: true,
    detectOnly: true,
    defaultParams: { threshold: 4 },
  },
]

export const PREVIEW_RECENT_FILES: RecentFile[] = [
  {
    path: '/Users/demo/Books/三国演义_节选.txt',
    name: '三国演义_节选',
    author: '罗贯中',
    genre: 'lishi',
    format: 'txt',
    size: 184320,
    openedAt: new Date(Date.now() - 15 * 60 * 1000).toISOString(),
    summary: {
      encoding: 'GB18030',
      chapters: 6,
      runes: 52640,
      diagnosticsCount: 2,
      hasErrors: false,
    },
  },
  {
    path: '/Users/demo/Books/Pride_and_Prejudice.txt',
    name: 'Pride_and_Prejudice',
    author: 'Jane Austen',
    genre: 'wenxue',
    format: 'txt',
    size: 742400,
    openedAt: new Date(Date.now() - 3 * 60 * 60 * 1000).toISOString(),
    summary: {
      encoding: 'UTF-8',
      chapters: 61,
      runes: 122840,
      diagnosticsCount: 0,
      hasErrors: false,
    },
  },
  {
    path: '/Users/demo/Books/技术长文整理.md',
    name: '技术长文整理',
    genre: 'other',
    format: 'md',
    size: 98304,
    openedAt: new Date(Date.now() - 26 * 60 * 60 * 1000).toISOString(),
    summary: {
      encoding: 'UTF-8',
      chapters: 14,
      runes: 31200,
      diagnosticsCount: 0,
      hasErrors: false,
    },
  },
]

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
  '',
  '    最新章节请访问 www.example-novel.invalid 免费阅读！',
  '第二章 张翼德怒鞭督邮',
  '    且说董卓字仲颖，陇西临洮人也，官拜河东太守，自来骄傲。',
  '    玄德、云长、翼德三人义气相投，誓同生死，不求同年同月同日生，只愿同年同月同日死。',
  '第四章 废汉帝陈留践位',
  '    却说董卓欲废少帝而立陈留王，百官皆惧其威势，不敢多言。',
  '    唯独丁原义子吕布，英勇无双，手持方天画戟，威震朝堂。',
  '第三章 他在酒馆里随口提起的一段旧事。',
  '    众人闻言皆笑，复举杯共饮，谈及天下兴亡，各自唏嘘不已。',
  '第五章 发矫诏诸镇应曹公',
  '    曹操逃归陈留，散家财，合义兵，发矫诏于各镇诸侯，共讨国贼董卓。',
  '    十八路诸侯云集酸枣，推袁绍为盟主，声势浩大。',
]

export function createPreviewNodes(): OutlineNode[] {
  return [
    {
      id: 'node-front',
      kind: 'front_matter',
      title: { raw: '', display: '前言', ordinal: null, line: -1 },
      level: 3,
      range: { startLine: 0, endLine: 2, start: 0, end: 80 },
      runes: 24,
      confidence: 1,
      disposition: 'include',
    },
    {
      id: 'node-vol-1',
      kind: 'heading',
      title: { raw: '第一卷 群雄逐鹿', display: '第一卷 群雄逐鹿', ordinal: 1, line: 3 },
      level: 2,
      range: { startLine: 3, endLine: 4, start: 80, end: 110 },
      runes: 7,
      ruleId: 'builtin:cn-volume',
      confidence: 0.99,
      disposition: 'include',
    },
    {
      id: 'node-ch-1',
      kind: 'heading',
      title: {
        raw: '第一章 宴桃园豪杰三结义',
        display: '第一章 宴桃园豪杰三结义',
        ordinal: 1,
        line: 5,
      },
      level: 3,
      range: { startLine: 5, endLine: 10, start: 110, end: 360 },
      runes: 120,
      ruleId: 'builtin:cn-chapter',
      confidence: 0.98,
      disposition: 'include',
    },
    {
      id: 'node-ch-2',
      kind: 'heading',
      title: {
        raw: '第二章 张翼德怒鞭督邮',
        display: '第二章 张翼德怒鞭督邮',
        ordinal: 2,
        line: 11,
      },
      level: 3,
      range: { startLine: 11, endLine: 13, start: 360, end: 560 },
      runes: 88,
      ruleId: 'builtin:cn-chapter',
      confidence: 0.98,
      disposition: 'include',
    },
    {
      id: 'node-ch-4',
      kind: 'heading',
      title: {
        raw: '第四章 废汉帝陈留践位',
        display: '第四章 废汉帝陈留践位',
        ordinal: 4,
        line: 14,
      },
      level: 3,
      range: { startLine: 14, endLine: 16, start: 560, end: 760 },
      runes: 74,
      ruleId: 'builtin:cn-chapter',
      confidence: 0.96,
      disposition: 'include',
    },
    {
      id: 'node-ch-suspicious',
      kind: 'heading',
      title: {
        raw: '第三章 他在酒馆里随口提起的一段旧事。',
        display: '第三章 他在酒馆里随口提起的一段旧事。',
        ordinal: 3,
        line: 17,
      },
      level: 3,
      range: { startLine: 17, endLine: 18, start: 760, end: 880 },
      runes: 46,
      ruleId: 'builtin:cn-chapter',
      confidence: 0.42,
      disposition: 'include',
    },
    {
      id: 'node-ch-5',
      kind: 'heading',
      title: {
        raw: '第五章 发矫诏诸镇应曹公',
        display: '第五章 发矫诏诸镇应曹公',
        ordinal: 5,
        line: 19,
      },
      level: 3,
      range: { startLine: 19, endLine: 21, start: 880, end: 1120 },
      runes: 82,
      ruleId: 'builtin:cn-chapter',
      confidence: 0.98,
      disposition: 'include',
    },
  ]
}

export function createPreviewDiagnostics(): Diagnostic[] {
  return [
    {
      code: 'outline.ordinal_gap',
      severity: 'warning',
      nodeId: 'node-ch-4',
      line: 14,
      params: { after: '第二章 张翼德怒鞭督邮', before: '第四章 废汉帝陈留践位', missing: '3' },
    },
    {
      code: 'outline.suspicious_title',
      severity: 'warning',
      nodeId: 'node-ch-suspicious',
      line: 17,
      params: { title: '第三章 他在酒馆里随口提起的一段旧事。' },
    },
    {
      code: 'outline.ordinal_reorder',
      severity: 'info',
      nodeId: 'node-ch-suspicious',
      line: 17,
      params: { from: '4', to: '3' },
    },
  ]
}

export function createPreviewCleanReport(): CleanReport {
  return {
    changed: true,
    sampled: false,
    rules: [
      { ruleId: 'builtin:trailing-space', hits: 1, linesDel: 0, firstLines: [6] },
      { ruleId: 'builtin:blank-lines', hits: 1, linesDel: 1, firstLines: [8] },
      { ruleId: 'builtin:ad-lines', hits: 1, linesDel: 1, firstLines: [10] },
    ],
    samples: [
      {
        ruleId: 'builtin:trailing-space',
        line: 6,
        before: '    话说天下大势，分久必合，合久必分。周末七国分争，并入于秦。   ',
        after: '    话说天下大势，分久必合，合久必分。周末七国分争，并入于秦。',
      },
      {
        ruleId: 'builtin:ad-lines',
        line: 10,
        before: '    最新章节请访问 www.example-novel.invalid 免费阅读！',
        after: '',
      },
    ],
    diagnostics: [],
  }
}

let previewSessionSeq = 0

export function createPreviewSnapshot(
  path: string,
  opts?: { encoding?: string; isMerge?: boolean; name?: string },
): SessionSnapshot {
  const fileName = path.split(/[\\/]/).pop() || '三国演义_节选.txt'
  const isMd = fileName.toLowerCase().endsWith('.md')
  const name = opts?.name || fileName.replace(/\.(txt|md)$/i, '')
  const nodes = createPreviewNodes()
  const diagnostics = createPreviewDiagnostics()
  const encoding = opts?.encoding || 'GB18030'

  return {
    id: `preview-session-${Date.now()}-${++previewSessionSeq}`,
    revision: 1,
    isMerge: Boolean(opts?.isMerge),
    source: {
      path: opts?.isMerge ? undefined : path,
      name,
      format: isMd ? 'md' : 'txt',
      size: 184320,
      encoding: {
        charset: encoding,
        confidence: encoding === 'GB18030' ? 0.96 : 1,
        method: opts?.encoding ? 'manual' : 'detect',
      },
    },
    stats: {
      runes: nodes.reduce((sum, n) => sum + n.runes, 0),
      lines: PREVIEW_BOOK_LINES.length,
      bytes: 184320,
      chapters: nodes.filter((n) => n.kind === 'heading').length,
    },
    outline: {
      content: { startLine: 0, endLine: PREVIEW_BOOK_LINES.length - 1, start: 0, end: 1120 },
      nodes,
      style: 'volume_chapter',
      rule: {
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
      diagnostics,
    },
    diagnostics,
    edits: {},
    droppedEdits: 0,
    clean: createPreviewCleanReport(),
    plan: {
      outputRoot: '/Users/demo/Books',
      outputDir: '/Users/demo/Books',
      files: [
        {
          index: 1,
          fileName: `${name}.${isMd ? 'md' : 'txt'}`,
          estimatedLen: 184320,
          chapters: 5,
          firstTitle: '第一章 宴桃园豪杰三结义',
          lastTitle: '第五章 发矫诏诸镇应曹公',
        },
      ],
      totalBytes: 184320,
    },
  }
}

export function createPreviewPresets(): PresetItem[] {
  const defaultCleanRules: CleanRuleSpec[] = buildCleanRulesFromDefs(PREVIEW_BUILTIN_CLEAN_DEFS)
  const webnovelClean = defaultCleanRules.map((r) =>
    r.ref === 'builtin:ad-lines' ? { ...r, enabled: true } : { ...r },
  )
  const ebookClean = defaultCleanRules.map((r) =>
    r.ref === 'builtin:unwrap' ? { ...r, enabled: true } : { ...r },
  )

  const defRecipe = createDefaultRecipe()
  defRecipe.clean = { set: 'builtin:clean-default' }

  const mdRecipe = createDefaultRecipe()
  mdRecipe.clean = { set: 'builtin:clean-default' }
  mdRecipe.output.format = 'md'
  mdRecipe.output.lineEnding = 'LF'
  mdRecipe.output.markdown = { ...mdRecipe.output.markdown, separateToc: true }

  const splitRecipe = createDefaultRecipe()
  splitRecipe.clean = { set: 'builtin:clean-default' }
  splitRecipe.split = {
    mode: 'every_n',
    n: 50,
    maxBytes: 1024 * 1024,
    level: 3,
    groupByVolume: false,
  }

  return [
    {
      schema: 'librikit/preset',
      version: 1,
      kind: 'rule',
      id: 'builtin:cn-chapter',
      nameKey: 'rules.builtin.cnChapter',
      builtin: true,
      enabled: true,
      order: 10,
      level: 'chapter',
      syntax: 'regex',
      pattern: '^[\\s　]{0,4}第[0-9零〇一二两三四五六七八九十百千万]{1,10}章.*$',
      example: '第一章 启程',
      maxTitleRunes: 80,
    },
    {
      schema: 'librikit/preset',
      version: 1,
      kind: 'rule',
      id: 'builtin:cn-hui',
      nameKey: 'rules.builtin.cnHui',
      builtin: true,
      enabled: true,
      order: 20,
      level: 'chapter',
      syntax: 'regex',
      pattern: '^[\\s　]{0,4}第[0-9零〇一二两三四五六七八九十百千万]{1,10}回.*$',
      example: '第三回 宴桃园豪杰三结义',
      maxTitleRunes: 80,
    },
    {
      schema: 'librikit/preset',
      version: 1,
      kind: 'rule',
      id: 'builtin:cn-volume',
      nameKey: 'rules.builtin.cnVolume',
      builtin: true,
      enabled: true,
      order: 30,
      level: 'volume',
      syntax: 'regex',
      pattern: '^[\\s　]{0,4}第[0-9零〇一二两三四五六七八九十百千万]{1,8}[卷集].*$',
      example: '第一卷 黑暗崛起',
      maxTitleRunes: 60,
    },
    {
      schema: 'librikit/preset',
      version: 1,
      kind: 'rule',
      id: 'builtin:en-chapter',
      nameKey: 'rules.builtin.enChapter',
      builtin: true,
      enabled: true,
      order: 90,
      level: 'chapter',
      syntax: 'regex',
      pattern: '^(?:Chapter|Chap\\.)\\s+(?:\\d+|[IVXLCDM]+).*$',
      example: 'CHAPTER IV. The Storm',
      maxTitleRunes: 100,
      ignoreCase: true,
    },
    {
      schema: 'librikit/preset',
      version: 1,
      kind: 'cleanset',
      id: 'builtin:clean-default',
      nameKey: 'presets.builtin.cleanDefault',
      builtin: true,
      enabled: true,
      order: 10,
      rules: defaultCleanRules,
    },
    {
      schema: 'librikit/preset',
      version: 1,
      kind: 'cleanset',
      id: 'builtin:clean-webnovel',
      nameKey: 'presets.builtin.cleanWebnovel',
      builtin: true,
      enabled: true,
      order: 20,
      rules: webnovelClean,
    },
    {
      schema: 'librikit/preset',
      version: 1,
      kind: 'cleanset',
      id: 'builtin:clean-ebook',
      nameKey: 'presets.builtin.cleanEbook',
      builtin: true,
      enabled: true,
      order: 30,
      rules: ebookClean,
    },
    {
      schema: 'librikit/preset',
      version: 1,
      kind: 'naming',
      id: 'builtin:naming-book',
      nameKey: 'presets.builtin.namingBook',
      builtin: true,
      enabled: true,
      order: 10,
      template: '{name}',
    },
    {
      schema: 'librikit/preset',
      version: 1,
      kind: 'naming',
      id: 'builtin:naming-chunk',
      nameKey: 'presets.builtin.namingChunk',
      builtin: true,
      enabled: true,
      order: 20,
      template: '{name}_{index}',
    },
    {
      schema: 'librikit/preset',
      version: 1,
      kind: 'naming',
      id: 'builtin:naming-chapter',
      nameKey: 'presets.builtin.namingChapter',
      builtin: true,
      enabled: true,
      order: 30,
      template: '{index}_{title}',
    },
    {
      schema: 'librikit/preset',
      version: 1,
      kind: 'naming',
      id: 'builtin:naming-volume-chapter',
      nameKey: 'presets.builtin.namingVolumeChapter',
      builtin: true,
      enabled: true,
      order: 35,
      template: '{index}_{volume}_{title}',
    },
    {
      schema: 'librikit/preset',
      version: 1,
      kind: 'naming',
      id: 'builtin:naming-range',
      nameKey: 'presets.builtin.namingRange',
      builtin: true,
      enabled: true,
      order: 40,
      template: '{index}_{title_range}',
    },
    {
      schema: 'librikit/preset',
      version: 1,
      kind: 'recipe',
      id: 'builtin:default',
      nameKey: 'presets.builtin.recipeDefault',
      builtin: true,
      enabled: true,
      order: 10,
      recognition: defRecipe.recognition,
      clean: defRecipe.clean,
      filter: defRecipe.filter,
      split: defRecipe.split,
      output: defRecipe.output,
    },
    {
      schema: 'librikit/preset',
      version: 1,
      kind: 'recipe',
      id: 'builtin:to-markdown',
      nameKey: 'presets.builtin.recipeToMarkdown',
      builtin: true,
      enabled: true,
      order: 20,
      recognition: mdRecipe.recognition,
      clean: mdRecipe.clean,
      filter: mdRecipe.filter,
      split: mdRecipe.split,
      output: mdRecipe.output,
    },
    {
      schema: 'librikit/preset',
      version: 1,
      kind: 'recipe',
      id: 'builtin:split-50',
      nameKey: 'presets.builtin.recipeSplit50',
      builtin: true,
      enabled: true,
      order: 30,
      recognition: splitRecipe.recognition,
      clean: splitRecipe.clean,
      filter: splitRecipe.filter,
      split: splitRecipe.split,
      output: splitRecipe.output,
    },
  ]
}
