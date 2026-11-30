package diff

const (
	maxInlinePairLines = 8
	maxInlineLineRunes = 2048
	maxInlineRuneEditD = 256
)

// annotateHunkInlineSpans 为 Hunk 中等长相邻的 Delete / Insert 行补充字符级高亮区间，
// 让中文长段落中仅修改少数文字时具备清晰的局部定位感。
func annotateHunkInlineSpans(hunk *Hunk) {
	lines := hunk.Lines
	i := 0
	for i < len(lines) {
		if lines[i].Op != OpDelete {
			i++
			continue
		}
		delStart := i
		for i < len(lines) && lines[i].Op == OpDelete {
			i++
		}
		delEnd := i
		insStart := i
		for i < len(lines) && lines[i].Op == OpInsert {
			i++
		}
		insEnd := i

		delCount := delEnd - delStart
		insCount := insEnd - insStart
		if delCount == 0 || delCount != insCount || delCount > maxInlinePairLines {
			continue
		}
		for k := range delCount {
			oldSpans, newSpans := computeInlineRuneSpans(lines[delStart+k].Text, lines[insStart+k].Text)
			lines[delStart+k].Spans = oldSpans
			lines[insStart+k].Spans = newSpans
		}
	}
}

func computeInlineRuneSpans(oldStr, newStr string) ([]InlineSpan, []InlineSpan) {
	if oldStr == "" || newStr == "" || oldStr == newStr {
		return nil, nil
	}
	a := []rune(oldStr)
	b := []rune(newStr)
	if len(a) > maxInlineLineRunes || len(b) > maxInlineLineRunes {
		return nil, nil
	}

	prefix := 0
	for prefix < len(a) && prefix < len(b) && a[prefix] == b[prefix] {
		prefix++
	}
	suffix := 0
	for suffix < len(a)-prefix && suffix < len(b)-prefix && a[len(a)-1-suffix] == b[len(b)-1-suffix] {
		suffix++
	}

	midA := a[prefix : len(a)-suffix]
	midB := b[prefix : len(b)-suffix]
	ops, truncated := myers(midA, midB, maxInlineRuneEditD)
	if truncated {
		return nil, nil
	}

	equalRunes := prefix + suffix
	for _, op := range ops {
		if op == OpEqual {
			equalRunes++
		}
	}
	// 相同字符占比过低（整句重写）时跳过行内切分，避免渲染过多碎片高亮。
	if equalRunes*4 < max(len(a), len(b)) {
		return nil, nil
	}

	var oldSpans, newSpans []InlineSpan
	if prefix > 0 {
		pText := string(a[:prefix])
		oldSpans = appendSpan(oldSpans, OpEqual, pText)
		newSpans = appendSpan(newSpans, OpEqual, pText)
	}

	ai, bi := 0, 0
	for _, op := range ops {
		switch op {
		case OpEqual:
			ch := string(midA[ai])
			oldSpans = appendSpan(oldSpans, OpEqual, ch)
			newSpans = appendSpan(newSpans, OpEqual, ch)
			ai++
			bi++
		case OpDelete:
			oldSpans = appendSpan(oldSpans, OpDelete, string(midA[ai]))
			ai++
		case OpInsert:
			newSpans = appendSpan(newSpans, OpInsert, string(midB[bi]))
			bi++
		}
	}

	if suffix > 0 {
		sText := string(a[len(a)-suffix:])
		oldSpans = appendSpan(oldSpans, OpEqual, sText)
		newSpans = appendSpan(newSpans, OpEqual, sText)
	}
	return oldSpans, newSpans
}

func appendSpan(spans []InlineSpan, op Op, text string) []InlineSpan {
	if text == "" {
		return spans
	}
	if n := len(spans); n > 0 && spans[n-1].Op == op {
		spans[n-1].Text += text
		return spans
	}
	return append(spans, InlineSpan{Op: op, Text: text})
}
