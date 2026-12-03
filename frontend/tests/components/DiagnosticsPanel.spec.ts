import { mount } from '@vue/test-utils'
import { describe, expect, it } from 'vite-plus/test'
import DiagnosticsPanel from '@/components/workbench/DiagnosticsPanel.vue'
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
})
