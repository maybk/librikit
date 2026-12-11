export function isEditableTarget(target: EventTarget | null): boolean {
  if (!target || typeof target !== 'object') return false
  const el = target as HTMLElement
  if (!el.tagName) return false
  return (
    el.tagName === 'INPUT' ||
    el.tagName === 'TEXTAREA' ||
    el.tagName === 'SELECT' ||
    Boolean(el.isContentEditable) ||
    Boolean(el.closest?.('[contenteditable="true"]'))
  )
}

export function hasOpenOverlay(root: Pick<Document, 'querySelector'>): boolean {
  return Boolean(
    root.querySelector(
      '[data-dismissable-layer], [role="listbox"], [role="dialog"], [role="alertdialog"], [data-state="open"][data-side]',
    ),
  )
}

export function isApplePlatform(): boolean {
  if (typeof navigator === 'undefined') return false
  const source = `${navigator.platform ?? ''} ${navigator.userAgent ?? ''}`
  return /Mac|iPhone|iPad|iPod/i.test(source)
}
