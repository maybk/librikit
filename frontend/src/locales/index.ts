import { LOCALE_CODES } from '@/constants/language'
import type { ResolvedLocale } from '@/types/appearance'
import enUS from './en-US'
import zhCN, { type MessageSchema } from './zh-CN'

export { enUS, zhCN, type MessageSchema }

export interface SupportedLocaleItem {
  code: ResolvedLocale
  label: string
}

export const LOCALE_MESSAGES: Record<ResolvedLocale, MessageSchema> = {
  'zh-CN': zhCN,
  'en-US': enUS,
}

export const SUPPORTED_LOCALES: readonly SupportedLocaleItem[] = LOCALE_CODES.map((code) => ({
  code,
  label: LOCALE_MESSAGES[code].common.localeName,
}))
