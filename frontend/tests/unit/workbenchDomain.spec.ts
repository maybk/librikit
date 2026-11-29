import { describe, expect, it } from 'vite-plus/test'
import {
  buildCleanRulesFromDefs,
  buildMergeDispositionUpdates,
  buildMergedHostMap,
  buildNodeSeverityMap,
  buildSplitBoundaryMap,
  checkMergeSelection,
  collectSuspiciousNodeIds,
  computeOutlineSummary,
  createDefaultRecipe,
  createPresetDraft,
  defaultNamingTemplateForSplit,
  findNextDiagnosticNodeId,
  groupDiagnostics,
  renderNamingExample,
  suggestSplitTitleFromLine,
  SUPPORTED_OUTPUT_ENCODINGS,
  validateDispositions,
} from '@/domain/workbench'
import { formatDiagnosticDetail } from '@/presentation/diagnostics'
import { getRuleDisplayName } from '@/presentation/task'
import type { Diagnostic, OutlineNode } from '@/types/workbench'
import { validateImportPayload, validatePresetDraft } from '@/validate/preset'
import { validateRecipeDraft } from '@/validate/recipe'

const sampleNodes: OutlineNode[] = [
  {
    id: 'n1',
    kind: 'heading',
    title: { raw: 'Ch 1', display: 'Ch 1', line: 0 },
    level: 3,
    range: { startLine: 0, endLine: 10, start: 0, end: 100 },
    runes: 50,
    confidence: 0.99,
    disposition: 'include',
  },
  {
    id: 'n2',
    kind: 'heading',
    title: { raw: 'Ch 2', display: 'Ch 2', line: 11 },
    level: 3,
    range: { startLine: 11, endLine: 20, start: 100, end: 200 },
    runes: 50,
    confidence: 0.99,
    disposition: 'include',
  },
  {
    id: 'n3',
    kind: 'heading',
    title: { raw: 'Ch 3', display: 'Ch 3', line: 21 },
    level: 3,
    range: { startLine: 21, endLine: 30, start: 200, end: 300 },
    runes: 50,
    confidence: 0.99,
    disposition: 'include',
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

  it('detects all dangling attach and conflict disposition states', () => {
    expect(validateDispositions(sampleNodes, {})).toBeNull()
    expect(validateDispositions(sampleNodes, { n1: { disposition: 'attach_previous' } })).toBe(
      'danglingAttachPrevious',
    )
    expect(
      validateDispositions(sampleNodes, {
        n1: { disposition: 'exclude' },
        n2: { disposition: 'attach_previous' },
      }),
    ).toBe('danglingAttachPrevious')
    expect(validateDispositions(sampleNodes, { n3: { disposition: 'attach_next' } })).toBe(
      'danglingAttachNext',
    )
    expect(
      validateDispositions(sampleNodes, {
        n1: { disposition: 'attach_next' },
        n2: { disposition: 'exclude' },
      }),
    ).toBe('danglingAttachNext')
    expect(
      validateDispositions(sampleNodes, {
        n1: { disposition: 'attach_next' },
        n2: { disposition: 'attach_previous' },
      }),
    ).toBe('danglingAttachConflict')
    expect(
      validateDispositions(sampleNodes, {
        n1: { disposition: 'exclude' },
        n2: { disposition: 'exclude' },
        n3: { disposition: 'exclude' },
      }),
    ).toBe('noIncludedNodes')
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

  it('groups diagnostics by code, navigates J/K, and collects suspicious nodes', () => {
    const diags: Diagnostic[] = [
      { code: 'outline.ordinal_gap', severity: 'warning', nodeId: 'n2', line: 11 },
      { code: 'outline.suspicious_title', severity: 'warning', nodeId: 'n3', line: 21 },
      { code: 'outline.ordinal_gap', severity: 'warning', nodeId: 'n3', line: 21 },
    ]
    const groups = groupDiagnostics(diags, new Set())
    expect(groups.map((g) => g.code)).toEqual(['outline.ordinal_gap', 'outline.suspicious_title'])
    expect(findNextDiagnosticNodeId(sampleNodes, diags, 'n1', 1)).toBe('n2')
    expect(findNextDiagnosticNodeId(sampleNodes, diags, 'n2', 1)).toBe('n3')
    expect(findNextDiagnosticNodeId(sampleNodes, diags, 'n2', -1)).toBe('n3')
    expect(collectSuspiciousNodeIds(diags)).toEqual(['n3'])

    const severityMap = buildNodeSeverityMap([
      { code: 'outline.info', severity: 'info', nodeId: 'n1', line: 1 },
      { code: 'outline.warn', severity: 'warning', nodeId: 'n2', line: 11 },
      { code: 'outline.err', severity: 'error', nodeId: 'n2', line: 12 },
      { code: 'outline.global', severity: 'error', line: 0 },
    ])
    expect(severityMap.get('n1')).toBe('info')
    expect(severityMap.get('n2')).toBe('error')
    expect(severityMap.size).toBe(2)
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

  it('computes outline summary, merged host metadata, split boundaries, and adjacent merge updates', () => {
    const summary = computeOutlineSummary(sampleNodes, {
      n2: { disposition: 'attach_previous' },
      n3: { disposition: 'exclude' },
    })
    expect(summary).toEqual({
      totalNodes: 3,
      includedChapters: 1,
      totalRunes: 100,
      averageRunes: 100,
    })

    const mergedHosts = buildMergedHostMap(sampleNodes, {
      n2: { disposition: 'attach_previous' },
    })
    expect(mergedHosts.get('n1')).toEqual({
      attachedCount: 1,
      totalRunes: 100,
      sourceNodeIds: ['n1', 'n2'],
    })
    expect(mergedHosts.has('n3')).toBe(false)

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
          nodeIds: ['n1', 'n2'],
        },
        { index: 2, fileName: '002_Ch3.txt', estimatedLen: 1024, chapters: 1, nodeIds: ['n3'] },
      ],
    })
    expect(boundaries.get('n1')?.isFirstInFile).toBe(true)
    expect(boundaries.get('n2')?.isFirstInFile).toBe(false)
    expect(boundaries.get('n3')?.fileIndex).toBe(2)

    expect(checkMergeSelection(sampleNodes, ['n1', 'n3'])).toMatchObject({
      canMerge: false,
      reason: 'nonAdjacent',
    })
    expect(buildMergeDispositionUpdates(sampleNodes, ['n1', 'n3'])).toBeNull()
    expect(buildMergeDispositionUpdates(sampleNodes, ['n2', 'n1'])).toEqual({
      n1: 'include',
      n2: 'attach_previous',
    })
    expect(suggestSplitTitleFromLine('   Chapter   9   Final  ', 'Fallback')).toBe(
      'Chapter 9 Final',
    )
    expect(suggestSplitTitleFromLine('   ', 'Fallback')).toBe('Fallback')
  })
})
