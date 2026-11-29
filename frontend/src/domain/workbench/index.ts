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
  buildNodeSeverityMap,
  collectSuspiciousNodeIds,
  findNextDiagnosticNodeId,
  groupDiagnostics,
  type DiagnosticGroup,
} from './diagnostics'
export {
  getEffectiveDisposition,
  getEffectiveLevel,
  getEffectiveTitle,
  naturalCompareNames,
  validateDispositions,
  type DispositionBlockReason,
} from './disposition'
export {
  buildMergeDispositionUpdates,
  buildMergedHostMap,
  buildSplitBoundaryMap,
  checkMergeSelection,
  computeOutlineSummary,
  MANUAL_SPLIT_RULE_ID,
  suggestSplitTitleFromLine,
  type MergedHostMeta,
  type MergeSelectionCheck,
  type MergeSelectionReason,
  type OutlineSummary,
  type SplitBoundaryMarker,
} from './outlineProjection'
