import { describe, expect, it } from 'vite-plus/test'
import { extractReleaseTag, isValidReleaseUrl } from '@/constants/releases'
import { getToneClasses, TONE_CLASSES } from '@/constants/tone'
import enUS from '@/locales/en-US'
import zhCN from '@/locales/zh-CN'

describe('constants metadata and locale contracts', () => {
  it('maps 6 semantic tones without hardcoded palette classes', () => {
    expect(Object.keys(TONE_CLASSES)).toEqual([
      'neutral',
      'brand',
      'info',
      'success',
      'warning',
      'danger',
    ])
    expect(getToneClasses('brand').softBg).toBe('bg-tone-brand-soft')
    expect(getToneClasses('danger').text).toBe('text-tone-danger-fg')
  })

  it('keeps zh-CN and en-US locale dictionaries structurally aligned with matching placeholders', () => {
    const collectEntries = (obj: Record<string, unknown>, prefix = ''): Array<[string, string]> =>
      Object.entries(obj).flatMap(([k, v]) => {
        const path = prefix ? `${prefix}.${k}` : k
        return v && typeof v === 'object'
          ? collectEntries(v as Record<string, unknown>, path)
          : [[path, String(v)]]
      })

    const zhEntries = collectEntries(zhCN)
    const enEntries = collectEntries(enUS)
    expect(enEntries.map(([k]) => k)).toEqual(zhEntries.map(([k]) => k))

    const placeholders = (text: string) =>
      [...new Set(text.match(/\{[a-zA-Z0-9_]+\}/g) ?? [])].sort()
    const enMap = new Map(enEntries)
    for (const [key, zhVal] of zhEntries) {
      const enVal = enMap.get(key) ?? ''
      expect(placeholders(enVal), `placeholder mismatch at ${key}`).toEqual(placeholders(zhVal))
    }
  })

  it('validates GitHub release URLs and extracts tags safely', () => {
    expect(isValidReleaseUrl('https://github.com/maybk/librikit/releases')).toBe(true)
    expect(isValidReleaseUrl('https://github.com/maybk/librikit/releases/tag/v0.2.0')).toBe(true)
    expect(isValidReleaseUrl('https://github.com/evil/librikit/releases/tag/v0.2.0')).toBe(false)
    expect(isValidReleaseUrl('http://github.com/maybk/librikit/releases/tag/v0.2.0')).toBe(false)
    expect(isValidReleaseUrl('https://evil.example/maybk/librikit/releases')).toBe(false)
    expect(extractReleaseTag('https://github.com/maybk/librikit/releases/tag/v0.2.0')).toBe(
      'v0.2.0',
    )
    expect(extractReleaseTag('https://github.com/maybk/librikit/releases')).toBe('')
  })
})
