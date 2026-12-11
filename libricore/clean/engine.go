package clean

import (
	"bufio"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"uuid"

	"github.com/dlclark/regexp2/v2"

	"librikit/libricore"
	"librikit/libricore/textio"
)

const (
	largePreviewThresholdBytes int64 = 50 * 1024 * 1024
	previewSampleLines               = 2000
	maxFirstLinesPerRule             = 20
	maxSamplesPerRule                = 20
)

type activePlan struct {
	zeroWidth     *ruleTracker
	controlChars  *ruleTracker
	mojibake      *ruleTracker
	mojibakeThr   int
	adLines       *ruleTracker
	adKeywords    []string
	userRules     []compiledUserRule
	unwrap        *ruleTracker
	unwrapFactor  float64
	punctWidth    *ruleTracker
	punctScope    string
	fullwidth     *ruleTracker
	indent        *ruleTracker
	indentMode    string
	trailingSpace *ruleTracker
	blankLines    *ruleTracker
	blankMax      int

	orderedTrackers []*ruleTracker
}

type ruleTracker struct {
	report      RuleReport
	samples     []DiffSample
	detectOnly  bool
	ruleKind    string
	rulePattern string
}

func (rt *ruleTracker) recordHit(lineNo int, before, after string) {
	rt.report.Hits++
	if len(rt.report.FirstLines) < maxFirstLinesPerRule &&
		(len(rt.report.FirstLines) == 0 || rt.report.FirstLines[len(rt.report.FirstLines)-1] != lineNo) {
		rt.report.FirstLines = append(rt.report.FirstLines, lineNo)
	}
	if !rt.detectOnly && len(rt.samples) < maxSamplesPerRule && before != after {
		rt.samples = append(rt.samples, DiffSample{
			RuleID:      rt.report.RuleID,
			RuleKind:    rt.ruleKind,
			RulePattern: rt.rulePattern,
			Line:        lineNo,
			Before:      truncateSample(before),
			After:       truncateSample(after),
		})
	}
}

func (rt *ruleTracker) recordDelete(lineNo int, before string) {
	rt.report.Hits++
	rt.report.LinesDel++
	if len(rt.report.FirstLines) < maxFirstLinesPerRule {
		rt.report.FirstLines = append(rt.report.FirstLines, lineNo)
	}
	if len(rt.samples) < maxSamplesPerRule {
		rt.samples = append(rt.samples, DiffSample{
			RuleID:      rt.report.RuleID,
			RuleKind:    rt.ruleKind,
			RulePattern: rt.rulePattern,
			Line:        lineNo,
			Before:      truncateSample(before),
			After:       "",
		})
	}
}

type compiledUserRule struct {
	spec    libricore.CleanRuleSpec
	tracker *ruleTracker
	patRe   *regexp2.Regexp
	startRe *regexp2.Regexp
	endRe   *regexp2.Regexp
	failed  bool
}

// HasMutatingRules 报告清洗配置中是否启用了任何会改写文本的规则（仅启用 mojibake-scan 时为 false）。
func HasMutatingRules(spec libricore.CleanSpec) bool {
	for _, r := range spec.Rules {
		if !r.Enabled {
			continue
		}
		if r.Ref == RuleMojibakeScan {
			continue
		}
		if r.Ref == RuleIndent && paramString(r.Params, "mode", "keep") == "keep" {
			continue
		}
		return true
	}
	return false
}

// ApplyLines 直接对内存中的逻辑行切片执行清洗，不写临时文件；未修改时返回原行副本与统计报告。
func ApplyLines(ctx context.Context, lines []string, spec libricore.CleanSpec, opts Options) ([]string, Report, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if len(lines) == 0 || len(spec.Rules) == 0 {
		out := make([]string, len(lines))
		copy(out, lines)
		return out, Report{}, nil
	}
	lineNums := make([]int, len(lines))
	for i := range lines {
		lineNums[i] = i
	}
	outLines, originLines, rep, err := executeOnLines(ctx, lines, lineNums, spec, opts)
	if err != nil {
		return nil, Report{}, err
	}
	if !rep.Changed {
		out := make([]string, len(lines))
		copy(out, lines)
		return out, rep, nil
	}
	outLines, _ = flattenEmbeddedNewlines(outLines, originLines)
	return outLines, rep, nil
}

