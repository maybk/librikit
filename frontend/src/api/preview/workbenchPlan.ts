import { defaultNamingTemplateForSplit, renderNamingExample } from '@/domain/workbench'
import type { Recipe } from '@/types/recipe'
import type { TaskRecord } from '@/types/task'
import type {
  BookPlanResult,
  ChapterEntry,
  OutputPreviewResult,
  PlannedFile,
} from '@/types/workbench'
import { deepClone } from '@/utils/clone'
import type { PreviewBookRecord } from './fixtures/bookFixture'

export function buildPreviewPlan(record: PreviewBookRecord, recipe: Recipe): BookPlanResult {
  const chapters = record.outline.chapters
  if (chapters.length === 0) {
    return {
      bookId: record.book.id,
      bookRevision: record.book.revision,
      plan: null,
      planError: 'plan.no_chapters',
    }
  }

  let matched = chapters
  let matchedNodeIds: string[] | undefined
  if (recipe.filter && recipe.filter.conditions.length > 0) {
    const filter = recipe.filter
    matched = chapters.filter((ch) => {
      const body = record.bodies.get(ch.id) ?? ''
      const results = filter.conditions.map((cond) => {
        const hay =
          cond.scope === 'title' ? ch.title : cond.scope === 'body' ? body : `${ch.title}\n${body}`
        const kw = cond.keyword.trim()
        if (!kw) return true
        const hit = cond.caseSensitive
          ? hay.includes(kw)
          : hay.toLowerCase().includes(kw.toLowerCase())
        return cond.match === 'not_contains' ? !hit : hit
      })
      return filter.operator === 'AND' ? results.every(Boolean) : results.some(Boolean)
    })
    if (matched.length === 0) {
      return {
        bookId: record.book.id,
        bookRevision: record.book.revision,
        plan: null,
        planError: 'plan.filter_empty',
      }
    }
    matchedNodeIds = matched.map((ch) => ch.id)
  }

  const format = recipe.output.format ?? record.book.source.format
  const mode = recipe.split.mode ?? 'none'
  const level = recipe.split.level ?? 3
  const everyN = recipe.split.n ?? 50
  const hasVolumes = record.book.outlineStyle !== 'flat'
  const groupByVolume = Boolean(recipe.split.groupByVolume) && hasVolumes
  const sampleVol = chapters.find((ch) => ch.kind === 'heading' && ch.level === 2)?.title ?? ''
  const template =
    recipe.output.naming.template?.trim() || defaultNamingTemplateForSplit(mode, { everyN })

  const groups: ChapterEntry[][] = []
  if (mode === 'none') {
    groups.push(matched)
  } else if (mode === 'per_chapter') {
    for (const ch of matched) groups.push([ch])
  } else if (mode === 'every_n') {
    const step = Math.max(1, everyN)
    for (let i = 0; i < matched.length; i += step) {
      groups.push(matched.slice(i, i + step))
    }
  } else {
    const mid = Math.max(1, Math.ceil(matched.length / 2))
    groups.push(matched.slice(0, mid))
    if (mid < matched.length) groups.push(matched.slice(mid))
  }

  const count = groups.length
  const files: PlannedFile[] = groups.map((group, idx) => {
    const firstTitle = group[0]?.title || record.book.name
    const lastTitle = group[group.length - 1]?.title || firstTitle
    return {
      index: idx + 1,
      fileName: renderNamingExample(template, {
        name: record.book.name,
        index: idx + 1,
        total: count,
        title: firstTitle,
        last: lastTitle,
        volume: sampleVol,
        format,
        splitMode: mode,
        splitLevel: level,
        everyN,
        hasVolumes,
        groupByVolume,
      }),
      estimatedLen: Math.max(
        512,
        group.reduce((sum, ch) => sum + Math.max(128, ch.bytes + ch.title.length * 3), 0),
      ),
      chapters: group.length,
      firstTitle,
      lastTitle,
      nodeIds: group.map((ch) => ch.id),
    }
  })

  if (format === 'md' && recipe.output.markdown?.separateToc) {
    files.push({
      index: 0,
      fileName: `${record.book.name}_TOC.md`,
      estimatedLen: Math.max(256, files.length * 48),
      chapters: 0,
      isToc: true,
    })
  }

  const outputRoot =
    recipe.output.location.mode === 'custom' && recipe.output.location.path
      ? recipe.output.location.path
      : record.book.source.originDir || '/Users/demo/Books'
  return {
    bookId: record.book.id,
    bookRevision: record.book.revision,
    plan: {
      outputRoot,
      outputDir: files.length > 1 ? `${outputRoot}/${record.book.name}` : outputRoot,
      files,
      totalBytes: files.reduce((sum, f) => sum + f.estimatedLen, 0),
      matchedNodeIds,
    },
  }
}

