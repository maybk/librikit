// Package filter 提供基于编译章节单元的 AND/OR 流式纯文本与按行正则过滤。
package filter

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"unicode"

	"github.com/dlclark/regexp2/v2"

	"librikit/libricore"
	"librikit/libricore/internal/regexguard"
	"librikit/libricore/textio"
)

type compiledCondition struct {
	spec       libricore.FilterCondition
	re         *regexp2.Regexp
	literalSeq []rune
}

// NeedsDocument 报告过滤条件是否必须读取正文磁盘内容；仅按标题过滤时可零 I/O 纯内存执行。
func NeedsDocument(spec *libricore.FilterSpec) bool {
	if spec == nil {
		return false
	}
	for _, c := range spec.Conditions {
		if c.Scope != libricore.FilterScopeTitle {
			return true
		}
	}
	return false
}

// Evaluate 对编译后的章节单元执行 AND/OR 条件过滤；spec 为 nil 时原样透传。
func Evaluate(
	ctx context.Context,
	doc *textio.Document,
	units []libricore.CompiledUnit,
	spec *libricore.FilterSpec,
) ([]libricore.CompiledUnit, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if spec == nil {
		return units, nil
	}
	if err := spec.Validate(); err != nil {
		return nil, err
	}
	needDoc := NeedsDocument(spec)
	if needDoc && doc == nil {
		return nil, libricore.NewError(libricore.CodeInputEmpty, "nil document for filter")
	}

	compiled := make([]compiledCondition, len(spec.Conditions))
	for i, c := range spec.Conditions {
		cc := compiledCondition{spec: c}
		if c.Regex {
			re, err := regexguard.Compile(c.Keyword, regexguard.Options{IgnoreCase: !c.CaseSensitive})
			if err != nil {
				return nil, err
			}
			cc.re = re
		} else {
			norm := strings.Join(strings.Fields(c.Keyword), " ")
			if !c.CaseSensitive {
				norm = strings.ToLower(norm)
			}
			cc.literalSeq = []rune(norm)
		}
		compiled[i] = cc
	}

	var reader *os.File
	var seqReader *textio.SequentialReader
	if needDoc {
		var err error
		reader, err = doc.OpenReader()
		if err != nil {
			return nil, err
		}
		defer func() { _ = reader.Close() }()
		seqReader = doc.NewSequentialReader(reader)
	}

	matched := make([]libricore.CompiledUnit, 0, len(units))
	for _, u := range units {
		if err := ctx.Err(); err != nil {
			return nil, libricore.WrapError(libricore.CodeCanceled, "filter canceled", err)
		}
		ok, err := matchUnit(ctx, doc, reader, seqReader, u, spec.Operator, compiled)
		if err != nil {
			return nil, err
		}
		if ok {
			matched = append(matched, u)
		}
	}
	if len(matched) == 0 {
		return nil, libricore.NewError(libricore.CodePlanFilterEmpty, "no chapters matched filter conditions")
	}
	return matched, nil
}

func matchUnit(
	ctx context.Context,
	doc *textio.Document,
	reader io.ReaderAt,
	seqReader *textio.SequentialReader,
	unit libricore.CompiledUnit,
	operator string,
	conditions []compiledCondition,
) (bool, error) {
	for _, cc := range conditions {
		hit, err := matchCondition(ctx, doc, reader, seqReader, unit, cc)
		if err != nil {
			return false, err
		}
		if cc.spec.Match == libricore.FilterMatchNotContains {
			hit = !hit
		}
		if operator == libricore.FilterOperatorAND && !hit {
			return false, nil
		}
		if operator == libricore.FilterOperatorOR && hit {
			return true, nil
		}
	}
	return operator == libricore.FilterOperatorAND, nil
}

