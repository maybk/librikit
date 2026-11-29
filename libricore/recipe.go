package libricore

import "strings"

// RecipeVersion 表示当前内核支持的配方格式版本。
const RecipeVersion = 1

// 识别、清洗、过滤、切分与输出常量定义。
const (
	RecognitionModeAuto   = "auto"
	RecognitionModeManual = "manual"

	RuleSyntaxTemplate = "template"
	RuleSyntaxRegex    = "regex"

	MarkdownHeadingsUseSource = "use_source"
	MarkdownHeadingsRedetect  = "redetect"

	FilterOperatorAND = "AND"
	FilterOperatorOR  = "OR"

	FilterMatchContains    = "contains"
	FilterMatchNotContains = "not_contains"

	FilterScopeTitle = "title"
	FilterScopeBody  = "body"
	FilterScopeAll   = "all"

	SplitModeNone       = "none"
	SplitModeSize       = "size"
	SplitModeSmart      = "smart"
	SplitModePerChapter = "per_chapter"
	SplitModeEveryN     = "every_n"

	LineEndingLF     = "LF"
	LineEndingCRLF   = "CRLF"
	LineEndingSystem = "system"

	TXTHeadingKeep     = "keep"
	TXTHeadingDisplay  = "display"
	TXTHeadingNumbered = "numbered"

	MarkdownAnchorAuto     = "auto"
	MarkdownAnchorExplicit = "explicit"

	OutputLocationBeside = "beside"
	OutputLocationCustom = "custom"

	ConflictRename    = "rename"
	ConflictOverwrite = "overwrite"
)

// Recipe 描述一条完整的处理配方（识别、清洗、过滤、切分与输出配置）。
type Recipe struct {
	Version     int             `json:"version"`
	Recognition RecognitionSpec `json:"recognition"`
	Clean       CleanSpec       `json:"clean"`
	Filter      *FilterSpec     `json:"filter,omitempty"`
	Split       SplitSpec       `json:"split"`
	Output      OutputSpec      `json:"output"`
}

// CustomRuleSpec 描述工作台临时输入或自定义内联规则（简易模板或高级正则）。
type CustomRuleSpec struct {
	Syntax        string `json:"syntax"` // template | regex
	Pattern       string `json:"pattern"`
	Level         Level  `json:"level,omitempty"`
	MaxTitleRunes int    `json:"maxTitleRunes,omitempty"`
}

// RecognitionSpec 定义章节识别策略。
type RecognitionSpec struct {
	Mode             string          `json:"mode"` // auto | manual
	Rules            []string        `json:"rules,omitempty"`
	Custom           *CustomRuleSpec `json:"custom,omitempty"`
	MarkdownHeadings string          `json:"markdownHeadings,omitempty"` // use_source | redetect
}

// CleanRuleSpec 描述单条清洗规则配置（引用内置规则或定义用户规则）。
type CleanRuleSpec struct {
	ID            string         `json:"id,omitempty"`
	Ref           string         `json:"ref,omitempty"`
	Kind          string         `json:"kind,omitempty"` // replace | delete-line | delete-block
	Enabled       bool           `json:"enabled"`
	Pattern       string         `json:"pattern,omitempty"`
	Replacement   string         `json:"replacement,omitempty"`
	Start         string         `json:"start,omitempty"`
	End           string         `json:"end,omitempty"`
	UntilHeading  bool           `json:"untilHeading,omitempty"`
	Regex         bool           `json:"regex,omitempty"`
	CaseSensitive bool           `json:"caseSensitive,omitempty"`
	Params        map[string]any `json:"params,omitempty"`
}

// CleanSpec 定义文本清洗配置：可引用清洗规则组 ID，也可内联规则列表。
type CleanSpec struct {
	Set   string          `json:"set,omitempty"`
	Rules []CleanRuleSpec `json:"rules,omitempty"`
}

// FilterSpec 定义章节过滤条件（AND/OR 组合）。
type FilterSpec struct {
	Operator   string            `json:"operator"` // AND | OR
	Conditions []FilterCondition `json:"conditions"`
}

// FilterCondition 表示单条过滤条件。
type FilterCondition struct {
	Match         string `json:"match"` // contains | not_contains
	Scope         string `json:"scope"` // title | body | all
	Keyword       string `json:"keyword"`
	Regex         bool   `json:"regex,omitempty"`
	CaseSensitive bool   `json:"caseSensitive,omitempty"`
	WholeWord     bool   `json:"wholeWord,omitempty"`
}

// SplitSpec 定义切分模式及参数。
type SplitSpec struct {
	Mode          string `json:"mode"` // none | size | smart | per_chapter | every_n
	MaxBytes      int64  `json:"maxBytes,omitempty"`
	Level         Level  `json:"level,omitempty"`         // per_chapter 模式可选：chapter(默认) | volume | part
	N             int    `json:"n,omitempty"`             // every_n 模式：1..10000
	GroupByVolume bool   `json:"groupByVolume,omitempty"` // 多卷结构时按卷建子目录（仅对按章与每 N 章切分生效）
}

