/** 支持的界面语言；词典注册与类型检查必须覆盖此列表。 */
export const LOCALE_CODES = ['zh-CN', 'en-US'] as const
export const LANGUAGE_OPTIONS = ['system', ...LOCALE_CODES] as const
export const DEFAULT_LANGUAGE = 'system'
export const FALLBACK_LOCALE = 'zh-CN' satisfies (typeof LOCALE_CODES)[number]
