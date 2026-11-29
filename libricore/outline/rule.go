package outline

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/dlclark/regexp2/v2"

	"librikit/libricore"
	"librikit/libricore/internal/regexguard"
	"librikit/libricore/outline/builtin"
)

const anyOrdinalExpr = `(?:[0-9０-９]{1,6}|[零〇一二两三四五六七八九十百千万壹贰叁肆伍陆柒捌玖拾佰仟萬]{1,10}|[IVXLCDMivxlcdm]{1,12})`

// CompiledRule 表示一条编译完成、可直接用于章节匹配的规则。
type CompiledRule struct {
	ID            string
	Level         libricore.Level
	IsSpecial     bool
	Strong        bool
	MaxTitleRunes int
	Order         int
	IsNumberOnly  bool
	IsDerived     bool
	RawPattern    string
	Regex         *regexp2.Regexp
	RelaxedRegex  *regexp2.Regexp // 跳号回扫时使用的放宽版本（延迟或按需编译）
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
	sb.WriteString(`(?:$|[\s　:：、.．·\-—_（(【\[].*)$`)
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
	return &CompiledRule{
		ID:            def.ID,
		Level:         lvl,
		IsSpecial:     def.IsSpecial(),
		Strong:        def.Strong,
		MaxTitleRunes: maxRunes,
		Order:         def.Order,
		IsNumberOnly:  def.ID == "builtin:number-title",
		RawPattern:    pattern,
		Regex:         re,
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
	runes := []rune(cleaned)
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
		if unicode.IsSpace(next) || strings.ContainsRune(":：、.．·-—_（(【[~～/&,", next) {
			return false
		}
		return true
	}
	return false
}

// matchRelaxed 供跳号回扫使用：放宽行首最多 4 个任意装饰字符与句末标点限制。
func (r *CompiledRule) matchRelaxed(cleaned string) (bool, error) {
	if r.RelaxedRegex == nil {
		pat := strings.TrimPrefix(r.RawPattern, "^")
		relaxedPat := fmt.Sprintf(`^.{0,4}%s`, pat)
		re, err := regexguard.Compile(relaxedPat, regexguard.Options{IgnoreCase: true})
		if err != nil {
			re = r.Regex
		}
		r.RelaxedRegex = re
	}
	return regexguard.MatchLine(r.RelaxedRegex, cleaned)
}

// CleanDisplayTitle 清理标题首尾装饰符与多余空白，规范化展示标题。
func CleanDisplayTitle(raw string) string {
	s := strings.TrimSpace(StripInvisible(raw))
	if s == "" {
		return ""
	}
	// 去除成对对称外层装饰符号（如 "=== 第三章 ==="、"【第一章】"、"~第二章~"）。
	for range 3 {
		next := stripOuterDecorators(s)
		if next == s {
			break
		}
		s = strings.TrimSpace(next)
	}
	// 合并连续空格与全角空格为单个半角空格，保持整洁。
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

func stripOuterDecorators(s string) string {
	runes := []rune(s)
	if len(runes) < 2 {
		return s
	}
	// 对称括号剥离（仅剥离包裹整行的外壳，保留局部如 "第一章 启程（上）"）。
	pairs := [][2]rune{{'【', '】'}, {'[', ']'}, {'《', '》'}}
	for _, p := range pairs {
		if runes[0] == p[0] && runes[len(runes)-1] == p[1] {
			// 确保中间没有提前闭合。
			inner := runes[1 : len(runes)-1]
			if !strings.ContainsRune(string(inner), p[1]) {
				return string(inner)
			}
		}
	}
	// 首尾重复符号装饰（如 "=== 标题 ===" / "*** 标题 ***" / "~~~ 标题 ~~~"）。
	trimmed := strings.Trim(s, "=*~─━═★☆")
	if len(trimmed) > 0 && len(trimmed) < len(s) {
		return trimmed
	}
	return s
}