func matchCondition(
	ctx context.Context,
	doc *textio.Document,
	reader io.ReaderAt,
	seqReader *textio.SequentialReader,
	unit libricore.CompiledUnit,
	cc compiledCondition,
) (bool, error) {
	if cc.spec.Scope == libricore.FilterScopeTitle {
		return matchString(cc, unit.Title.Display)
	}

	// Scope=all 时先检查覆盖后的显示标题（用户可能已改名）。
	if cc.spec.Scope == libricore.FilterScopeAll {
		if hit, err := matchString(cc, unit.Title.Display); err != nil || hit {
			return hit, err
		}
	}

	for _, rng := range unit.Ranges {
		startLine := rng.StartLine
		if cc.spec.Scope == libricore.FilterScopeBody && unit.Title.Line >= 0 && startLine == unit.Title.Line {
			startLine++
		}
		if startLine > rng.EndLine {
			continue
		}
		if cc.spec.Regex {
			hit, err := matchLinesRegex(ctx, doc, reader, seqReader, startLine, rng.EndLine, cc.re)
			if err != nil || hit {
				return hit, err
			}
			continue
		}
		firstLn, ok1 := doc.Line(startLine)
		lastLn, ok2 := doc.Line(rng.EndLine)
		if !ok1 || !ok2 {
			continue
		}
		startByte := max(firstLn.Start, rng.Start)
		endByte := min(lastLn.End, rng.End)
		if endByte <= startByte {
			continue
		}
		section := io.NewSectionReader(reader, startByte, endByte-startByte)
		hit, err := matchStreamLiteral(ctx, section, cc)
		if err != nil || hit {
			return hit, err
		}
	}
	return false, nil
}

func matchString(cc compiledCondition, text string) (bool, error) {
	if cc.spec.Regex {
		return regexguard.MatchLine(cc.re, text)
	}
	return matchStreamLiteral(context.Background(), strings.NewReader(text), cc)
}

func matchLinesRegex(ctx context.Context, doc *textio.Document, reader io.ReaderAt, seqReader *textio.SequentialReader, startLine, endLine int, re *regexp2.Regexp) (bool, error) {
	for i := startLine; i <= endLine; i++ {
		if i%4096 == 0 {
			if err := ctx.Err(); err != nil {
				return false, libricore.WrapError(libricore.CodeCanceled, "filter canceled", err)
			}
		}
		var (
			line string
			err  error
		)
		if seqReader != nil {
			line, err = seqReader.ReadLine(i)
		} else {
			line, err = doc.ReadLineAt(reader, i)
		}
		if err != nil {
			return false, err
		}
		ok, err := regexguard.MatchLine(re, line)
		if err != nil {
			return false, err
		}
		if ok {
			return true, nil
		}
	}
	return false, nil
}

// matchStreamLiteral 流式滑动窗口匹配：连续空白归并为单空格，支持大小写与英文整词边界，内存 O(len(keyword))。
func matchStreamLiteral(ctx context.Context, src io.Reader, cc compiledCondition) (bool, error) {
	target := cc.literalSeq
	if len(target) == 0 {
		return false, nil
	}
	br := bufio.NewReaderSize(src, 32*1024)
	window := make([]rune, 0, len(target))
	var before rune
	hasBefore := false
	pendingWholeWord := false
	inSpace := false
	seenNonSpace := false
	steps := 0

	for {
		steps++
		if steps%8192 == 0 {
			if err := ctx.Err(); err != nil {
				return false, libricore.WrapError(libricore.CodeCanceled, "filter canceled", err)
			}
		}
		r, _, err := br.ReadRune()
		if err != nil {
			if errors.Is(err, io.EOF) {
				return pendingWholeWord, nil
			}
			return false, err
		}
		if unicode.IsSpace(r) {
			if !seenNonSpace || inSpace {
				continue
			}
			inSpace = true
			r = ' '
		} else {
			seenNonSpace = true
			inSpace = false
		}
		if !cc.spec.CaseSensitive {
			r = unicode.ToLower(r)
		}
		if pendingWholeWord {
			if !isASCIIWordRune(r) {
				return true, nil
			}
			pendingWholeWord = false
		}
		if len(window) == len(target) {
			before = window[0]
			hasBefore = true
			copy(window, window[1:])
			window = window[:len(window)-1]
		}
		window = append(window, r)
		if len(window) != len(target) || !equalRunes(window, target) {
			continue
		}
		if !cc.spec.WholeWord {
			return true, nil
		}
		// WholeWord 仅对字母数字生效，中文字符按字符匹配。
		if !isASCIIWordRune(target[0]) && !isASCIIWordRune(target[len(target)-1]) {
			return true, nil
		}
		leftOK := !isASCIIWordRune(target[0]) || !hasBefore || !isASCIIWordRune(before)
		if !leftOK {
			continue
		}
		if !isASCIIWordRune(target[len(target)-1]) {
			return true, nil
		}
		pendingWholeWord = true
	}
}

func equalRunes(a, b []rune) bool {
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func isASCIIWordRune(r rune) bool {
	return r == '_' || (r >= '0' && r <= '9') || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z')
}
