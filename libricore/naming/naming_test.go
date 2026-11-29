package naming

import (
	"strings"
	"testing"
	"unicode/utf8"

	"librikit/libricore"
)

func TestRenderSafetyAndBatchDeduplication(t *testing.T) {
	if sample, err := ValidateTemplate("{index:4}_{title}"); err != nil || sample != "0001_第一章 启程.txt" {
		t.Fatalf("ValidateTemplate unexpected: sample=%q err=%v", sample, err)
	}
	if _, err := ValidateTemplate("{unknown}"); err == nil {
		t.Fatal("expected unknown placeholder to fail")
	}

	// Windows 保留名（含上标）与非法路径字符防护。
	for _, reserved := range []string{"CON", "nul", "COM1", "LPT²", "a/b\\c:d*e?f\"g<h>i|j"} {
		got, err := Render("{title}", Variables{Title: reserved, Ext: ".md"})
		if err != nil {
			t.Fatalf("Render(%q) err: %v", reserved, err)
		}
		if strings.ContainsAny(got, unsafeFileNameRunes) || !utf8.ValidString(got) || len(got) > maxFileNameBytes {
			t.Fatalf("unsafe filename %q for %q", got, reserved)
		}
		stem := strings.TrimSuffix(got, ".md")
		if isWindowsReservedName(stem) {
			t.Fatalf("reserved name leaked: %q", got)
		}
	}

	// 批内大小写不敏感去重。
	batch, err := RenderBatch("{title}", []Variables{
		{Index: 1, Title: "Chapter", Ext: ".txt"},
		{Index: 2, Title: "chapter", Ext: ".txt"},
		{Index: 3, Title: "CHAPTER", Ext: ".txt"},
	})
	if err != nil {
		t.Fatalf("RenderBatch err: %v", err)
	}
	if batch[0] != "Chapter.txt" || batch[1] != "chapter (2).txt" || batch[2] != "CHAPTER (3).txt" {
		t.Fatalf("unexpected dedup batch: %+v", batch)
	}
}

func TestAdaptivePaddingConnectorCollapsingAndVolumeSubdirs(t *testing.T) {
	// 1. 自适应补零：120 章保底 3 位；2500 章自动扩为 4 位；卷首 000 / 0000 稳居最前。
	got3, err := Render("{index}_{title}", Variables{Index: 1, Total: 120, Title: "第一章 启程", Ext: ".txt"})
	if err != nil || got3 != "001_第一章 启程.txt" {
		t.Fatalf("adaptive 3-digit = %q err=%v", got3, err)
	}
	got4, err := Render("{index}_{title}", Variables{Index: 1, Total: 2500, Title: "第一章 启程", Ext: ".txt"})
	if err != nil || got4 != "0001_第一章 启程.txt" {
		t.Fatalf("adaptive 4-digit = %q err=%v", got4, err)
	}
	gotFM, err := Render("{index}_{title}", Variables{Index: 0, Total: 2500, Title: "前言", Ext: ".txt"})
	if err != nil || gotFM != "0000_前言.txt" {
		t.Fatalf("adaptive front_matter = %q err=%v", gotFM, err)
	}

	// 2. 空占位符自动折叠多余连接符：无卷时不出现 "001__第一章.txt"，无范围时不出现 "书名_001_.txt"。
	collapsed1, err := Render("{index}_{volume}_{title}", Variables{Index: 1, Total: 20, Title: "第一章 启程", Ext: ".txt"})
	if err != nil || collapsed1 != "001_第一章 启程.txt" {
		t.Fatalf("empty volume collapse failed: %q err=%v", collapsed1, err)
	}
	collapsed2, err := Render("{name}_{index}_{range}", Variables{Name: "测试书", Index: 1, Total: 5, Ext: ".txt"})
	if err != nil || collapsed2 != "测试书_001.txt" {
		t.Fatalf("empty range collapse failed: %q err=%v", collapsed2, err)
	}

	// 3. {title_range} 渲染为 "001_第一章~第五十章.txt"；卷目录与目录级独立去重。
	rangeFile, err := Render("{index}_{title_range}", Variables{Index: 1, Total: 10, TitleRange: "第一章~第五十章", Ext: ".txt"})
	if err != nil || rangeFile != "001_第一章~第五十章.txt" {
		t.Fatalf("title_range = %q err=%v", rangeFile, err)
	}

	paths, err := RenderBatchPaths([]BatchItem{
		{
			Template: "{volume_chapter}_{title}",
			Subdir:   RenderVolumeDir(1, 2, "第一卷 启程"),
			Vars:     Variables{VolumeIndex: 1, VolumeTotal: 2, VolumeChapter: 1, VolumeCount: 20, Title: "第一章 初遇", Ext: ".txt"},
		},
		{
			Template: "{volume_chapter}_{title}",
			Subdir:   RenderVolumeDir(2, 2, "第二卷 风起"),
			Vars:     Variables{VolumeIndex: 2, VolumeTotal: 2, VolumeChapter: 1, VolumeCount: 18, Title: "第一章 初遇", Ext: ".txt"},
		},
	})
	if err != nil {
		t.Fatalf("RenderBatchPaths err: %v", err)
	}
	if paths[0].RelPath != "01_第一卷 启程/001_第一章 初遇.txt" || paths[1].RelPath != "02_第二卷 风起/001_第一章 初遇.txt" {
		t.Fatalf("unexpected volume subdir paths: %+v", paths)
	}

	// 4. 默认模板全场景统一干净：不切分 {name}、按体积 {name}_{index}、逐章/每1章 {index}_{title}、每N章/智能 {index}_{title_range}。
	if got := DefaultTemplateFor(libricore.SplitModeNone, 0); got != "{name}" {
		t.Fatalf("default none = %q", got)
	}
	if got := DefaultTemplateFor(libricore.SplitModeSize, 0); got != "{name}_{index}" {
		t.Fatalf("default size = %q", got)
	}
	if got := DefaultTemplateFor(libricore.SplitModePerChapter, 0); got != "{index}_{title}" {
		t.Fatalf("default per_chapter = %q", got)
	}
	if got := DefaultTemplateFor(libricore.SplitModeEveryN, 1); got != "{index}_{title}" {
		t.Fatalf("default every_n(1) = %q", got)
	}
	if got := DefaultTemplateFor(libricore.SplitModeEveryN, 50); got != "{index}_{title_range}" {
		t.Fatalf("default every_n(50) = %q", got)
	}
	if got := DefaultTemplateFor(libricore.SplitModeSmart, 0); got != "{index}_{title_range}" {
		t.Fatalf("default smart = %q", got)
	}
}

func FuzzRenderSafeName(f *testing.F) {
	f.Add("第一章 / 归途?*", ".md")
	f.Add("CON.txt", ".txt")
	f.Add(strings.Repeat("汉", 120), ".txt")
	f.Add("   ...___   ", ".md")

	f.Fuzz(func(t *testing.T, title, ext string) {
		if ext != ".txt" && ext != ".md" {
			ext = ".txt"
		}
		got, err := Render("{index:3}_{title}", Variables{Index: 1, Total: 10, Title: title, Ext: ext})
		if err != nil {
			t.Fatalf("Render failed: %v", err)
		}
		if got == "" || len(got) > maxFileNameBytes || !utf8.ValidString(got) {
			t.Fatalf("invalid rendered filename: %q (len=%d)", got, len(got))
		}
		if strings.ContainsAny(got, unsafeFileNameRunes) {
			t.Fatalf("unsafe rune in filename: %q", got)
		}
	})
}
