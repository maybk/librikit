import type { Component, HTMLAttributes } from 'vue'
import type { ContextMenuPoint } from '@/components/base/context-menu/position'

export type MenuIconTone = 'default' | 'muted' | 'brand'

export interface MenuLabelEntry {
  type: 'label'
  key: string
  label: string
  mono?: boolean
  truncate?: boolean
}

export interface MenuSeparatorEntry {
  type: 'separator'
  key: string
}

export interface MenuActionEntry {
  type: 'item'
  key: string
  label: string
  icon?: Component
  iconTone?: MenuIconTone
  checked?: boolean
  disabled?: boolean
  danger?: boolean
  title?: string
  testId?: string
  onSelect: (event: Event) => void
}

export type MenuEntry = MenuLabelEntry | MenuSeparatorEntry | MenuActionEntry

export interface ContextMenuOpenOptions {
  ariaLabel?: string
  testId?: string
  class?: HTMLAttributes['class']
  offset?: number
  collisionPadding?: number
  onClose?: () => void
}

export interface CloseContextMenuOptions {
  restoreFocus?: boolean
}

export interface ActiveContextMenuSession {
  id: number
  ownerToken: symbol
  point: ContextMenuPoint
  entries: readonly MenuEntry[]
  ariaLabel?: string
  testId?: string
  class?: HTMLAttributes['class']
  offset: number
  collisionPadding: number
  onClose?: () => void
}
