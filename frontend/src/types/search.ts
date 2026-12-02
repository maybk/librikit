export type WorkbenchLeftTab = 'outline' | 'search'

export interface BookSearchRequest {
  query: string
  matchCase?: boolean
  regex?: boolean
  chapterId?: string
  maxMatches?: number
}

export interface BookSearchMatch {
  chapterId: string
  line: number
  inTitle: boolean
  before: string
  match: string
  after: string
  matchCol: number
}

export interface BookSearchChapterGroup {
  chapterId: string
  chapterTitle: string
  chapterIndex: number
  totalInBook: number
  matches: BookSearchMatch[]
}

export interface BookSearchResult {
  bookId: string
  bookRevision: number
  query: string
  totalMatches: number
  returnedMatches: number
  matchedChapters: number
  truncated: boolean
  groups: BookSearchChapterGroup[]
}

export interface LocalChapterMatch {
  line: number
  matchCol: number
  inTitle?: boolean
}

export interface TextHighlightSpec {
  query: string
  matchCase: boolean
  regex: boolean
  activeLine: number | null
  activeMatchCol: number | null
  activeInTitle?: boolean
}

export interface HighlightSegment {
  text: string
  matched: boolean
  active: boolean
}

export interface BookSearchViewState {
  query: string
  matchCase: boolean
  regex: boolean
  loading: boolean
  error: string
  result: BookSearchResult | null
  activeMatchKey: string | null
  collapsedChapterIds: ReadonlySet<string>
  focusSeq: number
}

export interface ChapterFindViewState {
  open: boolean
  query: string
  matchCase: boolean
  regex: boolean
  loading: boolean
  error: string
  currentIndex: number
  totalCount: number
  truncated: boolean
  focusSeq: number
}