// Preview 只统计与采样不写盘；大于 50 MB 且未开启 FullScan 时抽样 2000 行并标注 Sampled=true。
func Preview(ctx context.Context, doc *textio.Document, spec libricore.CleanSpec, opts Options) (Report, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if doc == nil {
		return Report{}, libricore.NewError(libricore.CodeInputEmpty, "nil document")
	}
	if len(spec.Rules) == 0 {
		return Report{}, nil
	}

	sampled := !opts.FullScan && doc.NormalizedBytes() > largePreviewThresholdBytes
	lines, lineNums, err := readLinesForClean(ctx, doc, sampled)
	if err != nil {
		return Report{}, err
	}
	_, _, rep, err := executeOnLines(ctx, lines, lineNums, spec, opts)
	if err != nil {
		return Report{}, err
	}
	rep.Sampled = sampled
	return rep, nil
}

// Apply 对文档执行清洗：若未发生任何修改则零复制返回原 doc；否则将结果写入缓存并构建新 Document。
func Apply(ctx context.Context, doc *textio.Document, spec libricore.CleanSpec, cacheDir string, opts Options) (*textio.Document, Report, error) {
	cleaned, rep, _, err := ApplyMapped(ctx, doc, spec, cacheDir, opts)
	return cleaned, rep, err
}

// ApplyMapped 执行清洗并额外返回输出行到原始 0-based 行号的单调映射表（未修改时返回 nil 映射）。
func ApplyMapped(ctx context.Context, doc *textio.Document, spec libricore.CleanSpec, cacheDir string, opts Options) (*textio.Document, Report, []int, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if doc == nil {
		return nil, Report{}, nil, libricore.NewError(libricore.CodeInputEmpty, "nil document")
	}
	if len(spec.Rules) == 0 {
		return doc, Report{}, nil, nil
	}

	lines, lineNums, err := readLinesForClean(ctx, doc, false)
	if err != nil {
		return nil, Report{}, nil, err
	}
	outLines, originLines, rep, err := executeOnLines(ctx, lines, lineNums, spec, opts)
	if err != nil {
		return nil, Report{}, nil, err
	}
	if !rep.Changed {
		return doc, rep, nil, nil
	}

	outLines, originLines = flattenEmbeddedNewlines(outLines, originLines)
	cachePath, err := writeLinesToCache(outLines, cacheDir)
	if err != nil {
		return nil, Report{}, nil, err
	}
	cleanedDoc, err := textio.OpenTempUTF8(ctx, cachePath, doc.Source())
	if err != nil {
		_ = os.Remove(cachePath)
		return nil, Report{}, nil, err
	}
	return cleanedDoc, rep, originLines, nil
}

// flattenEmbeddedNewlines 展开用户替换规则可能插入的换行符，确保输出物理行与 originLines 严格 1:1 对齐。
func flattenEmbeddedNewlines(lines []string, origins []int) ([]string, []int) {
	hasEmbedded := false
	for _, ln := range lines {
		if strings.ContainsAny(ln, "\r\n") {
			hasEmbedded = true
			break
		}
	}
	if !hasEmbedded {
		return lines, origins
	}
	flatLines := make([]string, 0, len(lines))
	flatOrigins := make([]int, 0, len(origins))
	for i, ln := range lines {
		orig := origins[i]
		if !strings.ContainsAny(ln, "\r\n") {
			flatLines = append(flatLines, ln)
			flatOrigins = append(flatOrigins, orig)
			continue
		}
		norm := strings.ReplaceAll(strings.ReplaceAll(ln, "\r\n", "\n"), "\r", "\n")
		for part := range strings.SplitSeq(norm, "\n") {
			flatLines = append(flatLines, part)
			flatOrigins = append(flatOrigins, orig)
		}
	}
	return flatLines, flatOrigins
}