// TXTOutputSpec 定义 TXT 格式专属渲染选项。
type TXTOutputSpec struct {
	HeadingStyle      string `json:"headingStyle,omitempty"`      // keep | display | numbered
	ChapterBlankLines int    `json:"chapterBlankLines,omitempty"` // 0..3
}

// MarkdownOutputSpec 定义 Markdown 格式专属渲染选项。
type MarkdownOutputSpec struct {
	InlineTOC        bool   `json:"inlineToc,omitempty"`
	SeparateTOC      bool   `json:"separateToc,omitempty"`
	Anchors          string `json:"anchors,omitempty"`          // auto | explicit
	ParagraphSpacing int    `json:"paragraphSpacing,omitempty"` // 0..2
	StripIndent      *bool  `json:"stripIndent,omitempty"`      // 默认 true
	EscapeSyntax     *bool  `json:"escapeSyntax,omitempty"`     // 默认 true
	BookTitle        bool   `json:"bookTitle,omitempty"`
}

// NamingSpec 定义输出文件名模板（引用命名预设 ID 或内联模板）。
type NamingSpec struct {
	PresetID string `json:"presetId,omitempty"`
	Template string `json:"template,omitempty"`
}

// OutputLocation 定义输出目录位置策略。
type OutputLocation struct {
	Mode         string `json:"mode"` // beside | custom
	Path         string `json:"path,omitempty"`
	CreateSubdir *bool  `json:"createSubdir,omitempty"` // 默认 true（单文件不切分时忽略）
}

// OutputSpec 定义输出格式、编码、换行符、格式选项、命名模板、输出位置与冲突策略。
type OutputSpec struct {
	Format     Format              `json:"format"`
	Encoding   string              `json:"encoding"`
	LineEnding string              `json:"lineEnding"` // LF | CRLF | system
	TXT        *TXTOutputSpec      `json:"txt,omitempty"`
	Markdown   *MarkdownOutputSpec `json:"markdown,omitempty"`
	Naming     NamingSpec          `json:"naming"`
	Location   OutputLocation      `json:"location"`
	Conflict   string              `json:"conflict"` // rename | overwrite
}

// DefaultRecipe 返回默认内置配方（安全、零破坏、TXT 整本规范化导出）。
func DefaultRecipe() Recipe {
	stripIndent := true
	escapeSyntax := true
	createSubdir := true
	return Recipe{
		Version: RecipeVersion,
		Recognition: RecognitionSpec{
			Mode:             RecognitionModeAuto,
			MarkdownHeadings: MarkdownHeadingsUseSource,
		},
		Clean: CleanSpec{},
		Split: SplitSpec{
			Mode: SplitModeNone,
		},
		Output: OutputSpec{
			Format:     FormatTXT,
			Encoding:   "UTF-8",
			LineEnding: LineEndingSystem,
			TXT: &TXTOutputSpec{
				HeadingStyle:      TXTHeadingKeep,
				ChapterBlankLines: 1,
			},
			Markdown: &MarkdownOutputSpec{
				Anchors:          MarkdownAnchorAuto,
				ParagraphSpacing: 1,
				StripIndent:      &stripIndent,
				EscapeSyntax:     &escapeSyntax,
			},
			Naming: NamingSpec{
				Template: "",
			},
			Location: OutputLocation{
				Mode:         OutputLocationBeside,
				CreateSubdir: &createSubdir,
			},
			Conflict: ConflictRename,
		},
	}
}

// Validate 对配方版本与核心枚举值做静态校验。
func (r Recipe) Validate() error {
	if r.Version > RecipeVersion {
		return NewError(CodeRecipeVersionMismatch, "recipe version unsupported")
	}
	if r.Version < 1 {
		return NewError(CodeRecipeInvalid, "recipe version must be >= 1")
	}
	if err := r.Recognition.Validate(); err != nil {
		return err
	}
	if r.Filter != nil {
		if err := r.Filter.Validate(); err != nil {
			return err
		}
	}
	if err := r.Split.Validate(); err != nil {
		return err
	}
	return r.Output.Validate()
}

// Validate 校验识别规格。
func (s RecognitionSpec) Validate() error {
	mode := s.Mode
	if mode == "" {
		mode = RecognitionModeAuto
	}
	if mode != RecognitionModeAuto && mode != RecognitionModeManual {
		return NewError(CodeRecipeInvalid, "invalid recognition mode", "mode", mode)
	}
	if s.MarkdownHeadings != "" &&
		s.MarkdownHeadings != MarkdownHeadingsUseSource &&
		s.MarkdownHeadings != MarkdownHeadingsRedetect {
		return NewError(CodeRecipeInvalid, "invalid markdownHeadings", "value", s.MarkdownHeadings)
	}
	if s.Custom != nil {
		if s.Custom.Syntax != RuleSyntaxTemplate && s.Custom.Syntax != RuleSyntaxRegex {
			return NewError(CodeRecipeInvalid, "invalid custom rule syntax", "syntax", s.Custom.Syntax)
		}
		if strings.TrimSpace(s.Custom.Pattern) == "" {
			return NewError(CodeRecipeInvalid, "custom rule pattern is empty")
		}
	}
	if mode == RecognitionModeManual && len(s.Rules) == 0 && s.Custom == nil {
		return NewError(CodeRecipeInvalid, "manual recognition requires a rule or custom pattern")
	}
	return nil
}

