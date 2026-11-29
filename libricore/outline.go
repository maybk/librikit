package libricore

import "strconv"

// Level 表示章节层级，数值越小层级越高。
type Level uint8

const (
	LevelPart    Level = 1 // 部 / 篇
	LevelVolume  Level = 2 // 卷 / 集
	LevelChapter Level = 3 // 章 / 回
	LevelSection Level = 4 // 节
)

// Valid 报告层级值是否在 [LevelPart, LevelSection] 内。
func (l Level) Valid() bool {
	return l >= LevelPart && l <= LevelSection
}

// String 返回层级的规范字符串标识。
func (l Level) String() string {
	switch l {
	case LevelPart:
		return "part"
	case LevelVolume:
		return "volume"
	case LevelChapter:
		return "chapter"
	case LevelSection:
		return "section"
	default:
		return ""
	}
}

// ParseLevel 将字符串层级解析为 Level 枚举。
func ParseLevel(s string) (Level, bool) {
	switch s {
	case "part":
		return LevelPart, true
	case "volume":
		return LevelVolume, true
	case "chapter":
		return LevelChapter, true
	case "section":
		return LevelSection, true
	default:
		return 0, false
	}
}

// NodeKind 描述章节节点的语义类别。
type NodeKind string

const (
	NodeFrontMatter NodeKind = "front_matter"
	NodeHeading     NodeKind = "heading"
	NodeSpecial     NodeKind = "special"
	NodeFullText    NodeKind = "full_text"
)

// Valid 报告节点语义类别是否合法。
func (k NodeKind) Valid() bool {
	return k == NodeFrontMatter || k == NodeHeading || k == NodeSpecial || k == NodeFullText
}

// Disposition 描述用户在工作台对单个节点的校对处置方式。
type Disposition string

const (
	DispositionInclude        Disposition = "include"
	DispositionExclude        Disposition = "exclude"
	DispositionAttachPrevious Disposition = "attach_previous"
	DispositionAttachNext     Disposition = "attach_next"
)

// Valid 报告处置方式是否合法。
func (d Disposition) Valid() bool {
	return d == DispositionInclude ||
		d == DispositionExclude ||
		d == DispositionAttachPrevious ||
		d == DispositionAttachNext
}

// Style 描述全书目录的结构风格。
type Style string

const (
	StyleFlat              Style = "flat"
	StyleVolumeChapter     Style = "volume_chapter"
	StylePartVolumeChapter Style = "part_volume_chapter"
)

// Valid 报告目录结构风格是否合法。
func (s Style) Valid() bool {
	return s == StyleFlat || s == StyleVolumeChapter || s == StylePartVolumeChapter
}

// Title 保存章节标题的原始文本、清理展示文本、解析序号（含合章区间终点）与标题所在行号。
type Title struct {
	Raw        string `json:"raw"`
	Display    string `json:"display"`
	Ordinal    *int   `json:"ordinal,omitempty"`
	OrdinalEnd *int   `json:"ordinalEnd,omitempty"` // 合章区间终点，如 "第10-11章" 为 11
	Line       int    `json:"line"`                 // 无独立标题行时为 -1
}

// Node 表示章节树中的一个连续文本节点。
type Node struct {
	ID          string      `json:"id"`
	Kind        NodeKind    `json:"kind"`
	Title       Title       `json:"title"`
	Level       Level       `json:"level"`
	Range       Range       `json:"range"`
	Runes       int         `json:"runes"`
	RuleID      string      `json:"ruleId,omitempty"`
	Confidence  float64     `json:"confidence"`
	Disposition Disposition `json:"disposition"`
}

// NodeEdit 表示用户在工作台对单个节点的校对覆写（仅归属当前会话，不入配方）。
type NodeEdit struct {
	Disposition   *Disposition `json:"disposition,omitempty"`
	TitleOverride *string      `json:"titleOverride,omitempty"`
	LevelOverride *Level       `json:"levelOverride,omitempty"`
}

// Dispositions 按节点 ID 保存会话级的校对处置与编辑覆写。
type Dispositions map[string]NodeEdit

// ManualSplit 表示用户在工作台手工指定的章节切分点（0-based 行号），仅归属当前会话与提交任务，不入配方。
type ManualSplit struct {
	Line  int    `json:"line"`            // 切分起始行（0-based），成为新节点首行
	Title string `json:"title,omitempty"` // 展示标题；留空时自动提取该行清理文本
	Level Level  `json:"level,omitempty"` // 节点层级；未指定或非法时默认 LevelChapter
}

