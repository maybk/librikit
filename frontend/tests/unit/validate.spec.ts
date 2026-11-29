import { describe, expect, it } from 'vite-plus/test'
import { DEFAULT_APPEARANCE, normalizeAppearance, parseCachedAppearance } from '@/validate/storage'

describe('storage validators', () => {
  it('parses cached appearance with safe fallbacks for invalid or partial payloads', () => {
    expect(
      parseCachedAppearance(JSON.stringify({ mode: 'dark', accent: 'pine', language: 'en-US' })),
    ).toEqual({
      mode: 'dark',
      accent: 'pine',
      language: 'en-US',
    })

    expect(
      parseCachedAppearance(JSON.stringify({ mode: 'neon', accent: 'unknown', language: 'ja-JP' })),
    ).toEqual(DEFAULT_APPEARANCE)

    expect(parseCachedAppearance('{invalid-json')).toEqual(DEFAULT_APPEARANCE)
    expect(parseCachedAppearance(null)).toEqual(DEFAULT_APPEARANCE)
    expect(normalizeAppearance([])).toEqual(DEFAULT_APPEARANCE)
  })
})
