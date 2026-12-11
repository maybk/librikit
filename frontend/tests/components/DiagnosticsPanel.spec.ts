import { ref } from 'vue'
import { mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vite-plus/test'
import DiagnosticsPanel from '@/components/workbench/DiagnosticsPanel.vue'
import { useWorkbenchDiagnosticActions } from '@/composables/useWorkbenchDiagnosticActions'
import type { ChapterEntry, Diagnostic } from '@/types/workbench'

function makeChapter(index: number, overrides: Partial<ChapterEntry> = {}): ChapterEntry {
  return {
    id: `ch-${index}`,
    kind: 'heading',
    level: 3,
    title: `第${index}章 章节标题`,
    hasTitleLine: true,
    runes: 200,
    lines: 8,
    bytes: 512,
    contentSha256: `sha-${index}`,
    confidence: 1,
    updatedAt: '2026-12-01T00:00:00Z',
    ...overrides,
  }
}

describe('DiagnosticsPanel', () => {
  it('displays chapter titles and positions, keeps global diagnostics non-clickable, and emits null line for chapter-level issues', async () => {
    const rawFrontId = '01a22cc5-d85e-7306-9339-c158538c4570'
    const chapters: ChapterEntry[] = [
      makeChapter(1, { id: rawFrontId, kind: 'front_matter', title: '', hasTitleLine: false }),
      makeChapter(2, { title: '第二章 空目录', runes: 6, lines: 0, bytes: 0 }),
      makeChapter(3, { title: '第三章 正文' }),
    ]
    const diagnostics: Diagnostic[] = [
      {
        code: 'textio.low_confidence',
        severity: 'warning',
        line: -1,
        params: { charset: 'GB18030', confidence: '0.62' },
      },
      {
        code: 'outline.tiny_chapter',
        severity: 'info',
        nodeId: chapters[1]!.id,
        line: -1,
        params: { runes: '0' },
      },
      {
        code: 'outline.tiny_chapter',
        severity: 'info',
        nodeId: rawFrontId,
        line: -1,
        params: { runes: '12' },
      },
      {
        code: 'clean.mojibake_line',
        severity: 'warning',
        nodeId: chapters[2]!.id,
        line: 4,
        params: { score: '0.91' },
      },
    ]

    const wrapper = mount(DiagnosticsPanel, {
      props: {
        diagnostics,
        ignoredCodes: [],
        chapters,
        selectedChapterId: chapters[1]!.id,
      },
    })

    // Group count beside the sans-serif badge keeps tabular-nums without font-mono baseline drift.
    const groupCount = wrapper.get('[data-testid="diagnostic-group-count-outline.tiny_chapter"]')
    expect(groupCount.classes()).toContain('tabular-nums')
    expect(groupCount.classes()).not.toContain('font-mono')

    // Global diagnostic renders as static element, not a clickable button.
    const staticGlobal = wrapper.find('[data-testid="diagnostic-static-textio.low_confidence-0"]')
    expect(staticGlobal.exists()).toBe(true)
    expect(staticGlobal.element.tagName).toBe('DIV')

    // Chapter-level diagnostic displays chapter label + #2 position, never raw line 0, and emits line=null.
    const tinyBtn = wrapper.find('[data-testid="diagnostic-item-outline.tiny_chapter-0"]')
    expect(tinyBtn.exists()).toBe(true)
    expect(tinyBtn.text()).toContain('第二章 空目录')
    expect(tinyBtn.text()).toContain('#2')
    expect(tinyBtn.text()).not.toContain('第 0 行')
    await tinyBtn.trigger('click')
    expect(wrapper.emitted('jump-chapter')?.[0]).toEqual([chapters[1]!.id, null])

    // Untitled front_matter never leaks its raw UUID.
    const frontBtn = wrapper.find('[data-testid="diagnostic-item-outline.tiny_chapter-1"]')
    expect(frontBtn.text()).toContain('前言')
    expect(frontBtn.text()).not.toContain(rawFrontId)

    // In-chapter line diagnostic shows 1-based line tag and emits 0-based line number.
    const lineBtn = wrapper.find('[data-testid="diagnostic-item-clean.mojibake_line-0"]')
    expect(lineBtn.text()).toContain('第 5 行')
    expect(lineBtn.text()).toContain('#3')
    await lineBtn.trigger('click')
    expect(wrapper.emitted('jump-chapter')?.[1]).toEqual([chapters[2]!.id, 4])
  })

  it('expands/collapses groups with more than 8 items and offers restore for ignored categories', async () => {
    const chapters = Array.from({ length: 12 }, (_, idx) => makeChapter(idx + 1))
    const diagnostics: Diagnostic[] = chapters.map((ch) => ({
      code: 'outline.tiny_chapter',
      severity: 'info',
      nodeId: ch.id,
      line: -1,
      params: { runes: '0' },
    }))

    const wrapper = mount(DiagnosticsPanel, {
      props: {
        diagnostics,
        ignoredCodes: ['outline.duplicate_title'],
        chapters,
        selectedChapterId: null,
      },
    })

    expect(wrapper.findAll('[data-testid^="diagnostic-item-outline.tiny_chapter-"]')).toHaveLength(
      8,
    )
    const toggleBtn = wrapper.find('[data-testid="diagnostics-toggle-expand-outline.tiny_chapter"]')
    expect(toggleBtn.exists()).toBe(true)
    expect(toggleBtn.text()).toContain('4')

    await toggleBtn.trigger('click')
    expect(wrapper.findAll('[data-testid^="diagnostic-item-outline.tiny_chapter-"]')).toHaveLength(
      12,
    )

    await toggleBtn.trigger('click')
    expect(wrapper.findAll('[data-testid^="diagnostic-item-outline.tiny_chapter-"]')).toHaveLength(
      8,
    )

    const restoreBtn = wrapper.find('[data-testid="diagnostics-restore-ignored"]')
    expect(restoreBtn.exists()).toBe(true)
    expect(restoreBtn.text()).toContain('1')
    await restoreBtn.trigger('click')
    expect(wrapper.emitted('restore-ignored')).toHaveLength(1)

    await wrapper.setProps({ ignoredCodes: ['outline.tiny_chapter'] })
    expect(wrapper.text()).toContain('当前告警已全部忽略')
  })

  it('renders book-level grouping, oversized ratio details, candidate line jump/split, and declarative actions', async () => {
    const chapters: ChapterEntry[] = [
      makeChapter(1, { title: '第01章 启程', runes: 42514, lines: 1200 }),
      makeChapter(2, { title: '第02章 误判正文', runes: 200, lines: 5 }),
    ]
    const diagnostics: Diagnostic[] = [
      {
        code: 'outline.oversized',
        severity: 'warning',
        scope: 'chapter',
        source: 'diagnose',
        nodeId: chapters[0]!.id,
        line: 350,
        params: { runes: '42514', median: '3000', ratio: '14.2', candidateCount: '1' },
        candidates: [{ line: 350, text: '第二卷 暗流涌动', ruleId: 'builtin:cn-volume' }],
        actions: [{ kind: 'split_at_line', line: 350, title: '第二卷 暗流涌动', level: 2 }],
      },
      {
        code: 'outline.sparse_headings',
        severity: 'warning',
        scope: 'book',
        source: 'diagnose',
        line: -1,
        params: { chapters: '2', avgRunes: '28531', largeRatio: '100%' },
        actions: [
          { kind: 'switch_rule', ruleId: 'builtin:cn-number-title' },
          { kind: 'open_recognition' },
        ],
      },
      {
        code: 'outline.duplicate_ordinal',
        severity: 'warning',
        scope: 'chapter',
        source: 'diagnose',
        nodeId: chapters[1]!.id,
        line: -1,
        params: { ordinal: '2', prevTitle: '第01章 启程', title: '第02章 误判正文' },
        actions: [{ kind: 'attach_previous' }, { kind: 'delete_chapter' }],
      },
    ]

    const wrapper = mount(DiagnosticsPanel, {
      props: {
        diagnostics,
        ignoredCodes: [],
        chapters,
        selectedChapterId: chapters[0]!.id,
      },
    })

    // Book-level sparse_headings group renders before chapter-level groups.
    const counts = wrapper.findAll('[data-testid^="diagnostic-group-count-"]')
    expect(counts[0]?.attributes('data-testid')).toBe(
      'diagnostic-group-count-outline.sparse_headings',
    )

    // Oversized detail shows median ratio and candidate row supports jump + level-aware split.
    expect(wrapper.text()).toContain('14.2')
    const candJump = wrapper.get('[data-testid="diagnostic-candidate-jump-outline.oversized-0-0"]')
    expect(candJump.text()).toContain('第 351 行')
    expect(candJump.text()).toContain('第二卷 暗流涌动')
    await candJump.trigger('click')
    expect(wrapper.emitted('jump-chapter')?.[0]).toEqual([chapters[0]!.id, 350])

    const candSplit = wrapper.get(
      '[data-testid="diagnostic-candidate-split-outline.oversized-0-0"]',
    )
    await candSplit.trigger('click')
    expect(wrapper.emitted('split-candidate')?.[0]).toEqual([
      chapters[0]!.id,
      350,
      '第二卷 暗流涌动',
      2,
    ])

    // Declarative book/chapter actions emit structured events.
    await wrapper
      .get('[data-testid="diagnostic-action-outline.sparse_headings-0-switch_rule"]')
      .trigger('click')
    expect(wrapper.emitted('switch-rule')?.[0]).toEqual(['builtin:cn-number-title'])

    await wrapper
      .get('[data-testid="diagnostic-action-outline.sparse_headings-0-open_recognition"]')
      .trigger('click')
    expect(wrapper.emitted('open-recognition')).toHaveLength(1)

    await wrapper
      .get('[data-testid="diagnostic-action-outline.duplicate_ordinal-0-attach_previous"]')
      .trigger('click')
    expect(wrapper.emitted('attach-chapter')?.[0]).toEqual([chapters[1]!.id])

    await wrapper
      .get('[data-testid="diagnostic-action-outline.duplicate_ordinal-0-delete_chapter"]')
      .trigger('click')
    expect(wrapper.emitted('delete-chapters')?.[0]).toEqual([[chapters[1]!.id]])
  })

  it('supports batch TOC cluster deletion and enforces last-chapter protection', async () => {
    const chapters = Array.from({ length: 6 }, (_, idx) => makeChapter(idx + 1))
    const tocIds = chapters.slice(0, 5).map((ch) => ch.id)
    const wrapper = mount(DiagnosticsPanel, {
      props: {
        chapters,
        ignoredCodes: [],
        diagnostics: [
          {
            code: 'outline.toc_cluster',
            severity: 'warning',
            scope: 'chapter',
            source: 'diagnose',
            nodeId: tocIds[0],
            line: -1,
            params: { count: '5', firstTitle: chapters[0]!.title, lastTitle: chapters[4]!.title },
            actions: [{ kind: 'delete_chapter', chapterIds: tocIds }],
          },
        ],
      },
    })

    const batchDeleteBtn = wrapper.get(
      '[data-testid="diagnostic-action-outline.toc_cluster-0-delete_chapter"]',
    )
    expect(batchDeleteBtn.text()).toContain('5')
    await batchDeleteBtn.trigger('click')
    expect(wrapper.emitted('delete-chapters')?.[0]).toEqual([tocIds])

    // When only 1 chapter exists, delete_chapter action is hidden for last-chapter safety.
    const singleWrapper = mount(DiagnosticsPanel, {
      props: {
        chapters: [chapters[0]!],
        ignoredCodes: [],
        diagnostics: [
          {
            code: 'outline.tiny_chapter',
            severity: 'info',
            scope: 'chapter',
            source: 'diagnose',
            nodeId: chapters[0]!.id,
            line: -1,
            params: { runes: '0' },
            actions: [{ kind: 'delete_chapter' }],
          },
        ],
      },
    })
    expect(
      singleWrapper
        .find('[data-testid="diagnostic-action-outline.tiny_chapter-0-delete_chapter"]')
        .exists(),
    ).toBe(false)
  })

  it('serializes diagnostic quick fixes with single-flight mutex and exposes immediate busy state', async () => {
    const chapters = [makeChapter(1), makeChapter(2), makeChapter(3)]
    let resolveFirstAttach!: (ok: boolean) => void
    const attachChapter = vi.fn(
      () =>
        new Promise<boolean>((resolve) => {
          resolveFirstAttach = resolve
        }),
    )
    const splitChapter = vi.fn(async () => true)
    const actions = useWorkbenchDiagnosticActions({
      activeBook: () => null,
      activeBookId: () => 'book-1',
      selectedChapterId: () => 'ch-1',
      chapters: () => chapters,
      jumpToChapterLine: vi.fn(),
      splitChapter,
      attachChapter,
      deleteChapters: vi.fn(async () => true),
      requestReRecognize: vi.fn(async () => {}),
      openRecognitionStep: vi.fn(),
      isBusy: ref(false),
    })

    expect(actions.isDiagnosticBusy.value).toBe(false)
    const firstRun = actions.handleAttachSuspicious(['ch-2', 'ch-3'])
    expect(actions.isDiagnosticBusy.value).toBe(true)
    expect(attachChapter).toHaveBeenCalledTimes(1)
    expect(attachChapter).toHaveBeenCalledWith('ch-3', 'previous')

    // 并发双击或穿插其他诊断修复动作必须被单飞锁拦截，避免竞态修改位移中的章节。
    await actions.handleAttachSuspicious(['ch-2'])
    await actions.handleSplitCandidate('ch-1', 5, '第二章', 3)
    expect(attachChapter).toHaveBeenCalledTimes(1)
    expect(splitChapter).not.toHaveBeenCalled()

    resolveFirstAttach(false)
    await firstRun
    expect(actions.isDiagnosticBusy.value).toBe(false)

    await actions.handleSplitCandidate('ch-1', 5, '第二章', 3)
    expect(splitChapter).toHaveBeenCalledTimes(1)
  })

  it('localizes level_jump params and resolves user rule preset names in diagnostics', () => {
    const chapters = [makeChapter(1), makeChapter(2)]
    const wrapper = mount(DiagnosticsPanel, {
      props: {
        chapters,
        ignoredCodes: [],
        rules: [{ id: 'user:custom-rule-uuid', name: '古风回目规则' }],
        diagnostics: [
          {
            code: 'outline.level_jump',
            severity: 'info',
            scope: 'chapter',
            source: 'diagnose',
            nodeId: chapters[1]!.id,
            line: -1,
            params: { from: 'part', to: 'section' },
          },
          {
            code: 'outline.low_structure_score',
            severity: 'warning',
            scope: 'book',
            source: 'diagnose',
            line: -1,
            params: { rule: 'user:custom-rule-uuid', score: '0.45' },
            actions: [{ kind: 'switch_rule', ruleId: 'user:custom-rule-uuid' }],
          },
        ],
      },
    })

    const text = wrapper.text()
    expect(text).toContain('部 / 篇')
    expect(text).toContain('节')
    expect(text).not.toContain('part')
    expect(text).not.toContain('section')
    expect(text).toContain('古风回目规则')
    expect(text).not.toContain('user:custom-rule-uuid')
  })
})
