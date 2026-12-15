import type { DesktopPlatform } from '@/types/desktop'
import type { FilePreviewResult, MergeOpenRequest, ScannedFile } from '@/types/merge'
import type {
  ImportConflictStrategy,
  ImportPreviewEntry,
  ImportResult,
  PresetItem,
  PresetKind,
  RuleMatchHit,
} from '@/types/preset'
import type { CleanSpec, HeadingLevel, Recipe, RecognitionSpec } from '@/types/recipe'
import type {
  BookReplaceRequest,
  BookReplaceResult,
  BookSearchRequest,
  BookSearchResult,
} from '@/types/search'
import type { Settings, SettingsPatch } from '@/types/settings'
import type { DroppedFilesEvent, SystemInfo } from '@/types/system'
import type { BatchSubmitRequest, TaskProgressEvent, TaskRecord, TaskSummary } from '@/types/task'
import type { UpdateInfo, UpdateState } from '@/types/update'
import type {
  ApplyCleanResult,
  AttachDirection,
  BookCleanReport,
  BookManifest,
  BookMetadataPatch,
  BookPlanResult,
  BookSessionSnapshot,
  BookState,
  BookSummary,
  BookUpdatedEvent,
  BuiltinCleanDef,
  ChapterDiff,
  ChapterEditContent,
  ChapterMutationResult,
  ChapterWindow,
  ImportPathsResult,
  MergeChaptersResult,
  OutputPreviewResult,
  ReRecognizeImpact,
  RevertChapterHunkResult,
  SplitChapterResult,
} from '@/types/workbench'

export interface SettingsPort {
  getSettings(): Promise<Settings>
  updateSettings(patch: SettingsPatch): Promise<Settings>
  subscribeSettingsChanged(listener: (next: Settings) => void): () => void
}

export interface SystemPort {
  getSystemInfo(): Promise<SystemInfo>
  pickFiles(): Promise<string[]>
  pickDirectory(): Promise<string>
  revealPath(path: string): Promise<void>
  openPath(path: string): Promise<void>
  openLogsDir(): Promise<void>
  openDataDir(): Promise<void>
  subscribeNavigateEvents(listener: (view: string) => void): () => void
  subscribeDroppedFiles(listener: (event: DroppedFilesEvent) => void): () => void
  openRepository(): Promise<void>
  readClipboardText(): Promise<string>
  writeClipboardText(text: string): Promise<void>
}

export interface UpdatePort {
  getState(): Promise<UpdateState>
  openWindow(): Promise<void>
  check(): Promise<UpdateInfo>
  download(): Promise<void>
  cancel(): Promise<boolean>
  install(): Promise<void>
  openRelease(tag: string): Promise<void>
  subscribeState(listener: (state: UpdateState) => void): () => void
}

export interface DesktopWindowPort {
  readonly platform: DesktopPlatform
  subscribeReady(listener: () => void): () => void
  isFocused(): Promise<boolean>
  isMaximised(): Promise<boolean>
  isFullscreen(): Promise<boolean>
  subscribeFocused(listener: (isFocused: boolean) => void): () => void
  subscribeMaximised(listener: (isMaximised: boolean) => void): () => void
  subscribeFullscreen(listener: (isFullscreen: boolean) => void): () => void
  minimise(): Promise<void>
  toggleMaximise(): Promise<void>
  close(): Promise<void>
}

