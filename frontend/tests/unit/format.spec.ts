import { formatDurationSince } from '@/presentation/time'
import { describe, expect, it } from 'vite-plus/test'
import { isEditableTarget } from '@/utils/dom'
import {
  formatBytes,
  formatDisplayPath,
  formatFileTimestamp,
  formatHostPort,
  formatLatency,
  formatParentDir,
  formatRate,
  formatUptime,
} from '@/utils/format'
import { moveItem, splitListInput, toggleListInputToken } from '@/utils/list'
import {
  formatActivityTime,
  formatClockTime,
  formatFullDateTime,
  pickNewerIsoTime,
} from '@/utils/time'

describe('utils: format, time, list, dom', () => {
  it('formats byte counters and transfer rates with appropriate units', () => {
    expect(formatBytes(0)).toBe('0 B')
    expect(formatBytes(512)).toBe('512 B')
    expect(formatBytes(2048)).toBe('2.0 KB')
    expect(formatBytes(5 * 1024 * 1024)).toBe('5.0 MB')
    expect(formatRate(10240)).toBe('10.0 KB/s')
  })

  it('formats uptime stopwatch counters as M:SS or H:MM:SS and file timestamps', () => {
    expect(formatUptime(0)).toBe('0:00')
    expect(formatUptime(20)).toBe('0:20')
    expect(formatUptime(125)).toBe('2:05')
    expect(formatUptime(3665)).toBe('1:01:05')
    expect(formatFileTimestamp(new Date(2026, 9, 25, 12, 3, 4))).toBe('20261025-120304')
  })

  it('formats relative durations and timestamps', () => {
    const now = Date.parse('2026-10-25T12:00:00Z')
    expect(formatDurationSince(undefined, now)).toBe('-')
    expect(formatDurationSince('2026-10-25T11:59:58Z', now)).toBe('刚刚')
    expect(formatDurationSince('2026-10-25T11:59:10Z', now)).toBe('刚刚')
    expect(formatDurationSince('2026-10-25T11:53:00Z', now)).toBe('7 分钟前')
    expect(formatDurationSince('2026-10-25T09:00:00Z', now)).toBe('3 小时前')
    expect(formatDurationSince('2026-10-21T12:00:00Z', now)).toBe('4 天前')
    expect(formatDurationSince('2026-10-18T12:00:00Z', now)).toBe('1 周前')
    expect(formatDurationSince('2026-08-20T12:00:00Z', now)).toBe('2 个月前')
    expect(formatDurationSince('2025-09-20T12:00:00Z', now)).toBe('1 年前')
    expect(formatFullDateTime(undefined)).toBe('')
    expect(formatFullDateTime('2026-10-25T12:00:00Z')).toMatch(
      /^\d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2}$/,
    )
    expect(formatClockTime(undefined)).toBe('—')
    expect(formatActivityTime(undefined)).toBe('—')
    expect(pickNewerIsoTime('2026-10-25T10:00:00Z', '2026-10-25T12:00:00Z')).toBe(
      '2026-10-25T12:00:00Z',
    )
  })

  it('formats latency milliseconds', () => {
    expect(formatLatency(undefined)).toBe('-')
    expect(formatLatency(42)).toBe('42 ms')
    expect(formatLatency(1803)).toBe('1,803 ms')
  })

  it('formats IPv4, domain, bare IPv6, and bracketed IPv6 host:port endpoints', () => {
    expect(formatHostPort('127.0.0.1', 1080)).toBe('127.0.0.1:1080')
    expect(formatHostPort(' proxy.example.com ', '7890')).toBe('proxy.example.com:7890')
    expect(formatHostPort('2001:db8::1', 1080)).toBe('[2001:db8::1]:1080')
    expect(formatHostPort('[::1]', 8080)).toBe('[::1]:8080')
    expect(formatHostPort('   ', 1080)).toBe(':1080')
  })

  it('extracts cross-platform parent directories without duplicating filenames', () => {
    expect(formatParentDir('/Users/demo/Books/novel.txt')).toBe('/Users/demo/Books')
    expect(formatParentDir('C:\\Users\\demo\\Books\\novel.txt')).toBe('C:\\Users\\demo\\Books')
    expect(formatParentDir('/novel.txt')).toBe('/')
    expect(formatParentDir('C:\\novel.txt')).toBe('C:\\')
    expect(formatParentDir('novel.txt')).toBe('')
    expect(formatParentDir('')).toBe('')

    expect(formatDisplayPath('/Users/demo', '/Users/demo/.librikit')).toBe('~')
    expect(formatDisplayPath('/Users/demo/Books/out', '/Users/demo/.librikit')).toBe('~/Books/out')
    expect(formatDisplayPath('/Users/demo2/Books', '/Users/demo/.librikit')).toBe(
      '/Users/demo2/Books',
    )
    expect(formatDisplayPath('c:\\users\\demo\\Books', 'C:\\Users\\Demo\\.librikit')).toBe(
      '~\\Books',
    )
    expect(formatDisplayPath('C:/Users/Demo/Books', 'C:\\Users\\Demo\\.librikit')).toBe('~/Books')
    expect(formatDisplayPath('/Volumes/SSD/Books', '/Users/demo/.librikit')).toBe(
      '/Volumes/SSD/Books',
    )
  })

  it('splits list input, toggles tokens, reorders items, and dedupes', () => {
    expect(splitListInput(' *.google.com, 10.0.0.0/8;\n-ads.google.com ')).toEqual([
      '*.google.com',
      '10.0.0.0/8',
      '-ads.google.com',
    ])
    expect(toggleListInputToken('a.com, b.com', 'b.com')).toBe('a.com')
    expect(toggleListInputToken('a.com', 'b.com')).toBe('a.com, b.com')
    expect(moveItem(['a', 'b', 'c'], 0, 2)).toEqual(['b', 'c', 'a'])
  })

  it('detects editable DOM targets including nested contenteditable elements', () => {
    const input = document.createElement('input')
    const div = document.createElement('div')
    const editableRoot = document.createElement('div')
    editableRoot.setAttribute('contenteditable', 'true')
    const nestedSpan = document.createElement('span')
    editableRoot.appendChild(nestedSpan)

    expect(isEditableTarget(input)).toBe(true)
    expect(isEditableTarget(div)).toBe(false)
    expect(isEditableTarget(nestedSpan)).toBe(true)
  })
})