func writeLinesToCache(outLines []string, cacheDir string) (string, error) {
	if strings.TrimSpace(cacheDir) == "" {
		cacheDir = os.TempDir()
	}
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		return "", libricore.WrapError(libricore.CodeTextIODecodeFailed, "prepare clean cache dir failed", err)
	}
	cachePath := filepath.Join(cacheDir, uuid.NewV7().String()+".clean.txt")
	f, err := os.OpenFile(cachePath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return "", libricore.WrapError(libricore.CodeTextIODecodeFailed, "create clean cache file failed", err)
	}
	bw := bufio.NewWriterSize(f, 64*1024)
	for i, ln := range outLines {
		if _, err := bw.WriteString(ln); err != nil {
			_ = f.Close()
			_ = os.Remove(cachePath)
			return "", err
		}
		if i+1 < len(outLines) {
			if err := bw.WriteByte('\n'); err != nil {
				_ = f.Close()
				_ = os.Remove(cachePath)
				return "", err
			}
		}
	}
	if err := bw.Flush(); err != nil {
		_ = f.Close()
		_ = os.Remove(cachePath)
		return "", err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(cachePath)
		return "", err
	}
	return cachePath, nil
}

func readLinesForClean(ctx context.Context, doc *textio.Document, sampled bool) ([]string, []int, error) {
	total := doc.LineCount()
	if total == 0 {
		return nil, nil, nil
	}
	reader, err := doc.OpenReader()
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = reader.Close() }()

	sr := doc.NewSequentialReader(reader)
	if !sampled || total <= previewSampleLines {
		lines := make([]string, total)
		nums := make([]int, total)
		for i := range total {
			if i%4096 == 0 {
				if err := ctx.Err(); err != nil {
					return nil, nil, libricore.WrapError(libricore.CodeCanceled, "clean read canceled", err)
				}
			}
			s, rErr := sr.ReadLine(i)
			if rErr != nil {
				return nil, nil, rErr
			}
			lines[i] = s
			nums[i] = i
		}
		return lines, nums, nil
	}

	step := float64(total) / float64(previewSampleLines)
	lines := make([]string, 0, previewSampleLines)
	nums := make([]int, 0, previewSampleLines)
	for k := range previewSampleLines {
		idx := min(int(float64(k)*step), total-1)
		s, rErr := sr.ReadLine(idx)
		if rErr != nil {
			return nil, nil, rErr
		}
		lines = append(lines, s)
		nums = append(nums, idx)
	}
	return lines, nums, nil
}

