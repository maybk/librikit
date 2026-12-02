export {
  buildCleanRulesFromDefs,
  cloneRecipe,
  createDefaultRecipe,
  createPresetDraft,
  DEFAULT_CLEAN_RULES,
  defaultNamingTemplateForSplit,
  renderNamingExample,
  sanitizeFilenameStem,
  SUPPORTED_OUTPUT_ENCODINGS,
  type PresetDraftSources,
} from './defaults'
export {
  buildChapterSeverityMap,
  collectSuspiciousChapterIds,
  filterActiveDiagnostics,
  findNextDiagnosticChapterId,
  groupDiagnostics,
  type DiagnosticGroup,
} from './diagnostics'
export {
  buildSplitBoundaryMap,
  checkMergeSelection,
  computeOutlineSummary,
  MANUAL_SPLIT_RULE_ID,
  naturalCompareNames,
  suggestSplitTitleFromLine,
  type MergeSelectionCheck,
  type MergeSelectionReason,
  type OutlineSummary,
  type SplitBoundaryMarker,
} from './outlineProjection'
export {
  buildSearchMatchKey,
  buildTextHighlightSpec,
  createLiteralSearchMatcher,
  findLiteralMatchesInChapter,
  groupHighlightSpansByLine,
  splitHighlightSegments,
  splitHighlightSegmentsBySpans,
  type LiteralSearchMatcher,
} from './searchHighlight'
