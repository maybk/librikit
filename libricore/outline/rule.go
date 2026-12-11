package outline

import (
	"fmt"
	"strings"
	"sync"
	"unicode"

	"github.com/dlclark/regexp2/v2"

	"librikit/libricore"
	"librikit/libricore/internal/regexguard"
	"librikit/libricore/outline/builtin"
)

const anyOrdinalExpr = `(?:[0-9０-９]{1,6}|[零〇一二两三四五六七八九十百千万壹贰叁肆伍陆柒捌玖拾佰仟萬]{1,10}|[IVXLCDMivxlcdm]{1,12})`

// CompiledRule 表示一条编译完成、可直接用于章节匹配的规则。
type CompiledRule struct {
	ID                 string
	Level              libricore.Level
	IsSpecial          bool
	Strong             bool
	MaxTitleRunes      int
	Order              int
	IsNumberOnly       bool
	IsCNNumberOnly     bool
	RequiresOrderedSeq bool
	IsDerived          bool
	RawPattern         string
	Regex              *regexp2.Regexp
	RelaxedRegex       *regexp2.Regexp // 跳号回扫与正文探针使用的放宽版本（构造期可预编译）
}

// CompileRegex 对外提供统一的安全正则编译入口（供 internal/preset 保存/测试自检复用）。
func CompileRegex(pattern string, ignoreCase bool) (*regexp2.Regexp, error) {
	return regexguard.Compile(pattern, regexguard.Options{IgnoreCase: ignoreCase})
}

// CompileTemplate 将简易模板（如 "卷一-第*章"、"Chapter *"）编译为带行首尾锚点的正则字符串。
func CompileTemplate(tmpl string) (string, error) {
	trimmed := strings.TrimSpace(tmpl)
	if trimmed == "" {
		return "", libricore.NewError(libricore.CodeRuleInvalidRegex, "empty rule template")
	}
	if len(trimmed) > regexguard.MaxPatternBytes/2 {
		return "", libricore.NewError(libricore.CodeRuleTooLong, "rule template too long")
	}
	parts := strings.Split(trimmed, "*")
	var sb strings.Builder
	sb.WriteString(`^[\s　]{0,4}`)
	for i, part := range parts {
		if i > 0 {
			sb.WriteString(anyOrdinalExpr)
		}
		sb.WriteString(regexp2.Escape(part))
	}
	sb.WriteString(`(?:$|[\s　:：、.．·\-—_（(【\[「『《“].*)$`)
	return sb.String(), nil
}

// CompileRuleDef 将内置或用户规则定义编译为 CompiledRule。
func CompileRuleDef(def builtin.RuleDef) (*CompiledRule, error) {
	pattern := def.Pattern
	if def.Syntax == libricore.RuleSyntaxTemplate {
		var err error
		pattern, err = CompileTemplate(def.Pattern)
		if err != nil {
			return nil, err
		}
	}
	re, err := regexguard.Compile(pattern, regexguard.Options{IgnoreCase: def.IgnoreCase})
	if err != nil {
		return nil, err
	}
	lvl, ok := def.ParsedLevel()
	if !ok {
		lvl = libricore.LevelChapter
	}
	maxRunes := def.MaxTitleRunes
	if maxRunes <= 0 {
		maxRunes = DefaultMaxTitleRunes
	}
	isNum := def.ID == "builtin:number-title"
	isCNNum := def.ID == "builtin:cn-number-title"
	return &CompiledRule{
		ID:                 def.ID,
		Level:              lvl,
		IsSpecial:          def.IsSpecial(),
		Strong:             def.Strong,
		MaxTitleRunes:      maxRunes,
		Order:              def.Order,
		IsNumberOnly:       isNum,
		IsCNNumberOnly:     isCNNum,
		RequiresOrderedSeq: isNum || isCNNum,
		RawPattern:         pattern,
		Regex:              re,
	}, nil
}

// CompileCustomRule 编译工作台临时输入的简易模板或高级正则。
func CompileCustomRule(spec libricore.CustomRuleSpec) (*CompiledRule, error) {
	lvl := spec.Level
	if !lvl.Valid() {
		lvl = libricore.LevelChapter
	}
	def := builtin.RuleDef{
		ID:            "custom:inline",
		Level:         lvl.String(),
		Syntax:        spec.Syntax,
		Pattern:       spec.Pattern,
		MaxTitleRunes: spec.MaxTitleRunes,
		Strong:        true,
		Enabled:       true,
	}
	return CompileRuleDef(def)
}

var compiledBuiltinProbeRules = sync.OnceValue(func() []*CompiledRule {
	defs := builtin.Rules()
	out := make([]*CompiledRule, 0, len(defs))
	for _, def := range defs {
		if !def.Enabled {
			continue
		}
		cr, err := CompileRuleDef(def)
		if err != nil {
			continue
		}
		// 构造阶段一次性预编译 RelaxedRegex，保证跨 goroutine 只读共享零竞态。
		cr.RelaxedRegex = compileRelaxedRegex(cr.RawPattern, cr.Regex)
		out = append(out, cr)
	}
	return out
})

// CompileCustomProbeRule 编译自定义规则并预编译放宽版正则，供 diagnose 正文探针无竞态复用。
func CompileCustomProbeRule(spec libricore.CustomRuleSpec) (*CompiledRule, error) {
	cr, err := CompileCustomRule(spec)
	if err != nil {
		return nil, err
	}
	cr.RelaxedRegex = compileRelaxedRegex(cr.RawPattern, cr.Regex)
	return cr, nil
}

// BuiltinProbeRules 返回预编译且并发安全的只读内置规则切片（供 diagnose 正文探针复用）。
func BuiltinProbeRules() []*CompiledRule {
	return compiledBuiltinProbeRules()
}

