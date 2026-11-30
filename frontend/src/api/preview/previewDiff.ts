import type { DiffHunk, DiffInlineSpan, DiffLine, DiffOp } from '@/types/workbench'

const DEFAULT_CONTEXT_LINES = 3

interface LineEdit {
  op: DiffOp
  oldLine: number
  newLine: number
  text: string
}

function splitLines(text: string): string[] {
  const norm = text.replace(/\r\n/g, '\n').replace(/\r/g, '\n')
  if (!norm) return []
  return norm.split('\n')
}

function computeLineEdits(a: string[], b: string[]): LineEdit[] {
  const n = a.length
  const m = b.length
  if (n === 0 && m === 0) return []
  if (n === 0) {
    return b.map((text, j) => ({ op: 'insert', oldLine: -1, newLine: j, text }))
  }
  if (m === 0) {
    return a.map((text, i) => ({ op: 'delete', oldLine: i, newLine: -1, text }))
  }

  let prefix = 0
  while (prefix < n && prefix < m && a[prefix] === b[prefix]) prefix += 1
  let suffix = 0
  while (suffix < n - prefix && suffix < m - prefix && a[n - 1 - suffix] === b[m - 1 - suffix]) {
    suffix += 1
  }

  const midA = a.slice(prefix, n - suffix)
  const midB = b.slice(prefix, m - suffix)
  const rows = midA.length
  const cols = midB.length

  const out: LineEdit[] = []
  for (let i = 0; i < prefix; i += 1) {
    out.push({ op: 'equal', oldLine: i, newLine: i, text: a[i]! })
  }

  if (rows * cols > 120_000) {
    for (let i = 0; i < rows; i += 1) {
      out.push({ op: 'delete', oldLine: prefix + i, newLine: -1, text: midA[i]! })
    }
    for (let j = 0; j < cols; j += 1) {
      out.push({ op: 'insert', oldLine: -1, newLine: prefix + j, text: midB[j]! })
    }
  } else {
    const dp: Int32Array[] = Array.from({ length: rows + 1 }, () => new Int32Array(cols + 1))
    for (let i = rows - 1; i >= 0; i -= 1) {
      for (let j = cols - 1; j >= 0; j -= 1) {
        dp[i]![j] =
          midA[i] === midB[j] ? dp[i + 1]![j + 1]! + 1 : Math.max(dp[i + 1]![j]!, dp[i]![j + 1]!)
      }
    }
    let i = 0
    let j = 0
    while (i < rows && j < cols) {
      if (midA[i] === midB[j]) {
        out.push({
          op: 'equal',
          oldLine: prefix + i,
          newLine: prefix + j,
          text: midA[i]!,
        })
        i += 1
        j += 1
      } else if (dp[i + 1]![j]! >= dp[i]![j + 1]!) {
        out.push({ op: 'delete', oldLine: prefix + i, newLine: -1, text: midA[i]! })
        i += 1
      } else {
        out.push({ op: 'insert', oldLine: -1, newLine: prefix + j, text: midB[j]! })
        j += 1
      }
    }
    while (i < rows) {
      out.push({ op: 'delete', oldLine: prefix + i, newLine: -1, text: midA[i]! })
      i += 1
    }
    while (j < cols) {
      out.push({ op: 'insert', oldLine: -1, newLine: prefix + j, text: midB[j]! })
      j += 1
    }
  }

  for (let k = 0; k < suffix; k += 1) {
    const oi = n - suffix + k
    const ni = m - suffix + k
    out.push({ op: 'equal', oldLine: oi, newLine: ni, text: a[oi]! })
  }
  return out
}

function buildInlineSpans(
  oldText: string,
  newText: string,
): { oldSpans: DiffInlineSpan[]; newSpans: DiffInlineSpan[] } {
  const oldChars = Array.from(oldText)
  const newChars = Array.from(newText)
  let pre = 0
  while (pre < oldChars.length && pre < newChars.length && oldChars[pre] === newChars[pre]) {
    pre += 1
  }
  let suf = 0
  while (
    suf < oldChars.length - pre &&
    suf < newChars.length - pre &&
    oldChars[oldChars.length - 1 - suf] === newChars[newChars.length - 1 - suf]
  ) {
    suf += 1
  }
  const makeSpans = (chars: string[], op: 'delete' | 'insert'): DiffInlineSpan[] => {
    const spans: DiffInlineSpan[] = []
    if (pre > 0) spans.push({ op: 'equal', text: chars.slice(0, pre).join('') })
    const mid = chars.slice(pre, chars.length - suf).join('')
    if (mid) spans.push({ op, text: mid })
    if (suf > 0) spans.push({ op: 'equal', text: chars.slice(chars.length - suf).join('') })
    return spans
  }
  return {
    oldSpans: makeSpans(oldChars, 'delete'),
    newSpans: makeSpans(newChars, 'insert'),
  }
}

