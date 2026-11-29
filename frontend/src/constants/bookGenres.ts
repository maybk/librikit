export const BOOK_GENRE_IDS = [
  'xuanhuan',
  'qihuan',
  'xianxia',
  'wuxia',
  'dushi',
  'kehuan',
  'lishi',
  'qingxiaoshuo',
  'xuanyi',
  'yanqing',
  'wenxue',
  'other',
] as const

export type BookGenreId = (typeof BOOK_GENRE_IDS)[number]

const GENRE_ID_SET: ReadonlySet<string> = new Set(BOOK_GENRE_IDS)

export function isKnownBookGenre(genre?: string): genre is BookGenreId {
  return Boolean(genre && GENRE_ID_SET.has(genre))
}
