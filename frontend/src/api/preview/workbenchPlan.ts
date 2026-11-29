import {
  defaultNamingTemplateForSplit,
  getEffectiveDisposition,
  getEffectiveLevel,
  getEffectiveTitle,
  MANUAL_SPLIT_RULE_ID,
  renderNamingExample,
  validateDispositions,
} from '@/domain/workbench'
import type { HeadingLevel, Recipe } from '@/types/recipe'
import type {
  ManualSplit,
  OutlineNode,
  OutputPreviewResult,
  PlannedFile,
  SessionSnapshot,
} from '@/types/workbench'
import { PREVIEW_BOOK_LINES } from './fixtures/bookFixture'

export function manualSplitPreviewNodeId(line: number): string {
  return `m${String(line).padStart(6, '0')}`
}

export function applyPreviewManualSplits(
  baseNodes: readonly OutlineNode[],
  splits: readonly ManualSplit[],
): OutlineNode[] {
  if (splits.length === 0)
    return baseNodes.map((n) => ({ ...n, title: { ...n.title }, range: { ...n.range } }))
  const sorted = [...splits].sort((a, b) => a.line - b.line)
  const out: OutlineNode[] = []

  for (const node of baseNodes) {
    const inner = sorted.filter(
      (sp) => sp.line > node.range.startLine && sp.line <= node.range.endLine,
    )
    if (inner.length === 0) {
      out.push({ ...node, title: { ...node.title }, range: { ...node.range } })
      continue
    }
    const leftEnd = inner[0]!.line - 1
    const leftText = PREVIEW_BOOK_LINES.slice(node.range.startLine, leftEnd + 1).join('\n')
    const leftNode: OutlineNode = {
      ...node,
      kind: node.kind === 'full_text' ? 'front_matter' : node.kind,
      title: node.kind === 'full_text' ? { raw: '', display: '', line: -1 } : { ...node.title },
      range: {
        ...node.range,
        endLine: leftEnd,
        end: node.range.start + leftText.length,
      },
      runes: leftText.replace(/\s+/g, '').length,
    }
    out.push(leftNode)

    for (let i = 0; i < inner.length; i += 1) {
      const sp = inner[i]!
      const endLine = i + 1 < inner.length ? inner[i + 1]!.line - 1 : node.range.endLine
      const sliceLines = PREVIEW_BOOK_LINES.slice(sp.line, endLine + 1)
      const joined = sliceLines.join('\n')
      const rawLine = (PREVIEW_BOOK_LINES[sp.line] ?? '').trim()
      const display = sp.title?.trim() || rawLine || `L${sp.line + 1}`
      const level: HeadingLevel = sp.level ?? 3
      out.push({
        id: manualSplitPreviewNodeId(sp.line),
        kind: 'heading',
        title: { raw: rawLine, display, line: sp.line },
        level,
        range: {
          startLine: sp.line,
          endLine,
          start: sp.line * 40,
          end: sp.line * 40 + joined.length,
        },
        runes: joined.replace(/\s+/g, '').length,
        ruleId: MANUAL_SPLIT_RULE_ID,
        confidence: 1,
        disposition: 'include',
      })
    }
  }
  return out
}

