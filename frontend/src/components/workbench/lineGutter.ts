export const LEADING_SPACE_RE = /^[\t \u00A0\u3000]+/

const FALLBACK_CONTAINER_WIDTH = 480
const MONO_HORIZONTAL_CHROME_PX = 80
const READING_HORIZONTAL_CHROME_PX = 92
const MIN_TEXT_WIDTH_PX = 200

export interface LineHeightEstimateOptions {
  monoFont: boolean
  isTitle?: boolean
  containerWidth?: number
}

/** 根据可见区最大行号位数返回等宽行号槽宽度类，兼顾紧凑空间与大文件行号不裁切。 */
export function getLineGutterWidthClass(maxLine: number): string {
  if (maxLine < 100) return 'w-6'
  if (maxLine < 1000) return 'w-7'
  if (maxLine < 10000) return 'w-9'
  if (maxLine < 100000) return 'w-11'
  return 'w-14'
}

function measureEmWidth(text: string, asciiRatio: number): number {
  let width = 0
  for (let i = 0; i < text.length; i++) {
    width += text.charCodeAt(i) <= 0x7f ? asciiRatio : 1
  }
  return width
}

function estimateWrappedHeight(
  text: string,
  textWidth: number,
  fontPx: number,
  lineHeightPx: number,
  paddingYPx: number,
  asciiRatio: number,
): number {
  const visualLines = Math.max(
    1,
    Math.ceil((measureEmWidth(text, asciiRatio) * fontPx) / textWidth),
  )
  return visualLines * lineHeightPx + paddingYPx
}

/**
 * 估算单行预览文本的初始渲染高度（像素），使虚拟列表首帧高度贴近真实折行排版，
 * 避免切章时先按固定行高挤压再二次弹开的跳动闪烁。
 */
export function estimateSourceLineHeight(
  rawText: string,
  options: LineHeightEstimateOptions,
): number {
  const containerWidth =
    options.containerWidth && options.containerWidth > 0
      ? options.containerWidth
      : FALLBACK_CONTAINER_WIDTH
  const horizontalChrome = options.monoFont
    ? MONO_HORIZONTAL_CHROME_PX
    : READING_HORIZONTAL_CHROME_PX
  const textWidth = Math.max(MIN_TEXT_WIDTH_PX, containerWidth - horizontalChrome)

  if (options.monoFont) {
    if (rawText.length === 0) return 28
    return Math.max(28, estimateWrappedHeight(rawText, textWidth, 13, 24, 4, 0.6))
  }

  const trimmed = rawText.replace(LEADING_SPACE_RE, '')
  if (trimmed.length === 0) return 10

  if (options.isTitle) {
    return estimateWrappedHeight(trimmed, textWidth, 17, 27, 20, 0.55)
  }

  return estimateWrappedHeight(trimmed, textWidth, 15, 26, 12, 0.55)
}
