// Package clean 提供可审计的规则化文本清洗、硬换行合并、乱码检测、命中统计与差异采样。
package clean

import (
	"slices"
	"strings"

	"github.com/dlclark/regexp2/v2"

	"librikit/libricore"
	"librikit/libricore/internal/regexguard"
)

// 内置清洗规则 ID 常量表。
const (
	RuleZeroWidth      = "builtin:zero-width"
	RuleControlChars   = "builtin:control-chars"
	RuleTrailingSpace  = "builtin:trailing-space"
	RuleBlankLines     = "builtin:blank-lines"
	RuleIndent         = "builtin:indent"
	RuleUnwrap         = "builtin:unwrap"
	RulePunctWidth     = "builtin:punct-width"
	RuleFullwidthASCII = "builtin:fullwidth-ascii"
	RuleAdLines        = "builtin:ad-lines"
	RuleMojibakeScan   = "builtin:mojibake-scan"
)

// 用户自定义清洗规则类别。
const (
	KindReplace     = "replace"
	KindDeleteLine  = "delete-line"
	KindDeleteBlock = "delete-block"
)

// BuiltinDef 描述单条内置清洗规则的静态元数据与默认值。
type BuiltinDef struct {
	ID             string         `json:"id"`
	NameKey        string         `json:"nameKey"`
	DefaultEnabled bool           `json:"defaultEnabled"`
	DetectOnly     bool           `json:"detectOnly,omitempty"`
	DefaultParams  map[string]any `json:"defaultParams,omitempty"`
}

// BuiltinDefs 返回全部 10 条内置清洗规则的稳定定义。
func BuiltinDefs() []BuiltinDef {
	return []BuiltinDef{
		{ID: RuleZeroWidth, NameKey: "clean.builtin.zeroWidth", DefaultEnabled: true},
		{ID: RuleControlChars, NameKey: "clean.builtin.controlChars", DefaultEnabled: true},
		{ID: RuleTrailingSpace, NameKey: "clean.builtin.trailingSpace", DefaultEnabled: true},
		{ID: RuleBlankLines, NameKey: "clean.builtin.blankLines", DefaultEnabled: true, DefaultParams: map[string]any{"max": 1}},
		{ID: RuleIndent, NameKey: "clean.builtin.indent", DefaultEnabled: false, DefaultParams: map[string]any{"mode": "keep"}},
		{ID: RuleUnwrap, NameKey: "clean.builtin.unwrap", DefaultEnabled: false, DefaultParams: map[string]any{"factor": 0.4}},
		{ID: RulePunctWidth, NameKey: "clean.builtin.punctWidth", DefaultEnabled: false, DefaultParams: map[string]any{"scope": "cjk-only"}},
		{ID: RuleFullwidthASCII, NameKey: "clean.builtin.fullwidthAscii", DefaultEnabled: false},
		{ID: RuleAdLines, NameKey: "clean.builtin.adLines", DefaultEnabled: false, DefaultParams: map[string]any{"keywords": slices.Clone(defaultAdKeywords)}},
		{ID: RuleMojibakeScan, NameKey: "clean.builtin.mojibakeScan", DefaultEnabled: true, DetectOnly: true, DefaultParams: map[string]any{"threshold": 4}},
	}
}

// DefaultSpec 返回内置默认清洗配置（仅开启零宽、控制符、行尾空白、空行压缩和只检测不修改的乱码扫描）。
func DefaultSpec() libricore.CleanSpec {
	defs := BuiltinDefs()
	rules := make([]libricore.CleanRuleSpec, 0, len(defs))
	for _, d := range defs {
		rules = append(rules, libricore.CleanRuleSpec{
			Ref:     d.ID,
			Enabled: d.DefaultEnabled,
			Params:  d.DefaultParams,
		})
	}
	return libricore.CleanSpec{Rules: rules}
}

// CompileRegex 对外提供清洗规则正则编译校验入口（供预设库复用）。
func CompileRegex(pattern string, caseSensitive bool) (*regexp2.Regexp, error) {
	return regexguard.Compile(pattern, regexguard.Options{IgnoreCase: !caseSensitive})
}

// Report 汇总清洗执行的规则命中统计、文本变更标志、抽样状态与差异样本。
type Report struct {
	Rules       []RuleReport           `json:"rules"`
	Changed     bool                   `json:"changed"`
	Sampled     bool                   `json:"sampled,omitempty"`
	Samples     []DiffSample           `json:"samples,omitempty"`
	Diagnostics []libricore.Diagnostic `json:"diagnostics,omitempty"`
}

// RuleReport 描述单条规则在清洗过程中的命中明细。
type RuleReport struct {
	RuleID     string `json:"ruleId"`
	Hits       int    `json:"hits"`
	LinesDel   int    `json:"linesDel"`
	FirstLines []int  `json:"firstLines,omitempty"`
	Err        string `json:"err,omitempty"`
}

// DiffSample 保存单处修改的前后文本对比样本（各截断至 200 字符）。
type DiffSample struct {
	RuleID      string `json:"ruleId"`
	RuleKind    string `json:"ruleKind,omitempty"`
	RulePattern string `json:"rulePattern,omitempty"`
	Line        int    `json:"line"`
	Before      string `json:"before"`
	After       string `json:"after"`
}

// Options 控制清洗预览与执行时的外部钩子与抽样策略。
type Options struct {
	// IsHeadingCandidate 由 pipeline 注入 outline.IsCandidateLine，供 unwrap 和 delete-block 使用。
	IsHeadingCandidate func(line string) bool
	// FullScan 为 true 时跳过大文件（>50 MB）预览抽样，强制全量统计。
	FullScan bool
}

func paramInt(params map[string]any, key string, fallback int) int {
	if params == nil {
		return fallback
	}
	v, ok := params[key]
	if !ok {
		return fallback
	}
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	default:
		return fallback
	}
}

func paramFloat(params map[string]any, key string, fallback float64) float64 {
	if params == nil {
		return fallback
	}
	v, ok := params[key]
	if !ok {
		return fallback
	}
	switch n := v.(type) {
	case float64:
		return n
	case int:
		return float64(n)
	case int64:
		return float64(n)
	default:
		return fallback
	}
}

func paramString(params map[string]any, key, fallback string) string {
	if params == nil {
		return fallback
	}
	if s, ok := params[key].(string); ok && strings.TrimSpace(s) != "" {
		return strings.TrimSpace(s)
	}
	return fallback
}

func paramStringSlice(params map[string]any, key string, fallback []string) []string {
	if params == nil {
		return fallback
	}
	raw, ok := params[key]
	if !ok {
		return fallback
	}
	switch list := raw.(type) {
	case []string:
		if len(list) > 0 {
			return list
		}
	case []any:
		out := make([]string, 0, len(list))
		for _, item := range list {
			if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, s)
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	return fallback
}