// MatchLine 对已筛选后的单行文本执行当前规则匹配（供 diagnose 复用，不修改 CompiledRule 状态）。
func (r *CompiledRule) MatchLine(raw string) bool {
	c, ok := inspectCandidateLine(0, raw, r.MaxTitleRunes)
	if !ok {
		return false
	}
	matched, err := r.matchCandidate(c)
	return err == nil && matched
}

// MatchRelaxedLine 使用放宽版正则匹配清理后的单行文本（供 diagnose 正文探针复用）。
func (r *CompiledRule) MatchRelaxedLine(cleaned string) bool {
	re := r.RelaxedRegex
	if re == nil {
		re = r.Regex
	}
	matched, err := regexguard.MatchLine(re, cleaned)
	return err == nil && matched
}

func (r *CompiledRule) matchCandidate(c candidateLine) (bool, error) {
	if c.RuneLen > r.MaxTitleRunes {
		return false, nil
	}
	if !r.Strong {
		if c.HasSentenceEnd || c.CommaCount > 2 {
			return false, nil
		}
	}
	if r.IsNumberOnly && isPureNumberNoise(c.Cleaned) {
		return false, nil
	}
	if r.IsCNNumberOnly && isPureCNNumberNoise(c.Cleaned) {
		return false, nil
	}
	ok, err := regexguard.MatchLine(r.Regex, c.Cleaned)
	if err != nil || !ok {
		return ok, err
	}
	// 对无分隔符直连标题（如 "第一章初入江湖"），取消强规则的句末标点豁免，严防误切正文长句。
	if r.Strong && hasUnseparatedCNTitleUnit(c.Cleaned) && (c.HasSentenceEnd || c.CommaCount > 1) {
		return false, nil
	}
	return true, nil
}

func hasUnseparatedCNTitleUnit(cleaned string) bool {
	runes := []rune(stripMarkdownHeadingPrefix(cleaned))
	for i := range runes {
		if runes[i] != '第' {
			continue
		}
		p := skipInlineSpaces(runes, i+1)
		v, end, ok := scanSingleNumeralToken(runes, p)
		if !ok {
			continue
		}
		after := skipOptionalDecimal(runes, end)
		if after == end {
			if _, end2, hasRange := parseTrailingRangeNumeral(runes, end, v); hasRange {
				after = end2
			}
		}
		u := skipInlineSpaces(runes, after)
		if u >= len(runes) {
			return false
		}
		if runes[u] != '章' && runes[u] != '回' && runes[u] != '话' {
			continue
		}
		if u+1 >= len(runes) {
			return false
		}
		next := runes[u+1]
		if unicode.IsSpace(next) || strings.ContainsRune(":：、.．·-—_（(【[「『《“~～/&,", next) {
			return false
		}
		return true
	}
	return false
}

func compileRelaxedRegex(rawPattern string, fallback *regexp2.Regexp) *regexp2.Regexp {
	pat := strings.TrimPrefix(rawPattern, "^")
	relaxedPat := fmt.Sprintf(`^.{0,4}%s`, pat)
	re, err := regexguard.Compile(relaxedPat, regexguard.Options{IgnoreCase: true})
	if err != nil {
		return fallback
	}
	return re
}

// matchRelaxed 供跳号回扫使用：放宽行首最多 4 个任意装饰字符与句末标点限制。
func (r *CompiledRule) matchRelaxed(cleaned string) (bool, error) {
	if r.RelaxedRegex == nil {
		r.RelaxedRegex = compileRelaxedRegex(r.RawPattern, r.Regex)
	}
	return regexguard.MatchLine(r.RelaxedRegex, cleaned)
}

// CleanDisplayTitle 清理标题首尾装饰符、行首 Markdown 井号与多余空白，规范化展示标题。
func CleanDisplayTitle(raw string) string {
	s := strings.TrimSpace(StripInvisible(raw))
	if s == "" {
		return ""
	}
	s = stripMarkdownHeadingPrefix(s)
	for range 3 {
		next := stripOuterDecorators(s)
		if next == s {
			break
		}
		s = strings.TrimSpace(next)
	}
	var sb strings.Builder
	sb.Grow(len(s))
	lastSpace := false
	for _, r := range s {
		if unicode.IsSpace(r) {
			if !lastSpace {
				sb.WriteByte(' ')
				lastSpace = true
			}
			continue
		}
		sb.WriteRune(r)
		lastSpace = false
	}
	return strings.TrimSpace(sb.String())
}

func stripMarkdownHeadingPrefix(s string) string {
	trimmed := strings.TrimSpace(s)
	if !strings.HasPrefix(trimmed, "#") {
		return trimmed
	}
	i := 0
	for i < len(trimmed) && i < 6 && trimmed[i] == '#' {
		i++
	}
	if i == 0 || i >= len(trimmed) {
		return trimmed
	}
	rest := trimmed[i:]
	if strings.HasPrefix(rest, " ") || strings.HasPrefix(rest, "\t") || strings.HasPrefix(rest, "\u3000") {
		return strings.TrimSpace(rest)
	}
	return trimmed
}

func stripOuterDecorators(s string) string {
	runes := []rune(s)
	if len(runes) < 2 {
		return s
	}
	pairs := [][2]rune{{'【', '】'}, {'[', ']'}, {'《', '》'}}
	for _, p := range pairs {
		if runes[0] == p[0] && runes[len(runes)-1] == p[1] {
			inner := runes[1 : len(runes)-1]
			if !strings.ContainsRune(string(inner), p[1]) {
				return string(inner)
			}
		}
	}
	trimmed := strings.Trim(s, "=*~─━═★☆")
	if len(trimmed) > 0 && len(trimmed) < len(s) {
		return trimmed
	}
	return s
}