// Validate 校验过滤条件规格。
func (f FilterSpec) Validate() error {
	if f.Operator != FilterOperatorAND && f.Operator != FilterOperatorOR {
		return NewError(CodeRecipeInvalid, "invalid filter operator", "operator", f.Operator)
	}
	if len(f.Conditions) == 0 || len(f.Conditions) > 32 {
		return NewError(CodeRecipeInvalid, "filter conditions count must be in 1..32")
	}
	for _, c := range f.Conditions {
		if c.Match != FilterMatchContains && c.Match != FilterMatchNotContains {
			return NewError(CodeRecipeInvalid, "invalid filter match", "match", c.Match)
		}
		if c.Scope != FilterScopeTitle && c.Scope != FilterScopeBody && c.Scope != FilterScopeAll {
			return NewError(CodeRecipeInvalid, "invalid filter scope", "scope", c.Scope)
		}
		kw := []rune(strings.TrimSpace(c.Keyword))
		if len(kw) == 0 || len(kw) > 256 {
			return NewError(CodeRecipeInvalid, "filter keyword length must be in 1..256")
		}
	}
	return nil
}

// Validate 校验切分规格。
func (s SplitSpec) Validate() error {
	switch s.Mode {
	case "", SplitModeNone:
		return nil
	case SplitModeSize, SplitModeSmart:
		if s.MaxBytes <= 0 {
			return NewError(CodeRecipeInvalid, "split maxBytes must be > 0")
		}
	case SplitModePerChapter:
		if s.Level != 0 && s.Level != LevelPart && s.Level != LevelVolume && s.Level != LevelChapter {
			return NewError(CodeRecipeInvalid, "per_chapter level must be chapter, volume, or part")
		}
	case SplitModeEveryN:
		if s.N < 1 || s.N > 10000 {
			return NewError(CodeRecipeInvalid, "every_n requires n in 1..10000")
		}
	default:
		return NewError(CodeRecipeInvalid, "invalid split mode", "mode", s.Mode)
	}
	return nil
}

// Validate 校验输出规格。
func (o OutputSpec) Validate() error {
	if !o.Format.Valid() {
		return NewError(CodeRecipeInvalid, "invalid output format", "format", string(o.Format))
	}
	if o.LineEnding != "" &&
		o.LineEnding != LineEndingLF &&
		o.LineEnding != LineEndingCRLF &&
		o.LineEnding != LineEndingSystem {
		return NewError(CodeRecipeInvalid, "invalid line ending", "lineEnding", o.LineEnding)
	}
	if o.Location.Mode != "" &&
		o.Location.Mode != OutputLocationBeside &&
		o.Location.Mode != OutputLocationCustom {
		return NewError(CodeRecipeInvalid, "invalid output location mode", "mode", o.Location.Mode)
	}
	if o.Location.Mode == OutputLocationCustom && strings.TrimSpace(o.Location.Path) == "" {
		return NewError(CodeRecipeInvalid, "custom output location requires path")
	}
	if o.Conflict != "" && o.Conflict != ConflictRename && o.Conflict != ConflictOverwrite {
		return NewError(CodeRecipeInvalid, "invalid conflict policy", "conflict", o.Conflict)
	}
	if o.TXT != nil {
		if o.TXT.HeadingStyle != "" &&
			o.TXT.HeadingStyle != TXTHeadingKeep &&
			o.TXT.HeadingStyle != TXTHeadingDisplay &&
			o.TXT.HeadingStyle != TXTHeadingNumbered {
			return NewError(CodeRecipeInvalid, "invalid txt heading style")
		}
		if o.TXT.ChapterBlankLines < 0 || o.TXT.ChapterBlankLines > 3 {
			return NewError(CodeRecipeInvalid, "chapterBlankLines must be in 0..3")
		}
	}
	if o.Markdown != nil {
		if o.Markdown.Anchors != "" &&
			o.Markdown.Anchors != MarkdownAnchorAuto &&
			o.Markdown.Anchors != MarkdownAnchorExplicit {
			return NewError(CodeRecipeInvalid, "invalid markdown anchors")
		}
		if o.Markdown.ParagraphSpacing < 0 || o.Markdown.ParagraphSpacing > 2 {
			return NewError(CodeRecipeInvalid, "paragraphSpacing must be in 0..2")
		}
	}
	return nil
}
