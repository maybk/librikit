import { afterEach, describe, expect, it } from 'vite-plus/test'
import { resolveLocale } from '@/utils/locale'
import { resolvedLocale, setAppLanguage } from '@/lib/i18n'

function setSystemLanguages(languages: string[]) {
  Object.defineProperty(navigator, 'language', { value: languages[0], configurable: true })
  Object.defineProperty(navigator, 'languages', { value: languages, configurable: true })
}

afterEach(() => {
  setSystemLanguages(['zh-CN'])
  setAppLanguage('system')
})

describe('system language resolution', () => {
  it('tries browser preferences in order and matches registered language families', () => {
    setSystemLanguages(['fr-FR', 'en-GB'])
    setAppLanguage('system')
    expect(resolvedLocale.value).toBe('en-US')
    expect(document.documentElement.lang).toBe('en-US')
  })

  it('supports newly registered locales without language-specific branches', () => {
    const supported = ['zh-CN', 'en-US', 'fr-CA'] as const
    expect(resolveLocale(['FR-ca', 'en-US'], supported, 'zh-CN')).toBe('fr-CA')
    expect(resolveLocale(['fr-FR', 'en-US'], supported, 'zh-CN')).toBe('fr-CA')
    expect(resolveLocale(['de-DE'], supported, 'zh-CN')).toBe('zh-CN')
  })

  it('retains an explicit registered language when system language changes', () => {
    setAppLanguage('zh-CN')
    setSystemLanguages(['en-US'])
    window.dispatchEvent(new Event('languagechange'))
    expect(resolvedLocale.value).toBe('zh-CN')
  })
})
