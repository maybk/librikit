import { EditorView } from '@codemirror/view'

export const chapterEditorTheme = EditorView.theme({
  '&': {
    height: '100%',
    display: 'flex',
    flexDirection: 'column',
    fontSize: 'var(--reading-body-size, 15px)',
    fontFamily: 'var(--app-font-sans)',
    backgroundColor: 'var(--card)',
    color: 'var(--foreground)',
    borderRadius: 'var(--radius-md)',
    border: '1px solid var(--border)',
    overflow: 'hidden',
    transition: 'border-color 150ms ease, box-shadow 150ms ease',
  },
  '&.cm-focused': {
    outline: 'none',
    borderColor: 'var(--ring)',
    boxShadow: '0 0 0 2px color-mix(in oklab, var(--ring) 25%, transparent)',
  },
  '.cm-scroller': {
    flex: '1 1 auto',
    minHeight: '0',
    overflow: 'auto',
    fontFamily: 'inherit',
    lineHeight: 'var(--reading-body-leading, 1.72)',
  },
  '.cm-content': {
    padding: '14px 18px',
    caretColor: 'var(--tone-brand-solid)',
    minHeight: '100%',
  },
  '.cm-line': {
    padding: '1px 0',
  },
  '.cm-cursor, .cm-dropCursor': {
    borderLeftColor: 'var(--tone-brand-solid)',
    borderLeftWidth: '2px',
  },
  '&.cm-focused .cm-selectionBackground, .cm-selectionBackground, .cm-content ::selection': {
    backgroundColor: 'var(--selection-bg)',
  },
  '.cm-selectionMatch': {
    backgroundColor: 'color-mix(in oklab, var(--tone-warning-solid) 14%, transparent)',
    borderRadius: '2px',
    paddingBlock: '1.5px 2.5px',
    boxDecorationBreak: 'clone',
    '-webkit-box-decoration-break': 'clone',
  },
  '.cm-searchMatch': {
    backgroundColor: 'var(--search-match-bg)',
    borderRadius: '2px',
    paddingBlock: '1.5px 2.5px',
    boxDecorationBreak: 'clone',
    '-webkit-box-decoration-break': 'clone',
  },
  '.cm-searchMatch.cm-searchMatch-selected': {
    backgroundColor: 'var(--search-match-active-bg)',
  },
  '.cm-placeholder': {
    color: 'var(--muted-foreground)',
  },
})
