import type { WorkbenchPort } from '@/api/ports'
import type { CleanSpec, HeadingLevel, Recipe, RecognitionSpec } from '@/types/recipe'
import type {
  BookMetadataPatch,
  BuiltinCleanDef,
  Disposition,
  ManualSplit,
  OutlineNode,
  OutputPreviewResult,
  Range,
  ReadRangeResult,
  ReadWindowResult,
  RecentFile,
  SessionSnapshot,
  SessionUpdatedEvent,
} from '@/types/workbench'
import { deepClone } from '@/utils/clone'
import { validateRecognitionSpec } from '@/validate/recipe'
import {
  createPreviewCleanReport,
  createPreviewSnapshot,
  PREVIEW_BUILTIN_CLEAN_DEFS,
  PREVIEW_SUPPORTED_CHARSETS,
} from './fixtures/bookFixture'
import { parsePreviewBookFilename } from './fixtures/bookMeta'
import { addPreviewTask } from './tasks'
import {
  applyPreviewManualSplits,
  manualSplitPreviewNodeId,
  rebuildPreviewPlan,
  renderPreviewOutput,
} from './workbenchPlan'
import { readPreviewRange, readPreviewWindow } from './workbenchRead'
import {
  clearPreviewRecentFiles,
  listPreviewRecentFiles,
  recordPreviewRecent,
  removePreviewRecentFile,
  resetPreviewRecentFiles,
  updatePreviewRecentMetadata,
  updatePreviewRecentSummary,
} from './workbenchRecent'

interface PreviewSessionEntry {
  snapshot: SessionSnapshot
  baseNodes: OutlineNode[]
  manualSplits: ManualSplit[]
}

const sessions = new Map<string, PreviewSessionEntry>()
const sessionListeners = new Set<(event: SessionUpdatedEvent) => void>()

export function resetPreviewWorkbench() {
  sessions.clear()
  resetPreviewRecentFiles()
}

export function registerPreviewSession(snapshot: SessionSnapshot) {
  const cloned = deepClone(snapshot)
  sessions.set(cloned.id, {
    snapshot: cloned,
    baseNodes: deepClone(cloned.outline.nodes),
    manualSplits: deepClone(cloned.manualSplits ?? []),
  })
}

function requireEntry(sessionId: string): PreviewSessionEntry {
  const entry = sessions.get(sessionId)
  if (!entry) throw new Error(JSON.stringify({ code: 'session.not_found' }))
  return entry
}

function emitUpdated(session: SessionSnapshot, part: string) {
  for (const listener of sessionListeners) {
    listener({ sessionId: session.id, revision: session.revision, part })
  }
}

