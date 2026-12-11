package clean

import (
	"context"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/dlclark/regexp2/v2"

	"librikit/libricore"
	"librikit/libricore/internal/regexguard"
)

type lineRow struct {
	num  int
	text string
}

// executeOnLines 按固定顺序串联清洗各阶段，同时返回输出行到原始 0-based 行号的映射表。
func executeOnLines(
	ctx context.Context,
	inLines []string,
	lineNums []int,
	spec libricore.CleanSpec,
	opts Options,
) ([]string, []int, Report, error) {
	p := buildActivePlan(spec)
	rows := make([]lineRow, len(inLines))
	for i := range inLines {
		rows[i] = lineRow{num: lineNums[i], text: inLines[i]}
	}

	rows, diags, chA, err := runStageLineFilters(ctx, p, rows)
	if err != nil {
		return nil, nil, Report{}, err
	}
	rows, chB, err := runStageUserRules(ctx, p, rows, opts)
	if err != nil {
		return nil, nil, Report{}, err
	}
	rows, chC := runStageUnwrap(p, rows, opts)
	outLines, originLines, chD, err := runStageFormatters(ctx, p, rows)
	if err != nil {
		return nil, nil, Report{}, err
	}

	rep := Report{
		Rules:       make([]RuleReport, 0, len(p.orderedTrackers)),
		Changed:     chA || chB || chC || chD,
		Diagnostics: diags,
	}
	for _, rt := range p.orderedTrackers {
		rep.Rules = append(rep.Rules, rt.report)
		rep.Samples = append(rep.Samples, rt.samples...)
	}
	return outLines, originLines, rep, nil
}

// 阶段 A：zero-width -> control-chars -> mojibake-scan -> ad-lines。
func runStageLineFilters(ctx context.Context, p *activePlan, rows []lineRow) ([]lineRow, []libricore.Diagnostic, bool, error) {
	var diags []libricore.Diagnostic
	mojibakeLines := 0
	changed := false
	out := make([]lineRow, 0, len(rows))

	for i, r := range rows {
		if i%4096 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, nil, false, libricore.WrapError(libricore.CodeCanceled, "clean canceled", err)
			}
		}
		cur := r.text
		if p.zeroWidth != nil {
			if next, hits := stripZeroWidth(cur); hits > 0 {
				p.zeroWidth.recordHit(r.num, cur, next)
				cur = next
				changed = true
			}
		}
		if p.controlChars != nil {
			if next, hits := stripControlChars(cur); hits > 0 {
				p.controlChars.recordHit(r.num, cur, next)
				cur = next
				changed = true
			}
		}
		if p.mojibake != nil {
			if sc := scoreMojibakeLine(cur); sc >= p.mojibakeThr {
				p.mojibake.recordHit(r.num, cur, cur)
				mojibakeLines++
				if len(diags) < 100 {
					diags = append(diags, libricore.Diagnostic{
						Code:     libricore.DiagCleanMojibakeLine,
						Severity: libricore.SeverityWarning,
						Scope:    libricore.ScopeChapter,
						Source:   libricore.SourceClean,
						Line:     r.num,
						Params:   map[string]string{"score": strconv.Itoa(sc)},
					})
				}
			}
		}
		if p.adLines != nil && matchesAdLine(cur, p.adKeywords) {
			p.adLines.recordDelete(r.num, cur)
			changed = true
			continue
		}
		out = append(out, lineRow{num: r.num, text: cur})
	}

	if p.mojibake != nil && len(rows) > 0 && float64(mojibakeLines)/float64(len(rows)) > 0.01 {
		diags = append(diags, libricore.Diagnostic{
			Code:     libricore.DiagTextIOMaybeWrongCharset,
			Severity: libricore.SeverityWarning,
			Scope:    libricore.ScopeBook,
			Source:   libricore.SourceClean,
			Line:     -1,
			Params:   map[string]string{"lines": strconv.Itoa(mojibakeLines)},
		})
	}
	return out, diags, changed, nil
}

// 阶段 B：按列表顺序执行用户规则（replace / delete-line / delete-block）。
func runStageUserRules(ctx context.Context, p *activePlan, rows []lineRow, opts Options) ([]lineRow, bool, error) {
	changed := false
	for i := range p.userRules {
		ur := &p.userRules[i]
		if ur.failed {
			continue
		}
		nextRows := make([]lineRow, 0, len(rows))
		inBlock := false
		for j, r := range rows {
			if j%4096 == 0 {
				if err := ctx.Err(); err != nil {
					return nil, false, libricore.WrapError(libricore.CodeCanceled, "clean canceled", err)
				}
			}
			switch ur.spec.Kind {
			case KindReplace:
				updated, hit, err := applyUserReplace(ur, r.text)
				if err != nil {
					ur.failed = true
					ur.tracker.report.Err = string(extractErrCode(err))
					nextRows = append(nextRows, r)
					continue
				}
				if hit {
					ur.tracker.recordHit(r.num, r.text, updated)
					changed = true
					r.text = updated
				}
				nextRows = append(nextRows, r)

			case KindDeleteLine:
				matched, err := matchUserPattern(ur.patRe, ur.spec.Pattern, ur.spec.Regex, ur.spec.CaseSensitive, r.text)
				if err != nil {
					ur.failed = true
					ur.tracker.report.Err = string(extractErrCode(err))
					nextRows = append(nextRows, r)
					continue
				}
				if matched {
					ur.tracker.recordDelete(r.num, r.text)
					changed = true
					continue
				}
				nextRows = append(nextRows, r)

			case KindDeleteBlock:
				if !inBlock {
					started, err := matchUserPattern(ur.startRe, ur.spec.Start, ur.spec.Regex, ur.spec.CaseSensitive, r.text)
					if err != nil {
						ur.failed = true
						ur.tracker.report.Err = string(extractErrCode(err))
						nextRows = append(nextRows, r)
						continue
					}
					if started {
						inBlock = true
						ur.tracker.recordDelete(r.num, r.text)
						changed = true
						continue
					}
					nextRows = append(nextRows, r)
				} else {
					if ur.spec.UntilHeading && opts.IsHeadingCandidate != nil && opts.IsHeadingCandidate(r.text) {
						inBlock = false
						nextRows = append(nextRows, r)
						continue
					}
					ur.tracker.recordDelete(r.num, r.text)
					changed = true
					if ur.spec.End != "" {
						ended, err := matchUserPattern(ur.endRe, ur.spec.End, ur.spec.Regex, ur.spec.CaseSensitive, r.text)
						if err != nil {
							ur.failed = true
							ur.tracker.report.Err = string(extractErrCode(err))
							inBlock = false
						} else if ended {
							inBlock = false
						}
					}
				}
			default:
				nextRows = append(nextRows, r)
			}
		}
		rows = nextRows
	}
	return rows, changed, nil
}

