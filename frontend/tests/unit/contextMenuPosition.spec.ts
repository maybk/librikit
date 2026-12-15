import { describe, expect, it } from 'vite-plus/test'
import { computeContextMenuPosition } from '@/components/base/context-menu'

describe('computeContextMenuPosition', () => {
  const viewport = { width: 1280, height: 800 }
  const menuSize = { width: 180, height: 220 }

  it('places menu to bottom-right of pointer when viewport space is sufficient', () => {
    const pos = computeContextMenuPosition({ x: 300, y: 200 }, menuSize, viewport)
    expect(pos).toEqual({
      x: 302,
      y: 202,
      side: 'right',
      align: 'start',
      transformOrigin: 'left top',
    })
  })

  it('flips horizontally near right viewport edge', () => {
    const pos = computeContextMenuPosition({ x: 1200, y: 200 }, menuSize, viewport)
    expect(pos).toEqual({
      x: 1018,
      y: 202,
      side: 'left',
      align: 'start',
      transformOrigin: 'right top',
    })
  })

  it('flips vertically near bottom viewport edge', () => {
    const pos = computeContextMenuPosition({ x: 300, y: 700 }, menuSize, viewport)
    expect(pos).toEqual({
      x: 302,
      y: 478,
      side: 'right',
      align: 'end',
      transformOrigin: 'left bottom',
    })
  })

  it('flips both axes at bottom-right corner and updates transformOrigin', () => {
    const pos = computeContextMenuPosition({ x: 1220, y: 740 }, menuSize, viewport)
    expect(pos).toEqual({
      x: 1038,
      y: 518,
      side: 'left',
      align: 'end',
      transformOrigin: 'right bottom',
    })
  })

  it('clamps cleanly inside viewport padding when narrow viewport leaves insufficient room on both sides', () => {
    const pos = computeContextMenuPosition(
      { x: 100, y: 120 },
      { width: 240, height: 300 },
      { width: 220, height: 260 },
      { offset: 2, padding: 8 },
    )
    expect(pos.x).toBe(8)
    expect(pos.y).toBe(8)
  })

  it('rounds fractional coordinates and handles zero-size pre-layout measurement gracefully', () => {
    const pos = computeContextMenuPosition({ x: 84.4, y: 141.6 }, { width: 0, height: 0 }, viewport)
    expect(pos.x).toBe(86)
    expect(pos.y).toBe(144)
    expect(pos.side).toBe('right')
    expect(pos.align).toBe('start')
  })
})
