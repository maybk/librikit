import type { MessageSchema } from '../zh-CN'

export const diagnostics: MessageSchema['diagnostics'] = {
  panelTitle: 'Diagnostics',
  empty: 'No structural warnings',
  allIgnoredEmpty: 'All warnings are currently ignored',
  ignoreCategory: 'Ignore category',
  restoreIgnored: 'Restore ignored ({count})',
  attachAllSuspicious: 'Attach all to previous',
  expandMore: 'Show {count} more',
  collapseItems: 'Collapse',
  chapterPosition: '#{index}',
  lineTag: 'Line {line}',
  itemCount: '{count} items',
  codes: {
    textioLowConfidence: {
      title: 'Low Encoding Confidence',
      detail: 'Detected {charset} ({confidence}). Verify the text or switch encoding.',
    },
    textioMaybeWrongCharset: {
      title: 'Possible Wrong Encoding',
      detail: 'Found {lines} suspicious mojibake lines. Try switching encoding.',
    },
    cleanMojibakeLine: {
      title: 'Possible Mojibake Line',
      detail: 'Mojibake score {score}; flagged for review without auto-editing.',
    },
    outlineNoHeading: {
      title: 'No Chapter Headings Found',
      detail: 'Treated as a single full-text node. Switch or customize rules in Recognize.',
    },
    outlineLowStructureScore: {
      title: 'Low Structure Score',
      detail: 'Best rule {rule} scored {score}. Review the outline or pick a rule manually.',
    },
    outlineOrdinalGap: {
      title: 'Chapter Number Gap',
      detail: 'Missing chapter {missing} between "{after}" and "{before}".',
    },
    outlineOrdinalReorder: {
      title: 'Out-of-Order Chapter',
      detail: 'Ordinal moved backwards from {from} to {to}.',
    },
    outlineDuplicateTitle: {
      title: 'Duplicate Chapter Title',
      detail: '"{title}" repeats an earlier chapter.',
    },
    outlineLevelJump: {
      title: 'Heading Level Jump',
      detail: 'Level jumped from {from} to {to}. Check volume/chapter nesting.',
    },
    outlineOversized: {
      title: 'Oversized Chapter',
      detail: '{runes} chars, well above average; an inner heading may be missing.',
    },
    outlineTinyChapter: {
      title: 'Tiny Chapter',
      detail: 'Only {runes} chars; may be a TOC line, stub, or false positive.',
    },
    outlineSuspiciousTitle: {
      title: 'Suspicious Heading',
      detail: '"{title}" resembles body text. Consider attaching to previous.',
    },
    outlineAuthorNote: {
      title: 'Possible Author Note',
      detail: '"{title}" looks like non-story commentary.',
    },
    outlineRecovered: {
      title: 'Recovered Chapter',
      detail: 'Recovered candidate chapter #{ordinal} inside a gap; please verify.',
    },
  },
}
