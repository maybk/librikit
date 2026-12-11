import type { BookState } from './workbench'

export type WorkbenchLeftTab = 'outline' | 'search'

export type BookReplaceScope = 'all' | 'chapter' | 'match'

export interface BookReplaceRequest {
  scope: BookReplaceScope
  query: string
  replacement: string
  matchCase?: boolean
  regex?: boolean
  chapterId?: string
  line?: number
  inTitle?: boolean
  matchCol?: number
  expectedRevision?: number
}

export interface BookReplaceResult {
  state: BookState
  replacedMatches: number
  replacedChapters: number
  replacedTitles: number
  skippedEmptyTitles: number
  changedChapterIds: string[]
}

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
  start: number
  end: number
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
  start: number
  end: number
}

export interface HighlightSpan {
  start: number
  end: number
  matchCol: number
}

interface TextHighlightBase {
  activeLine: number | null
  activeMatchCol: number | null
  activeInTitle?: boolean
}

export type TextHighlightSpec =
  | (TextHighlightBase & {
      mode: 'literal'
      query: string
      matchCase: boolean
    })
  | (TextHighlightBase & {
      mode: 'spans'
      lineSpans: ReadonlyMap<number, readonly HighlightSpan[]>
    })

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
  replaceOpen: boolean
  replaceText: string
  replacing: boolean
  replaceFocusSeq: number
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

export interface ChapterFindOpenRequest {
  seq: number
  replaceMode: boolean
  initialQuery?: string
}

export interface ChapterFindPromotePayload {
  query: string
  matchCase: boolean
  regex: boolean
  replaceText?: string
  replaceOpen?: boolean
}

export interface EditorSearchParams {
  open: boolean
  query: string
  replace: string
  matchCase: boolean
  regex: boolean
}

export interface EditorSearchMetrics {
  currentIndex: number
  totalCount: number
  truncated: boolean
  invalidRegex: boolean
}

export interface EditorSearchController {
  setSearchState: (params: EditorSearchParams, snapToMatch?: boolean) => EditorSearchMetrics
  findNext: () => void
  findPrev: () => void
  replaceCurrent: () => boolean
  replaceAll: () => boolean
  closeSearch: (restoreFocus?: boolean) => void
  getSelectedSingleLine: () => string | undefined
}