// CompiledUnit 是经用户处置编译后的最终章节单元，可包含多段不连续源字节区间。
type CompiledUnit struct {
	NodeID    string   `json:"nodeId"`
	Kind      NodeKind `json:"kind"`
	Title     Title    `json:"title"`
	Level     Level    `json:"level"`
	Ranges    []Range  `json:"ranges"` // 严格按源位置升序、无重叠
	Runes     int      `json:"runes"`
	SourceIDs []string `json:"sourceIds,omitempty"` // 合并进本单元的原始节点 ID 列表
}

// TotalBytes 返回单元覆盖的总字节数。
func (u CompiledUnit) TotalBytes() int64 {
	var sum int64
	for _, r := range u.Ranges {
		sum += r.Bytes()
	}
	return sum
}

// RuleScore 记录规则在五维结构评分中的明细。
type RuleScore struct {
	RuleID     string  `json:"ruleId"`
	Total      float64 `json:"total"`
	Continuity float64 `json:"continuity"`
	Uniformity float64 `json:"uniformity"`
	Count      float64 `json:"count"`
	Coherence  float64 `json:"coherence"`
	Coverage   float64 `json:"coverage"`
}

// RuleSummary 汇总自动识别阶段的胜出规则与次优候选。
type RuleSummary struct {
	Winner   RuleScore  `json:"winner"`
	RunnerUp *RuleScore `json:"runnerUp,omitempty"`
}

// Outline 表示一次章节识别产出的完整目录与诊断信息。
type Outline struct {
	Content     Range        `json:"content"`
	Nodes       []Node       `json:"nodes"`
	Style       Style        `json:"style"`
	Rule        RuleSummary  `json:"rule"`
	Diagnostics []Diagnostic `json:"diagnostics,omitempty"`
}

// Validate 校验目录不变量：所有节点按位置升序、首尾相接且完整覆盖 Content。
func (o Outline) Validate() error {
	if !o.Style.Valid() {
		return NewError(CodePlanNoChapters, "invalid outline style", "style", string(o.Style))
	}
	if o.Content.Empty() {
		if len(o.Nodes) == 0 {
			return nil
		}
		return NewError(CodePlanNoChapters, "non-empty nodes on empty content")
	}
	if !o.Content.Valid() || len(o.Nodes) == 0 {
		return NewError(CodePlanNoChapters, "outline content or nodes invalid")
	}

	seenIDs := make(map[string]struct{}, len(o.Nodes))
	expectedStart := o.Content.Start
	expectedLine := o.Content.StartLine
	for i, n := range o.Nodes {
		if n.ID == "" || !n.Kind.Valid() || !n.Disposition.Valid() || !n.Range.Valid() {
			return NewError(CodePlanNoChapters, "invalid outline node metadata", "index", strconv.Itoa(i))
		}
		if _, dup := seenIDs[n.ID]; dup {
			return NewError(CodePlanNoChapters, "duplicate outline node id", "nodeId", n.ID)
		}
		seenIDs[n.ID] = struct{}{}
		if n.Kind == NodeFrontMatter && i != 0 {
			return NewError(CodePlanNoChapters, "front_matter node must appear first", "nodeId", n.ID)
		}
		if n.Kind == NodeFullText && len(o.Nodes) != 1 {
			return NewError(CodePlanNoChapters, "full_text node must be the sole node", "nodeId", n.ID)
		}
		if (n.Kind == NodeHeading || n.Kind == NodeSpecial) && !n.Level.Valid() {
			return NewError(CodePlanNoChapters, "heading node missing valid level", "nodeId", n.ID)
		}
		if n.Range.Start != expectedStart || n.Range.StartLine != expectedLine || n.Range.End > o.Content.End {
			return NewError(CodePlanNoChapters, "outline nodes are not contiguous", "nodeId", n.ID)
		}
		expectedStart = n.Range.End
		expectedLine = n.Range.EndLine + 1
	}
	if expectedStart != o.Content.End || expectedLine-1 != o.Content.EndLine {
		return NewError(CodePlanNoChapters, "outline nodes do not fully cover content")
	}
	return nil
}
