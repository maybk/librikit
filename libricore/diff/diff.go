// Package diff 提供面向长篇中文文本的纯 Go 确定性行级 Myers 差异计算、行内字符级高亮与单块撤回能力。
package diff

import (
	"errors"
	"strings"
)

// Op 表示单行或行内字符片段的变更类型。
type Op string

const (
	OpEqual  Op = "equal"
	OpDelete Op = "delete"
	OpInsert Op = "insert"
)

const (
	defaultContextLines    = 3
	defaultMaxEditDistance = 1500
)

// ErrInvalidHunkIndex 表示撤回目标块索引超出当前差异范围。
var ErrInvalidHunkIndex = errors.New("diff hunk index out of range")

// Options 控制差异计算的上下文行数与最大编辑距离护栏。
type Options struct {
	ContextLines    int
	MaxEditDistance int
}

// InlineSpan 表示变更行内精确到字符（rune）级的高亮区间。
type InlineSpan struct {
	Op   Op     `json:"op"`
	Text string `json:"text"`
}

// Line 表示单个差异行（OldLine / NewLine 为 0-based，不存在侧为 -1）。
type Line struct {
	Op      Op           `json:"op"`
	OldLine int          `json:"oldLine"`
	NewLine int          `json:"newLine"`
	Text    string       `json:"text"`
	Spans   []InlineSpan `json:"spans,omitempty"`
}

// Hunk 表示带有上下文的连续变更块（行号与行数为 0-based 半开区间）。
type Hunk struct {
	Index    int    `json:"index"`
	OldStart int    `json:"oldStart"`
	OldLines int    `json:"oldLines"`
	NewStart int    `json:"newStart"`
	NewLines int    `json:"newLines"`
	Lines    []Line `json:"lines"`
}

// Result 汇总两段文本的结构化差异结果。
type Result struct {
	Changed      bool   `json:"changed"`
	AddedLines   int    `json:"addedLines"`
	DeletedLines int    `json:"deletedLines"`
	Truncated    bool   `json:"truncated,omitempty"`
	Hunks        []Hunk `json:"hunks"`
}

// Compare 计算 oldText 到 newText 的行级与行内字符级差异。
func Compare(oldText, newText string, opts Options) Result {
	normOld := normalizeLF(oldText)
	normNew := normalizeLF(newText)
	if normOld == normNew {
		return Result{Hunks: []Hunk{}}
	}

	ctxLines := opts.ContextLines
	if ctxLines < 0 {
		ctxLines = 0
	} else if ctxLines == 0 && opts.MaxEditDistance == 0 {
		ctxLines = defaultContextLines
	}
	maxD := opts.MaxEditDistance
	if maxD <= 0 {
		maxD = defaultMaxEditDistance
	}

	oldLines := splitLines(normOld)
	newLines := splitLines(normNew)
	edits, truncated := diffLineSlices(oldLines, newLines, maxD)
	hunks, added, deleted := groupEditsToHunks(edits, ctxLines)
	if !truncated {
		for i := range hunks {
			annotateHunkInlineSpans(&hunks[i])
		}
	}

	return Result{
		Changed:      len(hunks) > 0,
		AddedLines:   added,
		DeletedLines: deleted,
		Truncated:    truncated,
		Hunks:        hunks,
	}
}

// RevertHunk 将 newText 中指定 Hunk 精确还原回 oldText 对应区间，返回规范化 LF 文本。
func RevertHunk(oldText, newText string, hunkIndex int, opts Options) (string, error) {
	normOld := normalizeLF(oldText)
	normNew := normalizeLF(newText)
	res := Compare(normOld, normNew, opts)
	if hunkIndex < 0 || hunkIndex >= len(res.Hunks) {
		return "", ErrInvalidHunkIndex
	}

	h := res.Hunks[hunkIndex]
	oldLines := splitLines(normOld)
	newLines := splitLines(normNew)
	if h.OldStart < 0 || h.OldStart+h.OldLines > len(oldLines) || h.NewStart < 0 || h.NewStart+h.NewLines > len(newLines) {
		return "", ErrInvalidHunkIndex
	}

	out := make([]string, 0, len(newLines)-h.NewLines+h.OldLines)
	out = append(out, newLines[:h.NewStart]...)
	out = append(out, oldLines[h.OldStart:h.OldStart+h.OldLines]...)
	out = append(out, newLines[h.NewStart+h.NewLines:]...)
	return strings.Join(out, "\n"), nil
}

type indexedEdit struct {
	op      Op
	oldLine int
	newLine int
	text    string
}

func diffLineSlices(oldLines, newLines []string, maxD int) ([]indexedEdit, bool) {
	prefix := 0
	for prefix < len(oldLines) && prefix < len(newLines) && oldLines[prefix] == newLines[prefix] {
		prefix++
	}
	suffix := 0
	for suffix < len(oldLines)-prefix && suffix < len(newLines)-prefix &&
		oldLines[len(oldLines)-1-suffix] == newLines[len(newLines)-1-suffix] {
		suffix++
	}

	a := oldLines[prefix : len(oldLines)-suffix]
	b := newLines[prefix : len(newLines)-suffix]

	middleOps, truncated := myers(a, b, maxD)
	if truncated {
		// 超出最大编辑距离预算，安全退化为整块替换。
		middleOps = make([]Op, 0, len(a)+len(b))
		for range a {
			middleOps = append(middleOps, OpDelete)
		}
		for range b {
			middleOps = append(middleOps, OpInsert)
		}
	}
	edits := make([]indexedEdit, 0, prefix+len(middleOps)+suffix)
	for i := range prefix {
		edits = append(edits, indexedEdit{op: OpEqual, oldLine: i, newLine: i, text: oldLines[i]})
	}

	oi, ni := prefix, prefix
	for _, op := range middleOps {
		switch op {
		case OpEqual:
			edits = append(edits, indexedEdit{op: OpEqual, oldLine: oi, newLine: ni, text: oldLines[oi]})
			oi++
			ni++
		case OpDelete:
			edits = append(edits, indexedEdit{op: OpDelete, oldLine: oi, newLine: -1, text: oldLines[oi]})
			oi++
		case OpInsert:
			edits = append(edits, indexedEdit{op: OpInsert, oldLine: -1, newLine: ni, text: newLines[ni]})
			ni++
		}
	}

	for i := range suffix {
		oIdx := len(oldLines) - suffix + i
		nIdx := len(newLines) - suffix + i
		edits = append(edits, indexedEdit{op: OpEqual, oldLine: oIdx, newLine: nIdx, text: oldLines[oIdx]})
	}
	return edits, truncated
}

