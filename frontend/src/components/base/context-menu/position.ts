export interface ContextMenuPoint {
  x: number
  y: number
}

export interface ContextMenuSize {
  width: number
  height: number
}

export interface ContextMenuViewport {
  width: number
  height: number
}

export interface ContextMenuPositionOptions {
  offset?: number
  padding?: number
}

export interface ContextMenuPositionResult {
  x: number
  y: number
  side: 'left' | 'right'
  align: 'start' | 'end'
  transformOrigin: string
}

const DEFAULT_OFFSET = 2
const DEFAULT_PADDING = 8

function clamp(value: number, min: number, max: number): number {
  if (max < min) return min
  return Math.min(Math.max(value, min), max)
}

/**
 * Pure desktop context-menu positioning: places menu at cursor + offset,
 * flips horizontally/vertically on viewport overflow, and clamps inside padding.
 */
export function computeContextMenuPosition(
  point: ContextMenuPoint,
  size: ContextMenuSize,
  viewport: ContextMenuViewport,
  options: ContextMenuPositionOptions = {},
): ContextMenuPositionResult {
  const offset = options.offset ?? DEFAULT_OFFSET
  const padding = options.padding ?? DEFAULT_PADDING
  const width = Math.max(0, size.width)
  const height = Math.max(0, size.height)
  const vw = Math.max(0, viewport.width)
  const vh = Math.max(0, viewport.height)

  const rightX = point.x + offset
  const leftX = point.x - offset - width
  let side: 'left' | 'right' = 'right'
  let x = rightX

  if (vw > 0 && rightX + width > vw - padding) {
    if (leftX >= padding || leftX > vw - padding - (rightX + width)) {
      side = 'left'
      x = leftX
    }
  }

  const downY = point.y + offset
  const upY = point.y - offset - height
  let align: 'start' | 'end' = 'start'
  let y = downY

  if (vh > 0 && downY + height > vh - padding) {
    if (upY >= padding || upY > vh - padding - (downY + height)) {
      align = 'end'
      y = upY
    }
  }

  if (vw > 0) {
    x = clamp(x, padding, Math.max(padding, vw - width - padding))
  }
  if (vh > 0) {
    y = clamp(y, padding, Math.max(padding, vh - height - padding))
  }

  const originX = side === 'right' ? 'left' : 'right'
  const originY = align === 'start' ? 'top' : 'bottom'

  return {
    x: Math.round(x),
    y: Math.round(y),
    side,
    align,
    transformOrigin: `${originX} ${originY}`,
  }
}