export const workbenchApi: WorkbenchPort = {
  async open(path: string, encoding = ''): Promise<SessionSnapshot> {
    const snap = createPreviewSnapshot(path, { encoding: encoding || undefined })
    registerPreviewSession(snap)
    recordPreviewRecent(snap)
    emitUpdated(snap, 'open')
    return deepClone(snap)
  },

  async close(sessionId: string): Promise<void> {
    sessions.delete(sessionId)
  },

  async setEncoding(
    sessionId: string,
    charset: string,
    _spec: RecognitionSpec,
  ): Promise<SessionSnapshot> {
    const entry = requireEntry(sessionId)
    const s = entry.snapshot
    if (s.isMerge) {
      throw new Error(JSON.stringify({ code: 'recipe.invalid' }))
    }
    s.source.encoding = { charset, confidence: 1, method: 'manual' }
    s.revision += 1
    updatePreviewRecentSummary(s)
    emitUpdated(s, 'encoding')
    return deepClone(s)
  },

  async recognize(sessionId: string, spec: RecognitionSpec): Promise<SessionSnapshot> {
    if (validateRecognitionSpec(spec)) {
      throw new Error(JSON.stringify({ code: 'recipe.invalid' }))
    }
    const entry = requireEntry(sessionId)
    const s = entry.snapshot
    s.outline.nodes = applyPreviewManualSplits(entry.baseNodes, entry.manualSplits)
    s.manualSplits = deepClone(entry.manualSplits)
    s.revision += 1
    updatePreviewRecentSummary(s)
    emitUpdated(s, 'outline')
    return deepClone(s)
  },

  async setDispositions(
    sessionId: string,
    updates: Record<string, Disposition>,
  ): Promise<SessionSnapshot> {
    const s = requireEntry(sessionId).snapshot
    for (const [nodeId, disp] of Object.entries(updates)) {
      s.edits[nodeId] = { ...s.edits[nodeId], disposition: disp }
      const node = s.outline.nodes.find((n) => n.id === nodeId)
      if (node) node.disposition = disp
    }
    s.revision += 1
    rebuildPreviewPlan(s)
    emitUpdated(s, 'edits')
    return deepClone(s)
  },

  async editNode(
    sessionId: string,
    nodeId: string,
    title: string | null,
    level: HeadingLevel | null,
  ): Promise<SessionSnapshot> {
    const s = requireEntry(sessionId).snapshot
    const prev = s.edits[nodeId] ?? {}
    s.edits[nodeId] = {
      ...prev,
      titleOverride: title !== null ? title : prev.titleOverride,
      levelOverride: level !== null ? level : prev.levelOverride,
    }
    const node = s.outline.nodes.find((n) => n.id === nodeId)
    if (node) {
      if (title !== null) node.title.display = title
      if (level !== null) node.level = level
    }
    s.revision += 1
    emitUpdated(s, 'edits')
    return deepClone(s)
  },

  async addManualSplit(
    sessionId: string,
    line: number,
    title: string,
    level: HeadingLevel,
  ): Promise<SessionSnapshot> {
    const entry = requireEntry(sessionId)
    const s = entry.snapshot
    const host = s.outline.nodes.find((n) => line > n.range.startLine && line <= n.range.endLine)
    if (!host) {
      throw new Error(JSON.stringify({ code: 'recipe.invalid' }))
    }
    const filtered = entry.manualSplits.filter((sp) => sp.line !== line)
    filtered.push({ line, title: title.trim() || undefined, level })
    filtered.sort((a, b) => a.line - b.line)
    entry.manualSplits = filtered
    s.outline.nodes = applyPreviewManualSplits(entry.baseNodes, entry.manualSplits)
    s.manualSplits = deepClone(entry.manualSplits)
    s.stats.chapters = s.outline.nodes.filter((n) => n.kind !== 'front_matter').length
    s.revision += 1
    rebuildPreviewPlan(s)
    emitUpdated(s, 'outline')
    return deepClone(s)
  },

  async removeManualSplit(sessionId: string, line: number): Promise<SessionSnapshot> {
    const entry = requireEntry(sessionId)
    const s = entry.snapshot
    const next = entry.manualSplits.filter((sp) => sp.line !== line)
    if (next.length === entry.manualSplits.length) {
      throw new Error(JSON.stringify({ code: 'not_found' }))
    }
    entry.manualSplits = next
    delete s.edits[manualSplitPreviewNodeId(line)]
    s.outline.nodes = applyPreviewManualSplits(entry.baseNodes, entry.manualSplits)
    s.manualSplits = deepClone(entry.manualSplits)
    s.stats.chapters = s.outline.nodes.filter((n) => n.kind !== 'front_matter').length
    s.revision += 1
    rebuildPreviewPlan(s)
    emitUpdated(s, 'outline')
    return deepClone(s)
  },

  async previewClean(
    sessionId: string,
    spec: CleanSpec,
    _fullScan: boolean,
  ): Promise<SessionSnapshot> {
    const s = requireEntry(sessionId).snapshot
    const enabledIds = new Set(
      (spec.rules ?? []).filter((r) => r.enabled).map((r) => r.ref || r.id || ''),
    )
    const base = createPreviewCleanReport()
    s.clean = {
      ...base,
      rules: base.rules.filter((r) => enabledIds.size === 0 || enabledIds.has(r.ruleId)),
      samples: (base.samples ?? []).filter(
        (item) => enabledIds.size === 0 || enabledIds.has(item.ruleId),
      ),
    }
    s.revision += 1
    emitUpdated(s, 'clean')
    return deepClone(s)
  },

  async previewPlan(sessionId: string, recipe: Recipe): Promise<SessionSnapshot> {
    const s = requireEntry(sessionId).snapshot
    s.revision += 1
    rebuildPreviewPlan(s, recipe)
    emitUpdated(s, 'plan')
    return deepClone(s)
  },

  async previewOutput(
    sessionId: string,
    recipe: Recipe,
    fileIndex: number,
    isToc: boolean,
    maxBytes = 128 * 1024,
  ): Promise<OutputPreviewResult> {
    const s = requireEntry(sessionId).snapshot
    return renderPreviewOutput(s, recipe, fileIndex, isToc, maxBytes)
  },

  async readRange(
    sessionId: string,
    range: Range,
    maxBytes = 256 * 1024,
  ): Promise<ReadRangeResult> {
    requireEntry(sessionId)
    return readPreviewRange(range, maxBytes)
  },

  async readWindow(
    sessionId: string,
    range: Range,
    fromLine: number,
    maxLines = 400,
    maxBytes = 256 * 1024,
  ): Promise<ReadWindowResult> {
    requireEntry(sessionId)
    return readPreviewWindow(range, fromLine, maxLines, maxBytes)
  },

  async execute(sessionId: string, recipe: Recipe) {
    const s = requireEntry(sessionId).snapshot
    rebuildPreviewPlan(s, recipe)
    const now = new Date().toISOString()
    const files = (s.plan?.files ?? []).map((f) => ({
      path: `${s.plan?.outputDir ?? '/Users/demo/Books'}/${f.fileName}`,
      fileName: f.fileName,
      size: f.estimatedLen,
      segmentIndex: f.index,
    }))
    return addPreviewTask({
      id: `task-${Date.now()}`,
      kind: s.isMerge ? 'merge' : 'single',
      name: s.source.name,
      status: 'completed',
      stage: 'done',
      progress: 100,
      revision: 2,
      attempt: 1,
      sourcePath: s.source.path,
      encoding: s.source.encoding.charset,
      recipe: deepClone(recipe),
      edits: deepClone(s.edits),
      manualSplits: deepClone(s.manualSplits ?? []),
      outputDir: s.plan?.outputDir,
      files,
      totalSize: files.reduce((sum, f) => sum + f.size, 0),
      createdAt: now,
      updatedAt: now,
      finishedAt: now,
    })
  },

  async listRecent(): Promise<RecentFile[]> {
    return listPreviewRecentFiles()
  },

  async parseBookFilename(path: string): Promise<BookMetadataPatch> {
    return parsePreviewBookFilename(path)
  },

  async addRecentBook(path: string, meta: BookMetadataPatch): Promise<RecentFile[]> {
    const snap = createPreviewSnapshot(path)
    recordPreviewRecent(snap, meta)
    return listPreviewRecentFiles()
  },

  async updateRecentMetadata(path: string, patch: BookMetadataPatch): Promise<RecentFile[]> {
    return updatePreviewRecentMetadata(path, patch)
  },

  async removeRecent(path: string): Promise<RecentFile[]> {
    return removePreviewRecentFile(path)
  },

  async clearRecent(): Promise<void> {
    clearPreviewRecentFiles()
  },

  async supportedCharsets(): Promise<string[]> {
    return [...PREVIEW_SUPPORTED_CHARSETS]
  },

  async builtinCleanRules(): Promise<BuiltinCleanDef[]> {
    return PREVIEW_BUILTIN_CLEAN_DEFS.map((d) => deepClone(d))
  },

  subscribeSessionUpdated(listener: (event: SessionUpdatedEvent) => void): () => void {
    sessionListeners.add(listener)
    return () => {
      sessionListeners.delete(listener)
    }
  },
}
