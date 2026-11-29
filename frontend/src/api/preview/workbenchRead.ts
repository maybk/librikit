import type { Range, ReadRangeResult, ReadWindowResult } from '@/types/workbench'
import { PREVIEW_BOOK_LINES } from './fixtures/bookFixture'

/** 在浏览器预览模式下按范围读取原文文本。 */
export function readPreviewRange(range: Range, maxBytes = 256 * 1024): ReadRangeResult {
  const start = Math.max(0, range.startLine)
  const end = Math.min(PREVIEW_BOOK_LINES.length - 1, range.endLine)
  const joined = PREVIEW_BOOK_LINES.slice(start, end + 1).join('\n')
  const truncated = joined.length > maxBytes
  return {
    text: truncated ? joined.slice(0, maxBytes) : joined,
    truncated,
  }
}

/** 在浏览器预览模式下按整行边界分页读取有界原文窗口。 */
export function readPreviewWindow(
  range: Range,
  fromLine: number,
  maxLines = 400,
  maxBytes = 256 * 1024,
): ReadWindowResult {
  const rangeStart = Math.max(0, range.startLine)
  const rangeEnd = Math.min(PREVIEW_BOOK_LINES.length - 1, range.endLine)
  if (rangeStart > rangeEnd) {
    return {
      startLine: rangeStart,
      endLine: rangeStart - 1,
      totalLines: 0,
      text: '',
      hasPrev: false,
      truncated: false,
      nextLine: -1,
    }
  }
  const start = Math.min(Math.max(fromLine, rangeStart), rangeEnd)
  const limitLines = Math.min(500, Math.max(1, maxLines))
  const limitBytes = Math.min(256 * 1024, Math.max(1, maxBytes))
  const picked: string[] = []
  let bytes = 0
  let endLine = start - 1
  let truncated = false
  let nextLine = -1

  for (let i = start; i <= rangeEnd; i += 1) {
    if (picked.length >= limitLines) {
      truncated = true
      nextLine = i
      break
    }
    const lineText = PREVIEW_BOOK_LINES[i] ?? ''
    const add = lineText.length + (picked.length > 0 ? 1 : 0)
    if (picked.length > 0 && bytes + add > limitBytes) {
      truncated = true
      nextLine = i
      break
    }
    picked.push(lineText)
    bytes += add
    endLine = i
  }

  return {
    startLine: start,
    endLine,
    totalLines: rangeEnd - rangeStart + 1,
    text: picked.join('\n'),
    hasPrev: start > rangeStart,
    truncated,
    nextLine,
  }
}
