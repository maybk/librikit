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
import type { Settings, SettingsPatch } from '@/types/settings'
import type { DroppedFilesEvent, SystemInfo } from '@/types/system'
import type { BatchSubmitRequest, TaskProgressEvent, TaskRecord } from '@/types/task'
import type { UpdateInfo, UpdateState } from '@/types/update'
import type {
  BookMetadataPatch,
  BuiltinCleanDef,
  Disposition,
  OutputPreviewResult,
  Range,
  ReadRangeResult,
  ReadWindowResult,
  RecentFile,
  SessionSnapshot,
  SessionUpdatedEvent,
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
  open(path: string, encoding?: string): Promise<SessionSnapshot>
  close(sessionId: string): Promise<void>
  setEncoding(sessionId: string, charset: string, spec: RecognitionSpec): Promise<SessionSnapshot>
  recognize(sessionId: string, spec: RecognitionSpec): Promise<SessionSnapshot>
  setDispositions(sessionId: string, updates: Record<string, Disposition>): Promise<SessionSnapshot>
  editNode(
    sessionId: string,
    nodeId: string,
    title: string | null,
    level: HeadingLevel | null,
  ): Promise<SessionSnapshot>
  addManualSplit(
    sessionId: string,
    line: number,
    title: string,
    level: HeadingLevel,
  ): Promise<SessionSnapshot>
  removeManualSplit(sessionId: string, line: number): Promise<SessionSnapshot>
  previewClean(sessionId: string, spec: CleanSpec, fullScan: boolean): Promise<SessionSnapshot>
  previewPlan(sessionId: string, recipe: Recipe): Promise<SessionSnapshot>
  previewOutput(
    sessionId: string,
    recipe: Recipe,
    fileIndex: number,
    isToc: boolean,
    maxBytes?: number,
  ): Promise<OutputPreviewResult>
  readRange(sessionId: string, range: Range, maxBytes?: number): Promise<ReadRangeResult>
  readWindow(
    sessionId: string,
    range: Range,
    fromLine: number,
    maxLines?: number,
    maxBytes?: number,
  ): Promise<ReadWindowResult>
  execute(sessionId: string, recipe: Recipe): Promise<TaskRecord>
  listRecent(): Promise<RecentFile[]>
  parseBookFilename(path: string): Promise<BookMetadataPatch>
  addRecentBook(path: string, meta: BookMetadataPatch): Promise<RecentFile[]>
  updateRecentMetadata(path: string, patch: BookMetadataPatch): Promise<RecentFile[]>
  removeRecent(path: string): Promise<RecentFile[]>
  clearRecent(): Promise<void>
  supportedCharsets(): Promise<string[]>
  builtinCleanRules(): Promise<BuiltinCleanDef[]>
  subscribeSessionUpdated(listener: (event: SessionUpdatedEvent) => void): () => void
}

export interface MergePort {
  scan(paths: string[]): Promise<ScannedFile[]>
  previewFile(path: string, encoding?: string): Promise<FilePreviewResult>
  open(req: MergeOpenRequest): Promise<SessionSnapshot>
}

export interface TaskPort {
  list(): Promise<TaskRecord[]>
  get(id: string): Promise<TaskRecord>
  submitBatch(req: BatchSubmitRequest): Promise<TaskRecord[]>
  cancel(id: string): Promise<TaskRecord>
  retry(id: string): Promise<TaskRecord>
  delete(id: string): Promise<void>
  clearFinished(): Promise<number>
  subscribeTaskChanged(listener: (record: TaskRecord) => void): () => void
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
