package libritest

import (
	"bytes"
	"runtime"
	"runtime/pprof"
	"strings"
	"testing"
	"time"

	"librikit/libricore"
	"librikit/libricore/textio"
)

// F1Result 汇总黄金标题匹配的精确率、召回率与 F1 值。
type F1Result struct {
	TP        int
	FP        int
	FN        int
	Precision float64
	Recall    float64
	F1        float64
}

// ComputeHeadingF1 按规范化标题文本序列比对识别结果与预期标题，返回 Precision / Recall / F1。
func ComputeHeadingF1(gotNodes []libricore.Node, want []ExpectedHeading) F1Result {
	wantCounts := make(map[string]int, len(want))
	for _, w := range want {
		wantCounts[normalizeCompareTitle(w.Title)]++
	}

	gotCount := 0
	tp := 0
	for _, n := range gotNodes {
		if n.Kind != libricore.NodeHeading && n.Kind != libricore.NodeSpecial {
			continue
		}
		gotCount++
		key := normalizeCompareTitle(n.Title.Display)
		if wantCounts[key] > 0 {
			wantCounts[key]--
			tp++
		}
	}
	fp := gotCount - tp
	fn := len(want) - tp

	var prec, rec, f1 float64
	if gotCount > 0 {
		prec = float64(tp) / float64(gotCount)
	} else if len(want) == 0 {
		prec = 1
	}
	if len(want) > 0 {
		rec = float64(tp) / float64(len(want))
	} else if gotCount == 0 {
		rec = 1
	}
	if prec+rec > 0 {
		f1 = 2 * prec * rec / (prec + rec)
	}
	return F1Result{TP: tp, FP: fp, FN: fn, Precision: prec, Recall: rec, F1: f1}
}

func normalizeCompareTitle(s string) string {
	s = strings.TrimSpace(s)
	s = strings.Trim(s, "【】[]《》=*~")
	s = strings.TrimSpace(s)
	return strings.Join(strings.Fields(s), " ")
}

// AssertOutlineInvariants 断言目录树满足所有核心结构与字节覆盖不变量。
func AssertOutlineInvariants(t *testing.T, doc *textio.Document, o libricore.Outline) {
	t.Helper()
	if err := o.Validate(); err != nil {
		t.Fatalf("Outline.Validate failed: %v", err)
	}
	wantContent := doc.ContentRange()
	if o.Content != wantContent {
		t.Fatalf("Outline.Content = %+v, want %+v", o.Content, wantContent)
	}
	var sumBytes int64
	for _, n := range o.Nodes {
		sumBytes += n.Range.Bytes()
	}
	if sumBytes != wantContent.Bytes() {
		t.Fatalf("node bytes sum %d != content bytes %d", sumBytes, wantContent.Bytes())
	}
}

// AssertNoGoroutineLeak 使用 Go 1.27 原生 goroutineleak 剖析断言当前测试不存在永久泄漏的孤儿 goroutine。
func AssertNoGoroutineLeak(t *testing.T) {
	t.Helper()
	p := pprof.Lookup("goroutineleak")
	if p == nil {
		t.Fatalf("goroutineleak profile unavailable in runtime/pprof")
	}
	// 触发 GC 使可达性分析捕获已阻塞且不可达的 goroutine；debug=1 仅输出泄漏记录（debug>=2 会含非泄漏栈）。
	runtime.GC()
	time.Sleep(15 * time.Millisecond)

	var buf bytes.Buffer
	if err := p.WriteTo(&buf, 1); err != nil {
		t.Fatalf("write goroutineleak profile: %v", err)
	}
	report := strings.TrimSpace(buf.String())
	if report != "" && !strings.HasPrefix(report, "goroutineleak profile: total 0") {
		t.Fatalf("detected leaked goroutines:\n%s", report)
	}
}