export function renderPreviewOutput(
  record: PreviewBookRecord,
  recipe: Recipe,
  fileIndex: number,
  isToc: boolean,
  maxBytes: number,
): OutputPreviewResult {
  const planRes = buildPreviewPlan(record, recipe)
  const files = planRes.plan?.files ?? []
  const target = files.find((f) => Boolean(f.isToc) === isToc && f.index === fileIndex)
  if (!target) {
    throw new Error(JSON.stringify({ code: 'recipe.invalid' }))
  }
  const format = recipe.output.format
  const encoding = recipe.output.encoding || 'UTF-8'
  const lineEnding = recipe.output.lineEnding === 'CRLF' ? 'CRLF' : 'LF'

  let fullText = ''
  if (isToc) {
    const tocLines = files
      .filter((f) => !f.isToc)
      .map((f) => `- [${f.firstTitle || f.fileName}](${f.fileName})`)
    fullText = `# ${record.book.name}\n\n${tocLines.join('\n')}\n`
  } else {
    const idSet = new Set(target.nodeIds ?? [])
    const chapters = record.outline.chapters.filter((ch) => idSet.has(ch.id))
    const chunks: string[] = []
    if (format === 'md' && recipe.output.markdown?.bookTitle) {
      chunks.push(`# ${record.book.name}`)
    }
    for (const ch of chapters) {
      const body = record.bodies.get(ch.id) ?? ''
      const bodyLines = body ? body.split('\n') : []
      if (format === 'md') {
        const headingDepth = Math.min(
          6,
          Math.max(1, ch.level - 1 + (recipe.output.markdown?.bookTitle ? 1 : 0)),
        )
        const paras = bodyLines.filter((l) => l.trim().length > 0)
        const parts = ch.hasTitleLine
          ? [`${'#'.repeat(headingDepth)} ${ch.title}`, ...paras]
          : paras
        chunks.push(parts.join('\n\n'))
      } else {
        const parts = ch.hasTitleLine ? [ch.title, ...bodyLines] : bodyLines
        chunks.push(parts.join('\n'))
      }
    }
    fullText = chunks.join('\n\n')
  }

  const limit = Math.max(1, maxBytes)
  const truncated = fullText.length > limit
  return {
    fileIndex: target.index,
    fileName: target.fileName,
    isToc: Boolean(target.isToc),
    format,
    encoding,
    lineEnding,
    text: truncated ? fullText.slice(0, limit) : fullText,
    truncated,
    estimatedLen: target.estimatedLen,
    chapters: target.chapters,
    firstTitle: target.firstTitle,
    lastTitle: target.lastTitle,
  }
}

export function buildPreviewExportTask(rec: PreviewBookRecord, recipe: Recipe): TaskRecord {
  const planRes = buildPreviewPlan(rec, recipe)
  if (!planRes.plan || planRes.planError) {
    throw new Error(JSON.stringify({ code: planRes.planError || 'recipe.invalid' }))
  }
  const now = new Date().toISOString()
  const files = planRes.plan.files.map((f) => ({
    path: `${planRes.plan!.outputDir}/${f.fileName}`,
    fileName: f.fileName,
    size: f.estimatedLen,
    segmentIndex: f.index,
  }))
  return {
    id: `task-${Date.now()}`,
    bookId: rec.book.id,
    kind: 'single',
    name: rec.book.name,
    status: 'completed',
    stage: 'write',
    progress: 100,
    revision: 2,
    attempt: 1,
    outputFormat: recipe.output.format,
    splitMode: recipe.split.mode,
    sourcePath: rec.book.source.originPath,
    encoding: rec.book.source.encoding.charset,
    recipe: deepClone(recipe),
    outputDir: planRes.plan.outputDir,
    files,
    fileCount: files.length,
    totalSize: files.reduce((sum, f) => sum + f.size, 0),
    createdAt: now,
    updatedAt: now,
    finishedAt: now,
  }
}
