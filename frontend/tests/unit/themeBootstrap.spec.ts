// @vitest-environment node
import { readFileSync } from 'node:fs'
import { runInNewContext } from 'node:vm'
import { describe, expect, it } from 'vite-plus/test'
import { APPEARANCE_STORAGE_KEY } from '@/constants/storage'

const script = readFileSync(new URL('../../public/theme-init.js', import.meta.url), 'utf8')

function bootstrap(raw: string | null, dark: boolean, storageUnavailable = false) {
  const keys: string[] = []
  const classes = new Set<string>()
  const attrs = new Map<string, string>([['lang', 'en-US']])
  const root = {
    classList: {
      toggle: (name: string, value: boolean) => (value ? classes.add(name) : classes.delete(name)),
    },
    setAttribute: (name: string, value: string) => attrs.set(name, value),
  }
  runInNewContext(script, {
    localStorage: {
      getItem: (key: string) => {
        keys.push(key)
        if (storageUnavailable) throw new Error('storage unavailable')
        return raw
      },
    },
    window: { matchMedia: () => ({ matches: dark }) },
    navigator: { language: 'zh-CN' },
    document: { documentElement: root },
  })
  return { classes, attrs, keys }
}

describe('pre-paint appearance bootstrap', () => {
  it('applies explicit mode before the app starts', () => {
    expect(bootstrap('{"mode":"light"}', true).classes.has('dark')).toBe(false)
    const dark = bootstrap('{"mode":"dark"}', false)
    expect(dark.classes.has('dark')).toBe(true)
    expect(dark.keys).toEqual([APPEARANCE_STORAGE_KEY])
  })

  it('falls back to system appearance when cache cannot be read', () => {
    expect(bootstrap('{broken', true).classes.has('dark')).toBe(true)
    expect(bootstrap(null, true, true).classes.has('dark')).toBe(true)
  })

  it('applies a cached palette identifier without a duplicate palette list', () => {
    expect(bootstrap('{"accent":"synthetic-palette"}', false).attrs.get('data-accent')).toBe(
      'synthetic-palette',
    )
  })

  it('leaves document language to i18n initialization', () => {
    expect(bootstrap('{"language":"zh-CN"}', false).attrs.get('lang')).toBe('en-US')
  })
})
