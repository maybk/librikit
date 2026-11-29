import type {
  BookMetadataPatch,
  RecentFile,
  RecentSummary,
  SessionSnapshot,
} from '@/types/workbench'
import { PREVIEW_RECENT_FILES } from './fixtures/bookFixture'
import { parsePreviewBookFilename } from './fixtures/bookMeta'

let recentFiles: RecentFile[] = PREVIEW_RECENT_FILES.map((item) => ({
  ...item,
  summary: item.summary ? { ...item.summary } : undefined,
}))

export function resetPreviewRecentFiles() {
  recentFiles = PREVIEW_RECENT_FILES.map((item) => ({
    ...item,
    summary: item.summary ? { ...item.summary } : undefined,
  }))
}

function buildPreviewSummary(snap: SessionSnapshot): RecentSummary {
  return {
    encoding: snap.source.encoding.charset,
    chapters: snap.stats.chapters,
    runes: snap.stats.runes,
    diagnosticsCount: snap.diagnostics.length,
    hasErrors: snap.diagnostics.some((d) => d.severity === 'error'),
  }
}

export function listPreviewRecentFiles(): RecentFile[] {
  return recentFiles.map((item) => ({
    ...item,
    summary: item.summary ? { ...item.summary } : undefined,
  }))
}

export function recordPreviewRecent(snap: SessionSnapshot, explicitMeta?: BookMetadataPatch) {
  if (snap.isMerge || !snap.source.path) return
  const existing = recentFiles.find((r) => r.path === snap.source.path)
  const parsed = parsePreviewBookFilename(snap.source.path)
  const fallbackName = parsed.name || snap.source.name

  let name = fallbackName
  let author = parsed.author
  let genre = ''
  if (explicitMeta) {
    name = explicitMeta.name.trim() || fallbackName
    author = explicitMeta.author.trim()
    genre = explicitMeta.genre.trim()
  } else if (existing) {
    name = existing.name.trim() || fallbackName
    author = existing.author ?? ''
    genre = existing.genre ?? ''
  }

  const entry: RecentFile = {
    path: snap.source.path,
    name,
    author: author || undefined,
    genre: genre || undefined,
    format: snap.source.format,
    size: snap.source.size,
    openedAt: new Date().toISOString(),
    summary: buildPreviewSummary(snap),
  }
  recentFiles = [entry, ...recentFiles.filter((r) => r.path !== entry.path)].slice(0, 12)
}

export function updatePreviewRecentSummary(snap: SessionSnapshot) {
  if (snap.isMerge || !snap.source.path) return
  const summary = buildPreviewSummary(snap)
  recentFiles = recentFiles.map((item) =>
    item.path === snap.source.path ? { ...item, summary } : item,
  )
}

export function updatePreviewRecentMetadata(path: string, patch: BookMetadataPatch): RecentFile[] {
  const name = patch.name.trim()
  if (!name) {
    throw new Error(JSON.stringify({ code: 'invalid_config' }))
  }
  const idx = recentFiles.findIndex((item) => item.path === path)
  if (idx < 0) {
    throw new Error(JSON.stringify({ code: 'not_found' }))
  }
  const author = patch.author.trim()
  const genre = patch.genre.trim()
  recentFiles = recentFiles.map((item, i) =>
    i === idx
      ? {
          ...item,
          name,
          author: author || undefined,
          genre: genre || undefined,
        }
      : item,
  )
  return listPreviewRecentFiles()
}

export function removePreviewRecentFile(path: string): RecentFile[] {
  recentFiles = recentFiles.filter((r) => r.path !== path)
  return listPreviewRecentFiles()
}

export function clearPreviewRecentFiles() {
  recentFiles = []
}