// 阶段 C：硬换行合并（必须在 indent 之前运行）。
func runStageUnwrap(p *activePlan, rows []lineRow, opts Options) ([]lineRow, bool) {
	if p.unwrap == nil || len(rows) <= 1 {
		return rows, false
	}
	plain := make([]string, len(rows))
	for i, r := range rows {
		plain[i] = r.text
	}
	needed, median := detectHardWrapStatistics(plain)
	if !needed {
		return rows, false
	}

	threshold := int(float64(median) * p.unwrapFactor)
	merged := make([]lineRow, 0, len(rows))
	changed := false
	for i := 0; i < len(rows); i++ {
		cur := rows[i]
		for i+1 < len(rows) {
			next := rows[i+1]
			curTrim := strings.TrimSpace(cur.text)
			nextTrim := strings.TrimSpace(next.text)
			if curTrim == "" || nextTrim == "" {
				break
			}
			if utf8.RuneCountInString(curTrim) < threshold {
				break
			}
			lastRune, _ := utf8.DecodeLastRuneInString(curTrim)
			if isUnwrapStopPunct(lastRune) || startsWithParagraphIndent(next.text) {
				break
			}
			if opts.IsHeadingCandidate != nil && opts.IsHeadingCandidate(next.text) {
				break
			}
			before := cur.text
			cur.text = joinUnwrappedLines(cur.text, next.text)
			p.unwrap.recordHit(cur.num, before, cur.text)
			p.unwrap.report.LinesDel++
			changed = true
			i++
		}
		merged = append(merged, cur)
	}
	return merged, changed
}

// 阶段 D：punct-width -> fullwidth-ascii -> indent -> trailing-space -> blank-lines。
func runStageFormatters(ctx context.Context, p *activePlan, rows []lineRow) ([]string, []int, bool, error) {
	outLines := make([]string, 0, len(rows))
	originLines := make([]int, 0, len(rows))
	consecutiveBlanks := 0
	changed := false

	for i, r := range rows {
		if i%4096 == 0 {
			if err := ctx.Err(); err != nil {
				return nil, nil, false, libricore.WrapError(libricore.CodeCanceled, "clean canceled", err)
			}
		}
		cur := r.text
		if p.punctWidth != nil {
			if next, hits := convertPunctWidth(cur, p.punctScope); hits > 0 {
				p.punctWidth.recordHit(r.num, cur, next)
				cur = next
				changed = true
			}
		}
		if p.fullwidth != nil {
			if next, hits := convertFullwidthASCII(cur); hits > 0 {
				p.fullwidth.recordHit(r.num, cur, next)
				cur = next
				changed = true
			}
		}
		if p.indent != nil {
			if next, hit := applyIndent(cur, p.indentMode); hit {
				p.indent.recordHit(r.num, cur, next)
				cur = next
				changed = true
			}
		}
		if p.trailingSpace != nil {
			if next, hit := stripTrailingSpace(cur); hit {
				p.trailingSpace.recordHit(r.num, cur, next)
				cur = next
				changed = true
			}
		}
		if p.blankLines != nil {
			if strings.TrimSpace(cur) == "" {
				consecutiveBlanks++
				if consecutiveBlanks > p.blankMax {
					p.blankLines.recordDelete(r.num, cur)
					changed = true
					continue
				}
			} else {
				consecutiveBlanks = 0
			}
		}
		outLines = append(outLines, cur)
		originLines = append(originLines, r.num)
	}
	return outLines, originLines, changed, nil
}

func applyUserReplace(ur *compiledUserRule, line string) (string, bool, error) {
	if ur.spec.Pattern == "" {
		return line, false, nil
	}
	if ur.spec.Regex {
		return regexguard.ReplaceAll(ur.patRe, line, ur.spec.Replacement)
	}
	if ur.spec.CaseSensitive {
		next := strings.ReplaceAll(line, ur.spec.Pattern, ur.spec.Replacement)
		return next, next != line, nil
	}
	if !strings.Contains(strings.ToLower(line), strings.ToLower(ur.spec.Pattern)) {
		return line, false, nil
	}
	return regexguard.ReplaceAll(ur.patRe, line, ur.spec.Replacement)
}

func matchUserPattern(re *regexp2.Regexp, pattern string, isRegex, caseSensitive bool, line string) (bool, error) {
	if pattern == "" {
		return false, nil
	}
	if isRegex {
		return regexguard.MatchLine(re, line)
	}
	if caseSensitive {
		return strings.Contains(line, pattern), nil
	}
	return strings.Contains(strings.ToLower(line), strings.ToLower(pattern)), nil
}
