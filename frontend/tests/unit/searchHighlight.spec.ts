import { describe, expect, it } from 'vite-plus/test'
import {
  buildSearchMatchKey,
  createLiteralSearchMatcher,
  findLiteralMatchesInChapter,
  groupHighlightSpansByLine,
  splitHighlightSegments,
  splitHighlightSegmentsBySpans,
} from '@/domain/workbench'

describe('searchHighlight domain helpers', () => {
  it('matches literals with case sensitivity and Unicode length-changing characters', () => {
    const ci = createLiteralSearchMatcher('hero', false)
    expect(ci.findAllSpans('Hero and hero')).toEqual([
      [0, 4],
      [9, 13],
    ])

    const cs = createLiteralSearchMatcher('hero', true)
    expect(cs.findAllSpans('Hero and hero')).toEqual([[9, 13]])

    // 土耳其语大写 İ 小写化后 UTF-16 长度变化（1→2），字面量回退仍须返回原字符串精确偏移而非偏移 +1。
    const uni = createLiteralSearchMatcher('star', false)
    expect(uni.findAllSpans('İSTANBUL star')).toEqual([[9, 13]])
  })

  it('finds literal chapter title and body matches with exact spans and truncation guard', () => {
    const matcher = createLiteralSearchMatcher('星辰', false)

    const full = findLiteralMatchesInChapter(
      '第一章 星辰启程',
      true,
      ['星辰照耀星辰路', '无匹配行', '再见星辰'],
      0,
      matcher,
    )
    expect(full.truncated).toBe(false)
    expect(full.matches).toEqual([
      { line: -1, matchCol: 0, inTitle: true, start: 4, end: 6 },
      { line: 0, matchCol: 0, start: 0, end: 2 },
      { line: 0, matchCol: 1, start: 4, end: 6 },
      { line: 2, matchCol: 0, start: 2, end: 4 },
    ])

    const syntheticTitle = findLiteralMatchesInChapter(
      '星辰占位名',
      false,
      ['星辰正文'],
      0,
      matcher,
    )
    expect(syntheticTitle.matches).toEqual([{ line: 0, matchCol: 0, start: 0, end: 2 }])

    const capped = findLiteralMatchesInChapter('第一章 星辰', true, ['星辰星辰星辰'], 0, matcher, 2)
    expect(capped.truncated).toBe(true)
    expect(capped.matches).toHaveLength(2)
  })

  it('splits highlight segments from literal matcher and precomputed backend spans with offsetShift', () => {
    const matcher = createLiteralSearchMatcher('ab', false)
    expect(splitHighlightSegments('xxAByyabzz', matcher, 1)).toEqual([
      { text: 'xx', matched: false, active: false },
      { text: 'AB', matched: true, active: false },
      { text: 'yy', matched: false, active: false },
      { text: 'ab', matched: true, active: true },
      { text: 'zz', matched: false, active: false },
    ])
    expect(splitHighlightSegments('plain text', null, null)).toEqual([
      { text: 'plain text', matched: false, active: false },
    ])

    // 后端返回的原始行偏移为 [4, 6) 与 [8, 10)，阅读模式去掉 4 个行首空格后偏移自动对齐。
    const grouped = groupHighlightSpansByLine([
      { line: 0, matchCol: 0, start: 4, end: 6 },
      { line: 0, matchCol: 1, start: 8, end: 10 },
    ])
    expect(splitHighlightSegmentsBySpans('星辰照耀星辰路', grouped.get(0), 1, 4)).toEqual([
      { text: '星辰', matched: true, active: false },
      { text: '照耀', matched: false, active: false },
      { text: '星辰', matched: true, active: true },
      { text: '路', matched: false, active: false },
    ])
    expect(buildSearchMatchKey('ch-1', -1, 0)).toBe('ch-1:-1:0')
  })
})
