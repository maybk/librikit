import { describe, expect, it } from 'vite-plus/test'
import {
  buildChapterDiagnosticBadgeMap,
  buildCleanRulesFromDefs,
  buildSplitBoundaryMap,
  canSplitChapterAtLine,
  checkMergeSelection,
  collectSuspiciousChapterIds,
  computeOutlineSummary,
  createDefaultRecipe,
  createPresetDraft,
  createSearchReplacementPreviewer,
  defaultNamingTemplateForSplit,
  filterActiveDiagnostics,
  findNextDiagnosticChapterId,
  groupDiagnostics,
  renderNamingExample,
  suggestSplitTitleFromLine,
  SUPPORTED_OUTPUT_ENCODINGS,
} from '@/domain/workbench'
import { formatDiagnosticDetail } from '@/presentation/diagnostics'
import { getRuleDisplayName } from '@/presentation/task'
import type { ChapterEntry, Diagnostic } from '@/types/workbench'
import { validateImportPayload, validatePresetDraft } from '@/validate/preset'
import { validateRecipeDraft } from '@/validate/recipe'

const sampleChapters: ChapterEntry[] = [
  {
    id: 'ch-1',
    kind: 'heading',
    title: 'Ch 1',
    level: 3,
    hasTitleLine: true,
    runes: 50,
    lines: 5,
    bytes: 120,
    contentSha256: 'aaa',
    confidence: 0.99,
    updatedAt: '2026-11-30T00:00:00Z',
  },
  {
    id: 'ch-2',
    kind: 'heading',
    title: 'Ch 2',
    level: 3,
    hasTitleLine: true,
    runes: 70,
    lines: 6,
    bytes: 160,
    contentSha256: 'bbb',
    confidence: 0.99,
    updatedAt: '2026-11-30T00:00:00Z',
  },
  {
    id: 'ch-3',
    kind: 'heading',
    title: 'Ch 3',
    level: 3,
    hasTitleLine: true,
    runes: 90,
    lines: 7,
    bytes: 200,
    contentSha256: 'ccc',
    confidence: 0.99,
    updatedAt: '2026-11-30T00:00:00Z',
  },
]