func myers[T comparable](a, b []T, maxD int) ([]Op, bool) {
	n, m := len(a), len(b)
	if n == 0 && m == 0 {
		return nil, false
	}
	if n == 0 {
		ops := make([]Op, m)
		for i := range ops {
			ops[i] = OpInsert
		}
		return ops, false
	}
	if m == 0 {
		ops := make([]Op, n)
		for i := range ops {
			ops[i] = OpDelete
		}
		return ops, false
	}

	limit := min(n+m, maxD)
	offset := limit
	v := make([]int, 2*limit+1)
	trace := make([][]int, 0, min(limit+1, 64))

	foundD := -1
	for d := 0; d <= limit; d++ {
		snap := make([]int, 2*d+1)
		copy(snap, v[offset-d:offset+d+1])
		trace = append(trace, snap)

		for k := -d; k <= d; k += 2 {
			var x int
			if k == -d || (k != d && v[offset+k-1] < v[offset+k+1]) {
				x = v[offset+k+1]
			} else {
				x = v[offset+k-1] + 1
			}
			y := x - k
			for x < n && y < m && a[x] == b[y] {
				x++
				y++
			}
			v[offset+k] = x
			if x >= n && y >= m {
				foundD = d
				break
			}
		}
		if foundD >= 0 {
			break
		}
	}

	if foundD < 0 {
		return nil, true
	}

	ops := make([]Op, 0, n+m)
	x, y := n, m
	for d := foundD; d > 0; d-- {
		prev := trace[d]
		k := x - y
		var prevK int
		if k == -d || (k != d && prev[d+k-1] < prev[d+k+1]) {
			prevK = k + 1
		} else {
			prevK = k - 1
		}
		prevX := prev[d+prevK]
		prevY := prevX - prevK

		for x > prevX && y > prevY {
			ops = append(ops, OpEqual)
			x--
			y--
		}
		if x == prevX {
			ops = append(ops, OpInsert)
		} else {
			ops = append(ops, OpDelete)
		}
		x, y = prevX, prevY
	}
	for x > 0 && y > 0 {
		ops = append(ops, OpEqual)
		x--
		y--
	}
	for i, j := 0, len(ops)-1; i < j; i, j = i+1, j-1 {
		ops[i], ops[j] = ops[j], ops[i]
	}
	return ops, false
}

func groupEditsToHunks(edits []indexedEdit, ctxLines int) ([]Hunk, int, int) {
	if len(edits) == 0 {
		return []Hunk{}, 0, 0
	}

	// 记录每条 edit 发生前的 (oldPos, newPos)，用于精确计算纯插入/纯删除块的起始行号。
	oldPosBefore := make([]int, len(edits))
	newPosBefore := make([]int, len(edits))
	oPos, nPos := 0, 0
	for i, e := range edits {
		oldPosBefore[i] = oPos
		newPosBefore[i] = nPos
		if e.op != OpInsert {
			oPos++
		}
		if e.op != OpDelete {
			nPos++
		}
	}

	type span struct{ start, end int }
	var ranges []span
	for i, e := range edits {
		if e.op == OpEqual {
			continue
		}
		lo := max(0, i-ctxLines)
		hi := min(len(edits), i+ctxLines+1)
		if len(ranges) > 0 && lo <= ranges[len(ranges)-1].end {
			ranges[len(ranges)-1].end = max(ranges[len(ranges)-1].end, hi)
		} else {
			ranges = append(ranges, span{start: lo, end: hi})
		}
	}
	if len(ranges) == 0 {
		return []Hunk{}, 0, 0
	}

	hunks := make([]Hunk, 0, len(ranges))
	addedTotal, deletedTotal := 0, 0
	for idx, r := range ranges {
		lines := make([]Line, 0, r.end-r.start)
		oldCount, newCount := 0, 0
		for i := r.start; i < r.end; i++ {
			e := edits[i]
			lines = append(lines, Line{
				Op:      e.op,
				OldLine: e.oldLine,
				NewLine: e.newLine,
				Text:    e.text,
			})
			switch e.op {
			case OpEqual:
				oldCount++
				newCount++
			case OpDelete:
				oldCount++
				deletedTotal++
			case OpInsert:
				newCount++
				addedTotal++
			}
		}
		hunks = append(hunks, Hunk{
			Index:    idx,
			OldStart: oldPosBefore[r.start],
			OldLines: oldCount,
			NewStart: newPosBefore[r.start],
			NewLines: newCount,
			Lines:    lines,
		})
	}
	return hunks, addedTotal, deletedTotal
}

func normalizeLF(s string) string {
	if !strings.ContainsRune(s, '\r') {
		return s
	}
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, "\n")
}