function annotateInlineSpans(lines: DiffLine[]): void {
  let i = 0
  while (i < lines.length) {
    if (lines[i]!.op !== 'delete') {
      i += 1
      continue
    }
    const delStart = i
    while (i < lines.length && lines[i]!.op === 'delete') i += 1
    const delEnd = i
    const insStart = i
    while (i < lines.length && lines[i]!.op === 'insert') i += 1
    const insEnd = i
    const pairs = Math.min(delEnd - delStart, insEnd - insStart)
    for (let k = 0; k < pairs; k += 1) {
      const delLine = lines[delStart + k]!
      const insLine = lines[insStart + k]!
      const { oldSpans, newSpans } = buildInlineSpans(delLine.text, insLine.text)
      delLine.spans = oldSpans
      insLine.spans = newSpans
    }
  }
}

export function comparePreviewText(
  original: string,
  current: string,
): {
  changed: boolean
  addedLines: number
  deletedLines: number
  hunks: DiffHunk[]
} {
  const oldLines = splitLines(original)
  const newLines = splitLines(current)
  const edits = computeLineEdits(oldLines, newLines)

  const oldPosBefore = new Int32Array(edits.length)
  const newPosBefore = new Int32Array(edits.length)
  const changedIndices: number[] = []
  let addedLines = 0
  let deletedLines = 0
  let oPos = 0
  let nPos = 0
  for (let i = 0; i < edits.length; i += 1) {
    oldPosBefore[i] = oPos
    newPosBefore[i] = nPos
    const e = edits[i]!
    if (e.op !== 'insert') oPos += 1
    if (e.op !== 'delete') nPos += 1
    if (e.op === 'insert') {
      addedLines += 1
      changedIndices.push(i)
    } else if (e.op === 'delete') {
      deletedLines += 1
      changedIndices.push(i)
    }
  }
  if (changedIndices.length === 0) {
    return { changed: false, addedLines: 0, deletedLines: 0, hunks: [] }
  }

  const ranges: Array<[number, number]> = []
  for (const idx of changedIndices) {
    const start = Math.max(0, idx - DEFAULT_CONTEXT_LINES)
    const end = Math.min(edits.length - 1, idx + DEFAULT_CONTEXT_LINES)
    const prev = ranges[ranges.length - 1]
    if (prev && start <= prev[1] + 1) {
      prev[1] = Math.max(prev[1], end)
    } else {
      ranges.push([start, end])
    }
  }

  const hunks: DiffHunk[] = ranges.map(([start, end], index) => {
    const lines: DiffLine[] = edits.slice(start, end + 1).map((e) => ({ ...e }))
    annotateInlineSpans(lines)
    const oldCount = lines.filter((l) => l.op !== 'insert').length
    const newCount = lines.filter((l) => l.op !== 'delete').length
    return {
      index,
      oldStart: oldPosBefore[start]!,
      oldLines: oldCount,
      newStart: newPosBefore[start]!,
      newLines: newCount,
      lines,
    }
  })

  return { changed: true, addedLines, deletedLines, hunks }
}

export function revertPreviewHunk(
  original: string,
  current: string,
  hunkIndex: number,
): string | null {
  const oldLines = splitLines(original)
  const newLines = splitLines(current)
  const res = comparePreviewText(original, current)
  if (hunkIndex < 0 || hunkIndex >= res.hunks.length) return null
  const hunk = res.hunks[hunkIndex]!
  if (
    hunk.oldStart < 0 ||
    hunk.oldStart + hunk.oldLines > oldLines.length ||
    hunk.newStart < 0 ||
    hunk.newStart + hunk.newLines > newLines.length
  ) {
    return null
  }
  const result = [
    ...newLines.slice(0, hunk.newStart),
    ...oldLines.slice(hunk.oldStart, hunk.oldStart + hunk.oldLines),
    ...newLines.slice(hunk.newStart + hunk.newLines),
  ]
  if (result.length === 0) return ''
  if (result.length === oldLines.length && result.every((line, idx) => line === oldLines[idx])) {
    return original.replace(/\r\n/g, '\n').replace(/\r/g, '\n')
  }
  return result.join('\n')
}