export function rebuildPreviewPlan(session: SessionSnapshot, recipe?: Recipe) {
  const blockReason = validateDispositions(session.outline.nodes, session.edits)
  if (blockReason) {
    session.plan = null
    session.planError = blockReason
    return
  }
  session.planError = undefined
  const included = session.outline.nodes.filter(
    (n) => getEffectiveDisposition(n, session.edits) !== 'exclude',
  )
  let matched = included
  let matchedNodeIds: string[] | undefined
  if (recipe?.filter && recipe.filter.conditions.length > 0) {
    const filter = recipe.filter
    matched = included.filter((node) => {
      const titleText = getEffectiveTitle(node, session.edits)
      const bodyText = PREVIEW_BOOK_LINES.slice(node.range.startLine, node.range.endLine + 1).join(
        '\n',
      )
      const results = filter.conditions.map((cond) => {
        const hay =
          cond.scope === 'title'
            ? titleText
            : cond.scope === 'body'
              ? bodyText
              : `${titleText}\n${bodyText}`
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
      session.plan = null
      session.planError = 'plan.filter_empty'
      return
    }
    matchedNodeIds = matched.map((n) => n.id)
  }

  const format = recipe?.output.format ?? session.source.format
  const mode = recipe?.split.mode ?? 'none'
  const level = recipe?.split.level ?? 3
  const everyN = recipe?.split.n ?? 50
  const hasVolumes = session.outline.style !== 'flat'
  const groupByVolume = Boolean(recipe?.split.groupByVolume) && hasVolumes
  const sampleVol =
    session.outline.nodes.find((n) => n.kind === 'heading' && n.level === 2)?.title.display ?? ''
  const template =
    recipe?.output.naming.template?.trim() || defaultNamingTemplateForSplit(mode, { everyN })

  const groups: OutlineNode[][] = []
  if (mode === 'none') {
    groups.push(matched)
  } else if (mode === 'per_chapter') {
    for (const node of matched) groups.push([node])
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
    const firstTitle = group[0] ? getEffectiveTitle(group[0], session.edits) : session.source.name
    const lastTitle = group[group.length - 1]
      ? getEffectiveTitle(group[group.length - 1]!, session.edits)
      : firstTitle
    return {
      index: idx + 1,
      fileName: renderNamingExample(template, {
        name: session.source.name,
        index: idx + 1,
        total: count,
        title: firstTitle || session.source.name,
        last: lastTitle || session.source.name,
        volume: sampleVol,
        format,
        splitMode: mode,
        splitLevel: level,
        everyN,
        hasVolumes,
        groupByVolume,
      }),
      estimatedLen: Math.max(
        1024,
        group.reduce((sum, n) => sum + Math.max(256, n.runes * 3), 0),
      ),
      chapters: group.length,
      firstTitle,
      lastTitle,
      nodeIds: group.map((n) => n.id),
    }
  })

  if (format === 'md' && recipe?.output.markdown?.separateToc) {
    files.push({
      index: 0,
      fileName: `${session.source.name}_TOC.md`,
      estimatedLen: Math.max(256, files.length * 48),
      chapters: 0,
      isToc: true,
    })
  }

  const outputRoot =
    recipe?.output.location.mode === 'custom' && recipe.output.location.path
      ? recipe.output.location.path
      : '/Users/demo/Books'
  session.plan = {
    outputRoot,
    outputDir: files.length > 1 ? `${outputRoot}/${session.source.name}` : outputRoot,
    files,
    totalBytes: files.reduce((sum, f) => sum + f.estimatedLen, 0),
    matchedNodeIds,
  }
}

export function renderPreviewOutput(
  session: SessionSnapshot,
  recipe: Recipe,
  fileIndex: number,
  isToc: boolean,
  maxBytes: number,
): OutputPreviewResult {
  rebuildPreviewPlan(session, recipe)
  const files = session.plan?.files ?? []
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
    fullText = `# ${session.source.name}\n\n${tocLines.join('\n')}\n`
  } else {
    const idSet = new Set(target.nodeIds ?? [])
    const nodes = session.outline.nodes.filter((n) => idSet.has(n.id))
    const chunks: string[] = []
    if (format === 'md' && recipe.output.markdown?.bookTitle) {
      chunks.push(`# ${session.source.name}`)
    }
    for (const node of nodes) {
      const title = getEffectiveTitle(node, session.edits)
      const level = getEffectiveLevel(node, session.edits)
      const rawLines = PREVIEW_BOOK_LINES.slice(node.range.startLine, node.range.endLine + 1)
      if (format === 'md') {
        const headingDepth = Math.min(
          6,
          Math.max(1, level - 1 + (recipe.output.markdown?.bookTitle ? 1 : 0)),
        )
        const body = rawLines.slice(node.title.line >= 0 ? 1 : 0).filter((l) => l.trim().length > 0)
        chunks.push([`${'#'.repeat(headingDepth)} ${title}`, ...body].join('\n\n'))
      } else {
        chunks.push(rawLines.join('\n'))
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