export interface WorkbenchPort {
  listBooks(): Promise<BookSummary[]>
  parseBookFilename(path: string): Promise<BookMetadataPatch>
  importBook(path: string, meta: BookMetadataPatch, encoding?: string): Promise<BookState>
  importBookPaths(paths: string[]): Promise<ImportPathsResult>
  updateBookMeta(bookId: string, patch: BookMetadataPatch): Promise<BookManifest>
  deleteBook(bookId: string): Promise<void>
  openBook(bookId: string): Promise<BookSessionSnapshot>
  closeBook(bookId: string): Promise<void>
  readChapterWindow(
    bookId: string,
    chapterId: string,
    fromLine: number,
    maxLines?: number,
    maxBytes?: number,
  ): Promise<ChapterWindow>
  readChapterForEdit(bookId: string, chapterId: string): Promise<ChapterEditContent>
  searchBook(bookId: string, req: BookSearchRequest): Promise<BookSearchResult>
  replaceBook(bookId: string, req: BookReplaceRequest): Promise<BookReplaceResult>
  saveChapterContent(
    bookId: string,
    chapterId: string,
    title: string | null,
    body: string,
  ): Promise<ChapterMutationResult>
  diffChapter(bookId: string, chapterId: string): Promise<ChapterDiff>
  revertChapterHunk(
    bookId: string,
    chapterId: string,
    hunkIndex: number,
    expectedRevision: number,
  ): Promise<RevertChapterHunkResult>
  revertChapter(bookId: string, chapterId: string): Promise<ChapterMutationResult>
  editChapterMeta(
    bookId: string,
    chapterId: string,
    title: string | null,
    level: HeadingLevel | null,
  ): Promise<ChapterMutationResult>
  splitChapter(
    bookId: string,
    chapterId: string,
    splitLine: number,
    newTitle: string,
    level: HeadingLevel,
  ): Promise<SplitChapterResult>
  mergeChapters(bookId: string, chapterIds: string[], title?: string): Promise<MergeChaptersResult>
  attachChapter(
    bookId: string,
    chapterId: string,
    direction: AttachDirection,
  ): Promise<MergeChaptersResult>
  deleteChapters(bookId: string, chapterIds: string[]): Promise<BookState>
  restoreChapters(bookId: string, chapterIds: string[]): Promise<BookState>
  emptyTrash(bookId: string): Promise<BookState>
  inspectReRecognizeImpact(bookId: string): Promise<ReRecognizeImpact>
  reRecognize(
    bookId: string,
    encoding: string,
    spec: RecognitionSpec,
    acknowledgeReset: boolean,
  ): Promise<BookState>
  previewClean(bookId: string, spec: CleanSpec): Promise<BookCleanReport>
  applyClean(bookId: string, spec: CleanSpec): Promise<ApplyCleanResult>
  saveRecipe(bookId: string, recipe: Recipe): Promise<void>
  saveReadingPosition(bookId: string, chapterId: string, line: number): Promise<void>
  previewPlan(bookId: string, recipe: Recipe): Promise<BookPlanResult>
  previewOutput(
    bookId: string,
    recipe: Recipe,
    fileIndex: number,
    isToc: boolean,
    maxBytes?: number,
  ): Promise<OutputPreviewResult>
  executeExport(bookId: string, recipe: Recipe): Promise<TaskSummary>
  supportedCharsets(): Promise<string[]>
  builtinCleanRules(): Promise<BuiltinCleanDef[]>
  subscribeBookUpdated(listener: (event: BookUpdatedEvent) => void): () => void
}

export interface MergePort {
  scan(paths: string[]): Promise<ScannedFile[]>
  previewFile(path: string, encoding?: string): Promise<FilePreviewResult>
  importMerged(req: MergeOpenRequest): Promise<BookState>
}

export interface TaskPort {
  list(): Promise<TaskSummary[]>
  get(id: string): Promise<TaskRecord>
  submitBatch(req: BatchSubmitRequest): Promise<TaskSummary[]>
  cancel(id: string): Promise<TaskSummary>
  retry(id: string): Promise<TaskSummary>
  delete(id: string): Promise<void>
  clearFinished(): Promise<number>
  subscribeTaskChanged(listener: (summary: TaskSummary) => void): () => void
  subscribeTaskProgress(listener: (event: TaskProgressEvent) => void): () => void
}

export interface PresetPort {
  list(kind?: PresetKind | ''): Promise<PresetItem[]>
  get(id: string): Promise<PresetItem>
  save(item: PresetItem): Promise<PresetItem>
  reorder(kind: PresetKind, orderedIds: string[]): Promise<PresetItem[]>
  duplicate(id: string, newName?: string): Promise<PresetItem>
  delete(id: string): Promise<void>
  restoreDefaults(): Promise<void>
  testRule(item: PresetItem, sampleText: string): Promise<RuleMatchHit[]>
  exportItems(ids: string[], includeRefs: boolean): Promise<string>
  previewImport(rawJson: string): Promise<ImportPreviewEntry[]>
  confirmImport(rawJson: string, onConflict: ImportConflictStrategy): Promise<ImportResult>
}
