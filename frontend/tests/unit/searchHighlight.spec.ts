import { describe, expect, it } from 'vite-plus/test'
import {
  buildSearchMatchKey,
  compileSearchMatcher,
  findMatchesInChapter,
  splitHighlightSegments,
} from '@/domain/workbench'

describe('searchHighlight domain helpers', () => {
  it('matches literals with case sensitivity, regex alternation, and RE2 inline case prefix', () => {
    const ci = compileSearchMatcher('hero', { matchCase: false, regex: false })
    expect(ci.ok).toBe(true)
    if (!ci.ok) return
    expect(ci.matcher.findAllSpans('Hero and hero')).toEqual([
      [0, 4],
      [9, 13],
    ])

    const cs = compileSearchMatcher('hero', { matchCase: true, regex: false })
    expect(cs.ok).toBe(true)
    if (!cs.ok) return
    expect(cs.matcher.findAllSpans('Hero and hero')).toEqual([[9, 13]])

    const rx = compileSearchMatcher('(?i)foo\\d+|bar\\d+', { matchCase: true, regex: true })
    expect(rx.ok).toBe(true)
    if (!rx.ok) return
    expect(rx.matcher.findAllSpans('FOO12 and bar34')).toEqual([
      [0, 5],
      [10, 15],
    ])
  })

  it('guards against zero-width regex loops and reports invalid regex errors', () => {
    const zero = compileSearchMatcher('^', { matchCase: false, regex: true })
    expect(zero.ok).toBe(true)
    if (zero.ok) {
      expect(zero.matcher.findAllSpans('第一章 星辰')).toEqual([])
    }

    const star = compileSearchMatcher('a*', { matchCase: false, regex: true })
    expect(star.ok).toBe(true)
    if (star.ok) {
      expect(star.matcher.findAllSpans('baab')).toEqual([[1, 3]])
    }

    const bad = compileSearchMatcher('[unclosed', { matchCase: false, regex: true })
    expect(bad.ok).toBe(false)
  })

  it('finds chapter title and body matches with truncation guard and skips synthetic titles', () => {
    const compiled = compileSearchMatcher('星辰', { matchCase: false, regex: false })
    expect(compiled.ok).toBe(true)
    if (!compiled.ok) return

    const full = findMatchesInChapter(
      '第一章 星辰启程',
      true,
      ['星辰照耀星辰路', '无匹配行', '再见星辰'],
      0,
      compiled.matcher,
    )
    expect(full.truncated).toBe(false)
    expect(full.matches).toEqual([
      { line: -1, matchCol: 0, inTitle: true },
      { line: 0, matchCol: 0 },
      { line: 0, matchCol: 1 },
      { line: 2, matchCol: 0 },
    ])

    const syntheticTitle = findMatchesInChapter(
      '星辰占位名',
      false,
      ['星辰正文'],
      0,
      compiled.matcher,
    )
    expect(syntheticTitle.matches).toEqual([{ line: 0, matchCol: 0 }])

    const capped = findMatchesInChapter(
      '第一章 星辰',
      true,
      ['星辰星辰星辰'],
      0,
      compiled.matcher,
      2,
    )
    expect(capped.truncated).toBe(true)
    expect(capped.matches).toHaveLength(2)
  })

  it('splits highlight segments with exact active match column and builds stable keys', () => {
    const compiled = compileSearchMatcher('ab', { matchCase: false, regex: false })
    expect(compiled.ok).toBe(true)
    if (!compiled.ok) return

    expect(splitHighlightSegments('xxAByyabzz', compiled.matcher, 1)).toEqual([
      { text: 'xx', matched: false, active: false },
      { text: 'AB', matched: true, active: false },
      { text: 'yy', matched: false, active: false },
      { text: 'ab', matched: true, active: true },
      { text: 'zz', matched: false, active: false },
    ])
    expect(splitHighlightSegments('plain text', null, null)).toEqual([
      { text: 'plain text', matched: false, active: false },
    ])
    expect(buildSearchMatchKey('ch-1', -1, 0)).toBe('ch-1:-1:0')
  })
})