describe('workbench domain & validation', () => {
  it('renders naming template examples safely across placeholders and split-mode defaults', () => {
    expect(
      renderNamingExample('{name}_{index:3}_{title}', {
        name: 'Novel:1',
        index: 7,
        title: 'Part/A',
        format: 'md',
      }),
    ).toBe('Novel_1_007_Part_A.md')

    expect(defaultNamingTemplateForSplit('none')).toBe('{name}')
    expect(defaultNamingTemplateForSplit('size')).toBe('{name}_{index}')
    expect(defaultNamingTemplateForSplit('per_chapter')).toBe('{index}_{title}')
    expect(defaultNamingTemplateForSplit('smart')).toBe('{index}_{title_range}')
    expect(defaultNamingTemplateForSplit('every_n', { everyN: 50 })).toBe('{index}_{title_range}')
    expect(defaultNamingTemplateForSplit('every_n', { everyN: 1 })).toBe('{index}_{title}')
    expect(
      renderNamingExample('', {
        name: 'Book',
        index: 3,
        total: 120,
        title: 'Ch 3',
        volume: 'Vol 1',
        hasVolumes: true,
        splitMode: 'per_chapter',
        format: 'txt',
      }),
    ).toBe('003_Ch 3.txt')
    expect(
      renderNamingExample('', {
        name: 'Book',
        index: 3,
        total: 20,
        title: 'Ch 1',
        volume: 'Vol 2',
        volumeIndex: 2,
        volumeTotal: 2,
        splitMode: 'per_chapter',
        hasVolumes: true,
        groupByVolume: true,
        format: 'txt',
      }),
    ).toBe('02_Vol 2/003_Ch 1.txt')
    expect(
      renderNamingExample('{index}_{volume}_{title}', {
        index: 1,
        total: 20,
        title: 'Ch 1',
        format: 'txt',
      }),
    ).toBe('001_Ch 1.txt')
    expect(
      renderNamingExample('{index}_{total}_{last}_{date}', {
        index: 2,
        total: 8,
        last: 'Ending',
        format: 'txt',
      }),
    ).toMatch(/^002_8_Ending_\d{8}\.txt$/)
  })

  it('formats Go diagnostic params and source:markdown rule names cleanly', () => {
    const gapText = formatDiagnosticDetail({
      code: 'outline.ordinal_gap',
      severity: 'warning',
      line: 10,
      params: { after: 'Ch 2', before: 'Ch 4', missing: '3' },
    })
    expect(gapText).toContain('Ch 2')
    expect(gapText).toContain('Ch 4')
    expect(gapText).toContain('3')
    expect(gapText).not.toContain('{prev}')

    const reorderText = formatDiagnosticDetail({
      code: 'outline.ordinal_reorder',
      severity: 'warning',
      line: 12,
      params: { from: '4', to: '3' },
    })
    expect(reorderText).toContain('4')
    expect(reorderText).toContain('3')
    expect(reorderText).not.toContain('{current}')

    expect(getRuleDisplayName('source:markdown')).not.toBe('source:markdown')
  })

  it('groups diagnostics by code, navigates J/K, and collects suspicious chapters', () => {
    const diags: Diagnostic[] = [
      { code: 'outline.ordinal_gap', severity: 'warning', nodeId: 'ch-2', line: 0 },
      { code: 'outline.suspicious_title', severity: 'warning', nodeId: 'ch-3', line: 0 },
      { code: 'outline.ordinal_gap', severity: 'warning', nodeId: 'ch-3', line: 0 },
    ]
    const groups = groupDiagnostics(diags, new Set())
    expect(groups.map((g) => g.code)).toEqual(['outline.ordinal_gap', 'outline.suspicious_title'])
    expect(filterActiveDiagnostics(diags, new Set(['outline.ordinal_gap']))).toHaveLength(1)
    expect(findNextDiagnosticChapterId(sampleChapters, diags, 'ch-1', 1)).toBe('ch-2')
    expect(findNextDiagnosticChapterId(sampleChapters, diags, 'ch-2', 1)).toBe('ch-3')
    expect(findNextDiagnosticChapterId(sampleChapters, diags, 'ch-2', -1)).toBe('ch-3')
    expect(collectSuspiciousChapterIds(diags)).toEqual(['ch-3'])

    const badgeMap = buildChapterDiagnosticBadgeMap([
      { code: 'outline.info', severity: 'info', nodeId: 'ch-1', line: 0 },
      { code: 'outline.warn', severity: 'warning', nodeId: 'ch-2', line: 0 },
      { code: 'outline.err', severity: 'error', nodeId: 'ch-2', line: 1 },
      { code: 'outline.global', severity: 'error', line: 0 },
    ])
    expect(badgeMap.get('ch-1')).toEqual({ severity: 'info', codes: ['outline.info'] })
    expect(badgeMap.get('ch-2')).toEqual({
      severity: 'error',
      codes: ['outline.warn', 'outline.err'],
    })
    expect(badgeMap.size).toBe(2)
  })

  it('validates recipe and preset drafts accurately', () => {
    const rec = createDefaultRecipe()
    expect(validateRecipeDraft(rec)).toBeNull()
    expect(SUPPORTED_OUTPUT_ENCODINGS).toContain('UTF-8 BOM')

    rec.recognition = { mode: 'manual', rules: [], custom: null }
    expect(validateRecipeDraft(rec)).toBe('manualRecognitionEmpty')

    const filterRec = createDefaultRecipe()
    filterRec.filter = {
      operator: 'AND',
      conditions: [{ match: 'contains', scope: 'title', keyword: 'a'.repeat(257) }],
    }
    expect(validateRecipeDraft(filterRec)).toBe('filterKeywordTooLong')

    filterRec.filter = {
      operator: 'OR',
      conditions: Array.from({ length: 33 }, (_, i) => ({
        match: 'contains' as const,
        scope: 'title' as const,
        keyword: `k${i}`,
      })),
    }
    expect(validateRecipeDraft(filterRec)).toBe('tooManyFilterConditions')

    const outRec = createDefaultRecipe()
    outRec.output.location = { mode: 'custom', path: '' }
    expect(validateRecipeDraft(outRec)).toBe('missingCustomOutputDir')

    expect(
      validatePresetDraft({
        schema: 'librikit/preset',
        version: 1,
        kind: 'rule',
        id: '',
        name: '',
        enabled: true,
        pattern: '^Ch',
      }),
    ).toBe('nameRequired')
    expect(validateImportPayload('{invalid')).toBe('invalidJson')
    expect(validateImportPayload('[]')).toBeNull()
  })

  it('builds preset drafts from backend builtin sources without drift', () => {
    const cleanRules = buildCleanRulesFromDefs([
      {
        id: 'builtin:ad-lines',
        nameKey: 'clean.builtin.adLines',
        defaultEnabled: false,
        defaultParams: { keywords: ['foo'] },
      },
    ])
    const cleanDraft = createPresetDraft('cleanset', {
      defaultCleanSet: {
        schema: 'librikit/preset',
        version: 1,
        kind: 'cleanset',
        id: 'builtin:clean-default',
        builtin: true,
        enabled: true,
        rules: cleanRules,
      },
    })
    expect(cleanDraft.rules).toEqual(cleanRules)
    expect(cleanDraft.rules).not.toBe(cleanRules)

    const namingDraft = createPresetDraft('naming')
    expect(namingDraft.template).toBe('{name}_{index}')

    const recipeDraft = createPresetDraft('recipe', {
      defaultRecipePreset: {
        schema: 'librikit/preset',
        version: 1,
        kind: 'recipe',
        id: 'builtin:default',
        builtin: true,
        enabled: true,
        clean: { set: 'builtin:clean-default' },
      },
    })
    expect(recipeDraft.clean).toEqual({ set: 'builtin:clean-default' })
  })

  it('computes outline summary, split boundaries, and adjacent merge selection checks', () => {
    expect(computeOutlineSummary(sampleChapters)).toEqual({
      totalChapters: 3,
      totalRunes: 210,
      averageRunes: 70,
    })

    const boundaries = buildSplitBoundaryMap({
      outputRoot: '/out',
      outputDir: '/out/book',
      totalBytes: 2048,
      files: [
        {
          index: 1,
          fileName: '001_Ch1.txt',
          estimatedLen: 1024,
          chapters: 2,
          nodeIds: ['ch-1', 'ch-2'],
        },
        {
          index: 2,
          fileName: '002_Ch3.txt',
          estimatedLen: 1024,
          chapters: 1,
          nodeIds: ['ch-3'],
        },
      ],
    })
    expect(boundaries.get('ch-1')?.isFirstInFile).toBe(true)
    expect(boundaries.get('ch-2')?.isFirstInFile).toBe(false)
    expect(boundaries.get('ch-3')?.fileIndex).toBe(2)

    expect(checkMergeSelection(sampleChapters, ['ch-1', 'ch-3'])).toMatchObject({
      canMerge: false,
      reason: 'nonAdjacent',
    })
    expect(checkMergeSelection(sampleChapters, ['ch-2', 'ch-1'])).toEqual({
      canMerge: true,
      reason: null,
      orderedChapterIds: ['ch-1', 'ch-2'],
    })
    expect(suggestSplitTitleFromLine('   Chapter   9   Final  ', 'Fallback')).toBe(
      'Chapter 9 Final',
    )
    expect(suggestSplitTitleFromLine('   ', 'Fallback')).toBe('Fallback')
    expect(canSplitChapterAtLine(0, 0, true)).toBe(false)
    expect(canSplitChapterAtLine(0, 3, true)).toBe(true)
    expect(canSplitChapterAtLine(0, 3, false)).toBe(false)
    expect(canSplitChapterAtLine(1, 3, false)).toBe(true)
    expect(canSplitChapterAtLine(3, 3, true)).toBe(false)
  })

  it('precompiles search replacement previewers for literal and regex templates', () => {
    expect(createSearchReplacementPreviewer('', 'x', false, false)).toBeNull()
    expect(createSearchReplacementPreviewer('(', 'x', false, true)).toBeNull()

    const literal = createSearchReplacementPreviewer('foo', '$1bar', false, false)
    expect(literal?.('FOO')).toBe('$1bar')

    const regex = createSearchReplacementPreviewer(
      '(清溪)(?<tail>宗)',
      '$1门-${tail}-$$',
      false,
      true,
    )
    expect(regex?.('清溪宗')).toBe('清溪门-宗-$')
  })
})
