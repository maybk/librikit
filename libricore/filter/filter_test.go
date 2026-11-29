package filter_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"librikit/libricore"
	"librikit/libricore/filter"
	"librikit/libricore/outline"
	"librikit/libricore/textio"
)

func TestFilterEvaluateOperatorsScopesAndWholeWord(t *testing.T) {
	dir := t.TempDir()
	text := "第一章 星际航行\n　　Alpha   team landed safely on Mars.\n" +
		"第二章 深空信号\n　　Alphabet soup and beta signals detected.\n" +
		"第三章 尾声\n　　普通中文正文，没有英文关键词。\n"
	p := filepath.Join(dir, "book.txt")
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	doc, err := textio.Open(context.Background(), p, textio.OpenOptions{CacheDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = doc.Close() }()

	out, err := outline.Recognize(context.Background(), doc, libricore.RecognitionSpec{Mode: libricore.RecognitionModeAuto}, outline.RecognizeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	units, err := outline.Compile(out, nil)
	if err != nil {
		t.Fatal(err)
	}

	// 1. 整词 + 空白归一化：匹配 "alpha team"，排除 "Alphabet"。
	got, err := filter.Evaluate(context.Background(), doc, units, &libricore.FilterSpec{
		Operator: libricore.FilterOperatorAND,
		Conditions: []libricore.FilterCondition{
			{Match: libricore.FilterMatchContains, Scope: libricore.FilterScopeBody, Keyword: "alpha", WholeWord: true},
			{Match: libricore.FilterMatchContains, Scope: libricore.FilterScopeBody, Keyword: "alpha team"},
		},
	})
	if err != nil || len(got) != 1 || got[0].Title.Display != "第一章 星际航行" {
		t.Fatalf("unexpected AND wholeword result: got=%d err=%v", len(got), err)
	}

	// 2. OR + 正则 + not_contains 组合。
	got2, err := filter.Evaluate(context.Background(), doc, units, &libricore.FilterSpec{
		Operator: libricore.FilterOperatorOR,
		Conditions: []libricore.FilterCondition{
			{Match: libricore.FilterMatchContains, Scope: libricore.FilterScopeTitle, Keyword: "深空|尾声", Regex: true},
		},
	})
	if err != nil || len(got2) != 2 {
		t.Fatalf("expected 2 chapters for regex title filter, got %d err=%v", len(got2), err)
	}

	// 3. 无命中 -> plan.filter_empty。
	_, err = filter.Evaluate(context.Background(), doc, units, &libricore.FilterSpec{
		Operator: libricore.FilterOperatorAND,
		Conditions: []libricore.FilterCondition{
			{Match: libricore.FilterMatchContains, Scope: libricore.FilterScopeAll, Keyword: "不存在的关键词"},
		},
	})
	if !errors.Is(err, &libricore.Error{Code: libricore.CodePlanFilterEmpty}) {
		t.Fatalf("expected plan.filter_empty, got %v", err)
	}
}
