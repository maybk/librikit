import { redo, redoDepth, selectAll, undo, undoDepth } from '@codemirror/commands'
import { EditorSelection } from '@codemirror/state'
import type { EditorView } from '@codemirror/view'

export interface EditorActiveLine {
  line: number
  lineText: string
  totalLines: number
}

export interface EditorContextSnapshot extends EditorActiveLine {
  hasSelection: boolean
  canUndo: boolean
  canRedo: boolean
}

export function getActiveEditorLine(view: EditorView): EditorActiveLine {
  const head = view.state.selection.main.head
  const lineObj = view.state.doc.lineAt(head)
  return {
    line: lineObj.number - 1,
    lineText: lineObj.text,
    totalLines: view.state.doc.length > 0 ? view.state.doc.lines : 0,
  }
}

export function prepareEditorContextAtCoords(
  view: EditorView,
  clientX: number,
  clientY: number,
): EditorContextSnapshot {
  const hasPointerCoords = clientX !== 0 || clientY !== 0
  const pos = hasPointerCoords ? view.posAtCoords({ x: clientX, y: clientY }) : null
  const sel = view.state.selection.main

  if (pos !== null) {
    const insideSelection = !sel.empty && pos >= sel.from && pos <= sel.to
    if (!insideSelection && (sel.from !== pos || sel.to !== pos)) {
      view.dispatch({ selection: EditorSelection.cursor(pos) })
    }
  }

  const targetPos = pos ?? view.state.selection.main.head
  const lineObj = view.state.doc.lineAt(targetPos)
  return {
    line: lineObj.number - 1,
    lineText: lineObj.text,
    totalLines: view.state.doc.length > 0 ? view.state.doc.lines : 0,
    hasSelection: !view.state.selection.main.empty,
    canUndo: undoDepth(view.state) > 0,
    canRedo: redoDepth(view.state) > 0,
  }
}

export function getEditorSelectedText(view: EditorView): string {
  const sel = view.state.selection.main
  if (sel.empty) return ''
  return view.state.sliceDoc(sel.from, sel.to)
}

export function deleteEditorSelectionForCut(view: EditorView): boolean {
  const sel = view.state.selection.main
  if (sel.empty) return false
  view.dispatch({
    changes: { from: sel.from, to: sel.to, insert: '' },
    selection: EditorSelection.cursor(sel.from),
    scrollIntoView: true,
    userEvent: 'delete.cut',
  })
  view.focus()
  return true
}

export function insertEditorPastedText(view: EditorView, text: string): boolean {
  if (!text) {
    view.focus()
    return false
  }
  const sel = view.state.selection.main
  const normalized = view.state.toText(text)
  const nextAnchor = sel.from + normalized.length
  view.dispatch({
    changes: { from: sel.from, to: sel.to, insert: normalized },
    selection: EditorSelection.cursor(nextAnchor),
    scrollIntoView: true,
    userEvent: 'input.paste',
  })
  view.focus()
  return true
}

export function runEditorUndo(view: EditorView): boolean {
  const ok = undo(view)
  view.focus()
  return ok
}

export function runEditorRedo(view: EditorView): boolean {
  const ok = redo(view)
  view.focus()
  return ok
}

export function runEditorSelectAll(view: EditorView): boolean {
  const ok = selectAll(view)
  view.focus()
  return ok
}
