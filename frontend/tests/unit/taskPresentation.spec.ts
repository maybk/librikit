import { afterEach, describe, expect, it } from 'vite-plus/test'
import { setAppLanguage } from '@/lib/i18n'
import { formatDiagnosticActionLabel, formatDiagnosticDetail } from '@/presentation/diagnostics'
import {
  getCleanRuleDisplayName,
  getHeadingLevelLabel,
  getRuleDisplayName,
  getSplitModeLabel,
} from '@/presentation/task'

describe('presentation: task & diagnostics localization', () => {
  afterEach(() => {
    setAppLanguage('zh-CN')
  })

  it('localizes all split modes in zh-CN and en-US instead of returning raw enum keys', () => {
    setAppLanguage('zh-CN')
    expect(getSplitModeLabel('none')).toBe('不切分')
    expect(getSplitModeLabel('size')).toBe('按体积')
    expect(getSplitModeLabel('smart')).toBe('智能按章')
    expect(getSplitModeLabel('per_chapter')).toBe('逐章/卷')
    expect(getSplitModeLabel('every_n')).toBe('每 N 章')
    expect(getSplitModeLabel(undefined)).toBe('—')

    setAppLanguage('en-US')
    expect(getSplitModeLabel('per_chapter')).toBe('Per Chapter')
    expect(getSplitModeLabel('every_n')).toBe('Every N')
  })

  it('localizes heading levels and interpolates them into outline.level_jump diagnostics', () => {
    setAppLanguage('zh-CN')
    expect(getHeadingLevelLabel('part')).toBe('部 / 篇')
    expect(getHeadingLevelLabel('section')).toBe('节')
    expect(getHeadingLevelLabel(2)).toBe('卷 / 集')

    const detailZh = formatDiagnosticDetail({
      code: 'outline.level_jump',
      severity: 'info',
      scope: 'chapter',
      source: 'diagnose',
      nodeId: 'ch-2',
      line: -1,
      params: { from: 'part', to: 'section' },
    })
    expect(detailZh).toContain('部 / 篇')
    expect(detailZh).toContain('节')
    expect(detailZh).not.toContain('part')
    expect(detailZh).not.toContain('section')

    setAppLanguage('en-US')
    const detailEn = formatDiagnosticDetail({
      code: 'outline.level_jump',
      severity: 'info',
      scope: 'chapter',
      source: 'diagnose',
      nodeId: 'ch-2',
      line: -1,
      params: { from: 'part', to: 'section' },
    })
    expect(detailEn).toContain('Part')
    expect(detailEn).toContain('Section')
  })

  it('resolves user recognition rule presets in rule names and diagnostics instead of raw UUIDs', () => {
    const rules = [
      { id: 'user:0195-rule-uuid', name: '古籍回目规则' },
      { id: 'builtin:cn-chapter', nameKey: 'rules.builtin.cnChapter' },
    ]
    expect(getRuleDisplayName('user:0195-rule-uuid', rules)).toBe('古籍回目规则')
    expect(getRuleDisplayName('builtin:cn-chapter', rules)).toBe('中文章节（第X章）')

    const detail = formatDiagnosticDetail(
      {
        code: 'outline.low_structure_score',
        severity: 'warning',
        scope: 'book',
        source: 'diagnose',
        line: -1,
        params: { rule: 'user:0195-rule-uuid', score: '0.42' },
      },
      rules,
    )
    expect(detail).toContain('古籍回目规则')
    expect(detail).not.toContain('user:0195-rule-uuid')

    const actionLabel = formatDiagnosticActionLabel(
      { kind: 'switch_rule', ruleId: 'user:0195-rule-uuid' },
      rules,
    )
    expect(actionLabel).toContain('古籍回目规则')
    expect(actionLabel).not.toContain('user:0195-rule-uuid')
  })

  it('resolves builtin and custom clean rule samples from structured sample metadata', () => {
    expect(getCleanRuleDisplayName({ ruleId: 'builtin:zero-width' })).toBe('清除零宽与不可见字符')
    expect(
      getCleanRuleDisplayName({
        ruleId: 'user-clean-12345',
        ruleKind: 'replace',
        rulePattern: '求月票',
      }),
    ).toBe('文本替换 · 求月票')
    expect(
      getCleanRuleDisplayName({
        ruleId: 'user:1',
        ruleKind: 'delete-line',
        rulePattern: '本站最新域名',
      }),
    ).toBe('删除匹配行 · 本站最新域名')
    expect(
      getCleanRuleDisplayName({
        ruleId: 'user:2',
        ruleKind: 'delete-block',
        rulePattern: '=== 广告开始 ===',
      }),
    ).toBe('删除块区 · === 广告开始 ===')
    expect(getCleanRuleDisplayName({ ruleId: 'user-clean-99999' })).toBe('自定义规则')
  })
})
