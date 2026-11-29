package libricore

// Severity 表示诊断项的严重级别。
type Severity string

const (
	SeverityInfo    Severity = "info"
	SeverityWarning Severity = "warning"
	SeverityError   Severity = "error"
)

// 诊断码常量表（单一事实源），桌面端按当前语言本地化渲染。
const (
	DiagTextIOLowConfidence     = "textio.low_confidence"
	DiagTextIOMaybeWrongCharset = "textio.maybe_wrong_charset"

	DiagCleanMojibakeLine = "clean.mojibake_line"

	DiagOutlineNoHeading         = "outline.no_heading"
	DiagOutlineLowStructureScore = "outline.low_structure_score"
	DiagOutlineOrdinalGap        = "outline.ordinal_gap"
	DiagOutlineOrdinalReorder    = "outline.ordinal_reorder"
	DiagOutlineDuplicateTitle    = "outline.duplicate_title"
	DiagOutlineLevelJump         = "outline.level_jump"
	DiagOutlineOversized         = "outline.oversized"
	DiagOutlineTinyChapter       = "outline.tiny_chapter"
	DiagOutlineSuspiciousTitle   = "outline.suspicious_title"
	DiagOutlineAuthorNote        = "outline.author_note"
	DiagOutlineRecovered         = "outline.recovered"
)

// Diagnostic 是内核发出的结构化诊断项；自然语言文案由桌面端按当前语言本地化。
type Diagnostic struct {
	Code     string            `json:"code"`
	Severity Severity          `json:"severity"`
	NodeID   string            `json:"nodeId,omitempty"`
	Line     int               `json:"line"` // 无关联行号时为 -1
	Params   map[string]string `json:"params,omitempty"`
}
