package libricore

// Severity 表示诊断项的严重级别。
type Severity string

const (
	SeverityInfo    Severity = "info"
	SeverityWarning Severity = "warning"
	SeverityError   Severity = "error"
)

// DiagnosticScope 区分书级综合诊断与章节级明细诊断。
type DiagnosticScope string

const (
	ScopeBook    DiagnosticScope = "book"
	ScopeChapter DiagnosticScope = "chapter"
)

// DiagnosticSource 标识诊断产出的来源阶段（预留扩展空间，如未来外层 AI 复核）。
type DiagnosticSource string

const (
	SourceTextIO   DiagnosticSource = "textio"
	SourceClean    DiagnosticSource = "clean"
	SourceOutline  DiagnosticSource = "outline"
	SourceDiagnose DiagnosticSource = "diagnose"
)

// 声明式建议动作类型常量，由桌面工作台按统一分发器执行。
const (
	DiagActionSplitAtLine     = "split_at_line"
	DiagActionAttachPrevious  = "attach_previous"
	DiagActionDeleteChapter   = "delete_chapter"
	DiagActionSwitchRule      = "switch_rule"
	DiagActionOpenRecognition = "open_recognition"
)

// 诊断码常量表（单一事实源），桌面端按当前语言本地化渲染。
const (
	DiagTextIOLowConfidence     = "textio.low_confidence"
	DiagTextIOMaybeWrongCharset = "textio.maybe_wrong_charset"

	DiagCleanMojibakeLine = "clean.mojibake_line"

	DiagOutlineNoHeading            = "outline.no_heading"
	DiagOutlineLowStructureScore    = "outline.low_structure_score"
	DiagOutlineSparseHeadings       = "outline.sparse_headings"
	DiagOutlineDenseHeadings        = "outline.dense_headings"
	DiagOutlineOversizedFrontMatter = "outline.oversized_front_matter"
	DiagOutlineTOCCluster           = "outline.toc_cluster"
	DiagOutlineOrdinalGap           = "outline.ordinal_gap"
	DiagOutlineOrdinalReorder       = "outline.ordinal_reorder"
	DiagOutlineDuplicateOrdinal     = "outline.duplicate_ordinal"
	DiagOutlineOrdinalReset         = "outline.ordinal_reset"
	DiagOutlineDuplicateTitle       = "outline.duplicate_title"
	DiagOutlineLevelJump            = "outline.level_jump"
	DiagOutlineOversized            = "outline.oversized"
	DiagOutlineTinyChapter          = "outline.tiny_chapter"
	DiagOutlineSuspiciousTitle      = "outline.suspicious_title"
	DiagOutlineAuthorNote           = "outline.author_note"
	DiagOutlineRecovered            = "outline.recovered"
)

// DiagnosticCandidate 描述正文探针在章节正文中定位到的疑似未识别标题线索（0-based 章内正文行号）。
type DiagnosticCandidate struct {
	Line    int    `json:"line"`
	Text    string `json:"text"`
	RuleID  string `json:"ruleId,omitempty"`
	Ordinal *int   `json:"ordinal,omitempty"`
}

// DiagnosticAction 描述可由工作台直接执行的声明式建议处置动作。
type DiagnosticAction struct {
	Kind       string   `json:"kind"`
	Line       int      `json:"line,omitempty"`
	Title      string   `json:"title,omitempty"`
	Level      Level    `json:"level,omitempty"`
	RuleID     string   `json:"ruleId,omitempty"`
	ChapterIDs []string `json:"chapterIds,omitempty"`
}

// Diagnostic 是内核发出的结构化诊断项；自然语言文案由桌面端按当前语言本地化。
type Diagnostic struct {
	Code       string                `json:"code"`
	Severity   Severity              `json:"severity"`
	Scope      DiagnosticScope       `json:"scope,omitempty"`
	Source     DiagnosticSource      `json:"source,omitempty"`
	NodeID     string                `json:"nodeId,omitempty"`
	Line       int                   `json:"line"` // 0-based 正文行号；无关联行时为 -1
	Params     map[string]string     `json:"params,omitempty"`
	Candidates []DiagnosticCandidate `json:"candidates,omitempty"`
	Actions    []DiagnosticAction    `json:"actions,omitempty"`
}
