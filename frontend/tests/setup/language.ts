import { beforeEach } from 'vite-plus/test'

if (typeof navigator !== 'undefined') {
  Object.defineProperty(navigator, 'language', { value: 'zh-CN', configurable: true })
  Object.defineProperty(navigator, 'languages', { value: ['zh-CN'], configurable: true })
}

beforeEach(async () => {
  const { setAppLanguage } = await import('@/lib/i18n')
  setAppLanguage('zh-CN')
})