func buildActivePlan(spec libricore.CleanSpec) *activePlan {
	p := &activePlan{
		mojibakeThr:  4,
		unwrapFactor: 0.4,
		punctScope:   "cjk-only",
		blankMax:     1,
	}
	addTracker := func(id string, detectOnly bool) *ruleTracker {
		rt := &ruleTracker{
			report:     RuleReport{RuleID: id},
			detectOnly: detectOnly,
		}
		p.orderedTrackers = append(p.orderedTrackers, rt)
		return rt
	}

	userIdx := 1
	for _, r := range spec.Rules {
		if !r.Enabled {
			continue
		}
		switch r.Ref {
		case RuleZeroWidth:
			p.zeroWidth = addTracker(RuleZeroWidth, false)
		case RuleControlChars:
			p.controlChars = addTracker(RuleControlChars, false)
		case RuleMojibakeScan:
			p.mojibake = addTracker(RuleMojibakeScan, true)
			p.mojibakeThr = max(1, paramInt(r.Params, "threshold", 4))
		case RuleAdLines:
			p.adLines = addTracker(RuleAdLines, false)
			p.adKeywords = paramStringSlice(r.Params, "keywords", defaultAdKeywords)
		case RuleUnwrap:
			p.unwrap = addTracker(RuleUnwrap, false)
			f := paramFloat(r.Params, "factor", 0.4)
			if f < 0.2 || f > 0.8 {
				f = 0.4
			}
			p.unwrapFactor = f
		case RulePunctWidth:
			p.punctWidth = addTracker(RulePunctWidth, false)
			if sc := paramString(r.Params, "scope", "cjk-only"); sc == "all" || sc == "cjk-only" {
				p.punctScope = sc
			}
		case RuleFullwidthASCII:
			p.fullwidth = addTracker(RuleFullwidthASCII, false)
		case RuleIndent:
			mode := paramString(r.Params, "mode", "keep")
			if mode != "keep" {
				p.indent = addTracker(RuleIndent, false)
				p.indentMode = mode
			}
		case RuleTrailingSpace:
			p.trailingSpace = addTracker(RuleTrailingSpace, false)
		case RuleBlankLines:
			p.blankLines = addTracker(RuleBlankLines, false)
			mx := paramInt(r.Params, "max", 1)
			if mx < 0 {
				mx = 0
			} else if mx > 2 {
				mx = 2
			}
			p.blankMax = mx
		case "":
			id := r.ID
			if id == "" {
				id = "user:" + strconv.Itoa(userIdx)
			}
			userIdx++
			rt := addTracker(id, false)
			rt.ruleKind = r.Kind
			if r.Kind == KindDeleteBlock {
				rt.rulePattern = strings.TrimSpace(r.Start)
			} else {
				rt.rulePattern = strings.TrimSpace(r.Pattern)
			}
			cur := compiledUserRule{spec: r, tracker: rt}
			compileUserCleanRule(&cur)
			p.userRules = append(p.userRules, cur)
		}
	}
	return p
}

func compileUserCleanRule(cur *compiledUserRule) {
	switch cur.spec.Kind {
	case KindReplace:
		if cur.spec.Pattern == "" {
			return
		}
		if cur.spec.Regex {
			re, err := CompileRegex(cur.spec.Pattern, cur.spec.CaseSensitive)
			if err != nil {
				cur.failed = true
				cur.tracker.report.Err = string(extractErrCode(err))
				return
			}
			cur.patRe = re
		} else if !cur.spec.CaseSensitive {
			// 非正则且不区分大小写时预先编译一次转义正则，避免热循环逐行重复编译。
			re, err := CompileRegex(regexp2.Escape(cur.spec.Pattern), false)
			if err != nil {
				cur.failed = true
				cur.tracker.report.Err = string(extractErrCode(err))
				return
			}
			cur.patRe = re
		}
	case KindDeleteLine:
		if cur.spec.Regex {
			re, err := CompileRegex(cur.spec.Pattern, cur.spec.CaseSensitive)
			if err != nil {
				cur.failed = true
				cur.tracker.report.Err = string(extractErrCode(err))
				return
			}
			cur.patRe = re
		}
	case KindDeleteBlock:
		if cur.spec.Regex {
			if cur.spec.Start != "" {
				re, err := CompileRegex(cur.spec.Start, cur.spec.CaseSensitive)
				if err != nil {
					cur.failed = true
					cur.tracker.report.Err = string(extractErrCode(err))
					return
				}
				cur.startRe = re
			}
			if cur.spec.End != "" {
				re, err := CompileRegex(cur.spec.End, cur.spec.CaseSensitive)
				if err != nil {
					cur.failed = true
					cur.tracker.report.Err = string(extractErrCode(err))
					return
				}
				cur.endRe = re
			}
		}
	}
}

func extractErrCode(err error) libricore.Code {
	if typed, ok := errors.AsType[*libricore.Error](err); ok && typed.Code != "" {
		return typed.Code
	}
	return libricore.CodeRuleInvalidRegex
}
