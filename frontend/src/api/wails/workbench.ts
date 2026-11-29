import * as WorkbenchAPI from '@bindings/librikit/internal/api/workbenchapi'
import { Events } from '@wailsio/runtime'
import type { WorkbenchPort } from '@/api/ports'
import type { CleanSpec, HeadingLevel, Recipe, RecognitionSpec } from '@/types/recipe'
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
import { SESSION_UPDATED_EVENT } from './events'
import { normalizeTaskRecord } from './mappers/taskPresetMapper'
import {
  normalizeBuiltinCleanDef,
  normalizeOutputPreview,
  normalizeReadWindow,
  normalizeRecentFile,
  normalizeSnapshot,
  toNativeCleanSpec,
  toNativeDispositions,
  toNativeLevel,
  toNativeRange,
  toNativeRecipe,
  toNativeRecognitionSpec,
} from './mappers/workbenchMapper'

export const workbenchApi: WorkbenchPort = {
  async open(path: string, encoding = ''): Promise<SessionSnapshot> {
    return normalizeSnapshot(await WorkbenchAPI.Open(path, encoding))
  },

  async close(sessionId: string): Promise<void> {
    await WorkbenchAPI.Close(sessionId)
  },

  async setEncoding(
    sessionId: string,
    charset: string,
    spec: RecognitionSpec,
  ): Promise<SessionSnapshot> {
    return normalizeSnapshot(
      await WorkbenchAPI.SetEncoding(sessionId, charset, toNativeRecognitionSpec(spec)),
    )
  },

  async recognize(sessionId: string, spec: RecognitionSpec): Promise<SessionSnapshot> {
    return normalizeSnapshot(await WorkbenchAPI.Recognize(sessionId, toNativeRecognitionSpec(spec)))
  },

  async setDispositions(
    sessionId: string,
    updates: Record<string, Disposition>,
  ): Promise<SessionSnapshot> {
    return normalizeSnapshot(
      await WorkbenchAPI.SetDispositions(sessionId, toNativeDispositions(updates)),
    )
  },

  async editNode(
    sessionId: string,
    nodeId: string,
    title: string | null,
    level: HeadingLevel | null,
  ): Promise<SessionSnapshot> {
    return normalizeSnapshot(
      await WorkbenchAPI.EditNode(sessionId, nodeId, title, toNativeLevel(level)),
    )
  },

  async addManualSplit(
    sessionId: string,
    line: number,
    title: string,
    level: HeadingLevel,
  ): Promise<SessionSnapshot> {
    return normalizeSnapshot(
      await WorkbenchAPI.AddManualSplit(sessionId, line, title, toNativeLevel(level) ?? 3),
    )
  },

  async removeManualSplit(sessionId: string, line: number): Promise<SessionSnapshot> {
    return normalizeSnapshot(await WorkbenchAPI.RemoveManualSplit(sessionId, line))
  },

  async previewClean(
    sessionId: string,
    spec: CleanSpec,
    fullScan: boolean,
  ): Promise<SessionSnapshot> {
    return normalizeSnapshot(
      await WorkbenchAPI.PreviewClean(sessionId, toNativeCleanSpec(spec), fullScan),
    )
  },

  async previewPlan(sessionId: string, recipe: Recipe): Promise<SessionSnapshot> {
    return normalizeSnapshot(await WorkbenchAPI.PreviewPlan(sessionId, toNativeRecipe(recipe)))
  },

  async previewOutput(
    sessionId: string,
    recipe: Recipe,
    fileIndex: number,
    isToc: boolean,
    maxBytes = 128 * 1024,
  ): Promise<OutputPreviewResult> {
    return normalizeOutputPreview(
      await WorkbenchAPI.PreviewOutput(
        sessionId,
        toNativeRecipe(recipe),
        fileIndex,
        isToc,
        maxBytes,
      ),
    )
  },

  async readRange(
    sessionId: string,
    range: Range,
    maxBytes = 256 * 1024,
  ): Promise<ReadRangeResult> {
    const res = await WorkbenchAPI.ReadRange(sessionId, toNativeRange(range), maxBytes)
    return { text: res.text ?? '', truncated: Boolean(res.truncated) }
  },

  async readWindow(
    sessionId: string,
    range: Range,
    fromLine: number,
    maxLines = 400,
    maxBytes = 256 * 1024,
  ): Promise<ReadWindowResult> {
    return normalizeReadWindow(
      await WorkbenchAPI.ReadWindow(sessionId, toNativeRange(range), fromLine, maxLines, maxBytes),
    )
  },

  async execute(sessionId: string, recipe: Recipe) {
    return normalizeTaskRecord(await WorkbenchAPI.Execute(sessionId, toNativeRecipe(recipe)))
  },

  async listRecent(): Promise<RecentFile[]> {
    const items = await WorkbenchAPI.ListRecent()
    return Array.isArray(items) ? items.map(normalizeRecentFile) : []
  },

  async parseBookFilename(path: string): Promise<BookMetadataPatch> {
    const parsed = await WorkbenchAPI.ParseBookFilename(path)
    return {
      name: parsed?.name ?? '',
      author: parsed?.author ?? '',
      genre: parsed?.genre ?? '',
    }
  },

  async addRecentBook(path: string, meta: BookMetadataPatch): Promise<RecentFile[]> {
    const items = await WorkbenchAPI.AddRecentBook(path, {
      name: meta.name,
      author: meta.author,
      genre: meta.genre,
    })
    return Array.isArray(items) ? items.map(normalizeRecentFile) : []
  },

  async updateRecentMetadata(path: string, patch: BookMetadataPatch): Promise<RecentFile[]> {
    const items = await WorkbenchAPI.UpdateRecentMetadata(path, {
      name: patch.name,
      author: patch.author,
      genre: patch.genre,
    })
    return Array.isArray(items) ? items.map(normalizeRecentFile) : []
  },

  async removeRecent(path: string): Promise<RecentFile[]> {
    const items = await WorkbenchAPI.RemoveRecent(path)
    return Array.isArray(items) ? items.map(normalizeRecentFile) : []
  },

  async clearRecent(): Promise<void> {
    await WorkbenchAPI.ClearRecent()
  },

  async supportedCharsets(): Promise<string[]> {
    const list = await WorkbenchAPI.SupportedCharsets()
    return Array.isArray(list) ? list : ['UTF-8', 'GB18030']
  },

  async builtinCleanRules(): Promise<BuiltinCleanDef[]> {
    const defs = await WorkbenchAPI.BuiltinCleanRules()
    return Array.isArray(defs) ? defs.map(normalizeBuiltinCleanDef) : []
  },

  subscribeSessionUpdated(listener: (event: SessionUpdatedEvent) => void): () => void {
    return Events.On(SESSION_UPDATED_EVENT, (ev) => {
      const data = ev?.data
      if (!data || typeof data !== 'object') return
      if (typeof data.sessionId !== 'string') return
      listener({
        sessionId: data.sessionId,
        revision: typeof data.revision === 'number' ? data.revision : 0,
        part: typeof data.part === 'string' ? data.part : '',
      })
    })
  },
}
