package split_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"librikit/libricore"
	"librikit/libricore/libritest"
	"librikit/libricore/outline"
	"librikit/libricore/split"
	"librikit/libricore/textio"
)

func TestSplitFiveModesByteConservationAndUTF8Safety(t *testing.T) {
	text, _ := libritest.GenerateBook(libritest.BookOptions{
		Style:    libritest.StyleCNChapter,
		Chapters: 12,
		Volumes:  3,
	})
	dir := t.TempDir()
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

	var wantRaw bytes.Buffer
	var wantChapterContent bytes.Buffer
	for _, u := range units {
		isPureVol := u.Kind == libricore.NodeHeading && (u.Level == libricore.LevelPart || u.Level == libricore.LevelVolume) && u.Title.Line == u.Ranges[0].StartLine && u.Ranges[0].EndLine == u.Title.Line+1
		for _, r := range u.Ranges {
			if _, err := doc.CopyRange(context.Background(), &wantRaw, r, libricore.LineEndingLF); err != nil {
				t.Fatal(err)
			}
			if !isPureVol {
				if _, err := doc.CopyRange(context.Background(), &wantChapterContent, r, libricore.LineEndingLF); err != nil {
					t.Fatal(err)
				}
			}
		}
	}

	modes := []struct {
		name               string
		spec               libricore.SplitSpec
		expectChapterBytes bool
	}{
		{"none", libricore.SplitSpec{Mode: libricore.SplitModeNone}, false},
		{"size", libricore.SplitSpec{Mode: libricore.SplitModeSize, MaxBytes: 1200}, false},
		{"smart", libricore.SplitSpec{Mode: libricore.SplitModeSmart, MaxBytes: 2500}, false},
		{"per_chapter", libricore.SplitSpec{Mode: libricore.SplitModePerChapter, Level: libricore.LevelChapter}, true},
		{"per_volume", libricore.SplitSpec{Mode: libricore.SplitModePerChapter, Level: libricore.LevelVolume}, false},
		{"every_n", libricore.SplitSpec{Mode: libricore.SplitModeEveryN, N: 4}, false},
	}

	for _, tc := range modes {
		t.Run(tc.name, func(t *testing.T) {
			plan, err := split.Build(context.Background(), doc, units, tc.spec, split.Options{
				Encoding:   textio.CharsetUTF8,
				LineEnding: libricore.LineEndingLF,
			})
			if err != nil {
				t.Fatalf("Build(%s) err: %v", tc.name, err)
			}
			var got bytes.Buffer
			for _, seg := range plan.Segments {
				var segBuf bytes.Buffer
				for _, r := range seg.Ranges {
					if _, err := doc.CopyRange(context.Background(), &segBuf, r, libricore.LineEndingLF); err != nil {
						t.Fatal(err)
					}
				}
				if !utf8.Valid(segBuf.Bytes()) {
					t.Fatalf("%s segment %d contains invalid UTF-8", tc.name, seg.Index)
				}
				if int64(segBuf.Len()) != seg.EstimatedLen {
					t.Fatalf("%s seg %d len=%d != EstimatedLen=%d", tc.name, seg.Index, segBuf.Len(), seg.EstimatedLen)
				}
				if (tc.spec.Mode == libricore.SplitModeSize || tc.spec.Mode == libricore.SplitModeSmart) && int64(segBuf.Len()) > tc.spec.MaxBytes {
					t.Fatalf("%s seg %d len=%d > MaxBytes=%d", tc.name, seg.Index, segBuf.Len(), tc.spec.MaxBytes)
				}
				got.Write(segBuf.Bytes())
			}
			expected := wantRaw.Bytes()
			if tc.expectChapterBytes {
				expected = wantChapterContent.Bytes()
			}
			if !bytes.Equal(got.Bytes(), expected) {
				t.Fatalf("%s byte conservation failed: got=%d want=%d", tc.name, got.Len(), len(expected))
			}
		})
	}
}

func TestSplitOverlongSingleLineUTF8AndGB18030(t *testing.T) {
	dir := t.TempDir()
	line := strings.Repeat("龙", 500) // 1500 UTF-8 bytes, 1000 GB18030 bytes
	p := filepath.Join(dir, "long.txt")
	if err := os.WriteFile(p, []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	doc, err := textio.Open(context.Background(), p, textio.OpenOptions{CacheDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = doc.Close() }()

	units := []libricore.CompiledUnit{{
		NodeID: "n0001",
		Kind:   libricore.NodeFullText,
		Ranges: []libricore.Range{doc.ContentRange()},
	}}

	// UTF-8 下按 100 字节切分（100 非 3 的倍数），确保每个分片都是合法 UTF-8 且拼接无损。
	planUTF8, err := split.Build(context.Background(), doc, units, libricore.SplitSpec{
		Mode:     libricore.SplitModeSize,
		MaxBytes: 100,
	}, split.Options{Encoding: textio.CharsetUTF8, LineEnding: libricore.LineEndingLF})
	if err != nil {
		t.Fatal(err)
	}
	var rebuilt strings.Builder
	for _, seg := range planUTF8.Segments {
		if seg.EstimatedLen > 100 {
			t.Fatalf("UTF-8 seg %d exceeds 100: %d", seg.Index, seg.EstimatedLen)
		}
		txt, _, err := doc.ReadRange(seg.Ranges[0], 0)
		if err != nil || !utf8.ValidString(txt) {
			t.Fatalf("seg %d invalid utf8 err=%v", seg.Index, err)
		}
		rebuilt.WriteString(txt)
	}
	if rebuilt.String() != line {
		t.Fatalf("rebuilt length %d != %d", len(rebuilt.String()), len(line))
	}

	// GB18030 编码下按 200 字节切分（每个汉字 2 字节 -> 每片恰好 100 字 = 200 字节，共 5 片）。
	planGB, err := split.Build(context.Background(), doc, units, libricore.SplitSpec{
		Mode:     libricore.SplitModeSize,
		MaxBytes: 200,
	}, split.Options{Encoding: textio.CharsetGB18030, LineEnding: libricore.LineEndingLF})
	if err != nil {
		t.Fatal(err)
	}
	if len(planGB.Segments) != 5 {
		t.Fatalf("expected 5 GB18030 segments of 200 bytes, got %d", len(planGB.Segments))
	}
}

func TestSplitBySizeContinuouslyPacksAcrossExcludedGap(t *testing.T) {
	dir := t.TempDir()
	raw := strings.Join([]string{
		"第一章 开端",
		"第一章正文内容简短。",
		"第二章 被排除",
		"第二章应该被排除掉的内容。",
		"第三章 延续",
		"第三章正文内容简短。",
	}, "\n") + "\n"
	p := filepath.Join(dir, "gap.txt")
	if err := os.WriteFile(p, []byte(raw), 0o600); err != nil {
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
	if len(out.Nodes) != 3 {
		t.Fatalf("expected 3 chapters, got %d", len(out.Nodes))
	}
	excl := libricore.DispositionExclude
	units, err := outline.Compile(out, libricore.Dispositions{
		out.Nodes[1].ID: {Disposition: &excl},
	})
	if err != nil {
		t.Fatal(err)
	}

	// 预算远大于第 1+3 章总字节数，按体积切分应合并为 1 个文件且绝不吞回被排除的第 2 章。
	plan, err := split.Build(context.Background(), doc, units, libricore.SplitSpec{
		Mode:     libricore.SplitModeSize,
		MaxBytes: 4096,
	}, split.Options{Encoding: textio.CharsetUTF8, LineEnding: libricore.LineEndingLF})
	if err != nil {
		t.Fatalf("Build size with gap err: %v", err)
	}
	if len(plan.Segments) != 1 {
		t.Fatalf("expected 1 packed segment across excluded gap, got %d", len(plan.Segments))
	}
	seg := plan.Segments[0]
	if seg.OrdinalRange != "1-3" || seg.Chapters != 2 || len(seg.Ranges) != 2 {
		t.Fatalf("unexpected packed segment metadata: %+v", seg)
	}
	var buf bytes.Buffer
	for _, r := range seg.Ranges {
		if _, err := doc.CopyRange(context.Background(), &buf, r, libricore.LineEndingLF); err != nil {
			t.Fatal(err)
		}
	}
	if strings.Contains(buf.String(), "第二章") || !strings.Contains(buf.String(), "第一章") || !strings.Contains(buf.String(), "第三章") {
		t.Fatalf("unexpected packed content:\n%s", buf.String())
	}
}

func TestSplitMultiVolumeResetChaptersFrontMatterAndEveryN(t *testing.T) {
	dir := t.TempDir()
	body := strings.Repeat("这是一段用于多卷重置章节切分测试的正文内容。", 6)
	raw := strings.Join([]string{
		"书名：双卷重号轻小说",
		"作者：测试作家",
		"",
		"第一卷 启程",
		"",
		"第一章 初遇",
		body,
		"第二章 同行",
		body,
		"第三章 别离",
		body,
		"第二卷 风起",
		"本卷导语：全新的故事从这里开始。",
		"第一章 新的开始",
		body,
		"第2-3章 合章终战",
		body,
	}, "\n") + "\n"

	p := filepath.Join(dir, "volumes.txt")
	if err := os.WriteFile(p, []byte(raw), 0o600); err != nil {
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

	// 1. 逐章：卷首独立为 Index=0；第一卷纯容器不吐空文件但注入卷上下文；第二卷带导语保留为 IsVolumeIntro=true (IndexInVolume=0)。
	chPlan, err := split.Build(context.Background(), doc, units, libricore.SplitSpec{
		Mode:          libricore.SplitModePerChapter,
		Level:         libricore.LevelChapter,
		GroupByVolume: true,
	}, split.Options{Encoding: textio.CharsetUTF8, LineEnding: libricore.LineEndingLF})
	if err != nil {
		t.Fatalf("per_chapter build err: %v", err)
	}
	// front_matter + vol1(ch1,ch2,ch3) + vol2(intro,ch1,ch2-3) = 7 segments
	if len(chPlan.Segments) != 7 {
		t.Fatalf("expected 7 segments, got %d: %+v", len(chPlan.Segments), chPlan.Segments)
	}
	if !chPlan.Segments[0].IsFrontMatter || chPlan.Segments[0].Index != 0 {
		t.Fatalf("expected seg[0] independent front_matter with Index=0, got %+v", chPlan.Segments[0])
	}
	if chPlan.Segments[1].Index != 1 || chPlan.Segments[1].VolumeIndex != 1 || chPlan.Segments[1].VolumeTitle != "第一卷 启程" || chPlan.Segments[1].IndexInVolume != 1 {
		t.Fatalf("unexpected vol1 ch1 metadata: %+v", chPlan.Segments[1])
	}
	if !chPlan.Segments[4].IsVolumeIntro || chPlan.Segments[4].VolumeIndex != 2 || chPlan.Segments[4].IndexInVolume != 0 {
		t.Fatalf("expected vol2 intro preserved with IsVolumeIntro=true, got %+v", chPlan.Segments[4])
	}
	if chPlan.Segments[5].VolumeIndex != 2 || chPlan.Segments[5].IndexInVolume != 1 || chPlan.Segments[5].FirstShort != "第一章" {
		t.Fatalf("unexpected vol2 ch1 metadata: %+v", chPlan.Segments[5])
	}
	if chPlan.Segments[6].OrdinalRange != "2-3" || chPlan.Segments[6].FirstShort != "第2-3章" {
		t.Fatalf("expected combined chapter ordinal 2-3 & short tag 第2-3章, got %+v", chPlan.Segments[6])
	}

	// 2. 每 2 章 + 按卷分组：卷首独立不挤歪 1..2 配额，且卷边界强制切分不跨卷混合。
	enPlan, err := split.Build(context.Background(), doc, units, libricore.SplitSpec{
		Mode:          libricore.SplitModeEveryN,
		N:             2,
		GroupByVolume: true,
	}, split.Options{Encoding: textio.CharsetUTF8, LineEnding: libricore.LineEndingLF})
	if err != nil {
		t.Fatalf("every_n build err: %v", err)
	}
	// front_matter + vol1(ch1-ch2, ch3) + vol2(intro+ch1-ch2-3) = 4 segments
	if len(enPlan.Segments) != 4 {
		t.Fatalf("expected 4 every_n segments, got %d: %+v", len(enPlan.Segments), enPlan.Segments)
	}
	if !enPlan.Segments[0].IsFrontMatter || enPlan.Segments[0].Index != 0 {
		t.Fatalf("expected leading front_matter seg, got %+v", enPlan.Segments[0])
	}
	if enPlan.Segments[1].FirstShort != "第一章" || enPlan.Segments[1].LastShort != "第二章" || enPlan.Segments[1].VolumeIndex != 1 {
		t.Fatalf("expected vol1 chunk1 第一章~第二章, got %+v", enPlan.Segments[1])
	}
	if enPlan.Segments[2].FirstShort != "第三章" || enPlan.Segments[2].LastShort != "第三章" || enPlan.Segments[2].VolumeIndex != 1 {
		t.Fatalf("expected vol1 chunk2 第三章, got %+v", enPlan.Segments[2])
	}
	if enPlan.Segments[3].VolumeIndex != 2 || enPlan.Segments[3].OrdinalRange != "1-3" {
		t.Fatalf("expected vol2 chunk covering 1-3, got %+v", enPlan.Segments[3])
	}
}

func TestSplitNonUTF8ByteAccuracyAcrossModes(t *testing.T) {
	text, _ := libritest.GenerateBook(libritest.BookOptions{
		Style:    libritest.StyleCNChapter,
		Chapters: 18,
		Volumes:  2,
	})
	dir := t.TempDir()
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

	combos := []struct {
		name       string
		encoding   string
		lineEnding string
		spec       libricore.SplitSpec
	}{
		{"gb18030_per_chapter_lf", textio.CharsetGB18030, libricore.LineEndingLF, libricore.SplitSpec{Mode: libricore.SplitModePerChapter, Level: libricore.LevelChapter}},
		{"gb18030_size_crlf", textio.CharsetGB18030, libricore.LineEndingCRLF, libricore.SplitSpec{Mode: libricore.SplitModeSize, MaxBytes: 1500}},
		{"gb18030_smart_lf", textio.CharsetGB18030, libricore.LineEndingLF, libricore.SplitSpec{Mode: libricore.SplitModeSmart, MaxBytes: 3000}},
		{"utf16le_per_chapter_crlf", textio.CharsetUTF16LE, libricore.LineEndingCRLF, libricore.SplitSpec{Mode: libricore.SplitModePerChapter, Level: libricore.LevelChapter}},
		{"utf16le_size_lf", textio.CharsetUTF16LE, libricore.LineEndingLF, libricore.SplitSpec{Mode: libricore.SplitModeSize, MaxBytes: 1600}},
	}

	for _, tc := range combos {
		t.Run(tc.name, func(t *testing.T) {
			plan, err := split.Build(context.Background(), doc, units, tc.spec, split.Options{
				Encoding:   tc.encoding,
				LineEnding: tc.lineEnding,
			})
			if err != nil {
				t.Fatalf("Build(%s): %v", tc.name, err)
			}
			enc, bom, _, err := textio.OutputEncoderFor(tc.encoding)
			if err != nil {
				t.Fatal(err)
			}
			for _, seg := range plan.Segments {
				var utf8Buf bytes.Buffer
				for _, r := range seg.Ranges {
					if _, err := doc.CopyRange(context.Background(), &utf8Buf, r, tc.lineEnding); err != nil {
						t.Fatal(err)
					}
				}
				encoded, err := enc.NewEncoder().Bytes(utf8Buf.Bytes())
				if err != nil {
					t.Fatal(err)
				}
				wantLen := int64(len(bom) + len(encoded))
				if seg.EstimatedLen != wantLen {
					t.Fatalf("%s seg %d EstimatedLen=%d != actual encoded=%d", tc.name, seg.Index, seg.EstimatedLen, wantLen)
				}
				if (tc.spec.Mode == libricore.SplitModeSize || tc.spec.Mode == libricore.SplitModeSmart) && wantLen > tc.spec.MaxBytes {
					t.Fatalf("%s seg %d actual len=%d > MaxBytes=%d", tc.name, seg.Index, wantLen, tc.spec.MaxBytes)
				}
			}
		})
	}
}

func TestSplitOverlongSingleLineUTF16LECRLF(t *testing.T) {
	dir := t.TempDir()
	// 100 个汉字 + 换行，UTF-16LE 下每字 2 字节、CRLF 4 字节、BOM 2 字节。
	line := strings.Repeat("星", 100) + "\n"
	p := filepath.Join(dir, "long_utf16.txt")
	if err := os.WriteFile(p, []byte(line), 0o600); err != nil {
		t.Fatal(err)
	}
	doc, err := textio.Open(context.Background(), p, textio.OpenOptions{CacheDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = doc.Close() }()

	units := []libricore.CompiledUnit{{
		NodeID: "n0001",
		Kind:   libricore.NodeFullText,
		Ranges: []libricore.Range{doc.ContentRange()},
	}}

	// MaxBytes=102 => BOM(2) + budget(100) => 前 50 字(100B) + 后 50 字(100B) 刚好不含 CRLF(4B)，
	// 再单独产出一个含 CRLF(4B)+BOM(2B)=6B 的尾片；验证实际编码字节长度逐片精确一致。
	plan, err := split.Build(context.Background(), doc, units, libricore.SplitSpec{
		Mode:     libricore.SplitModeSize,
		MaxBytes: 102,
	}, split.Options{Encoding: textio.CharsetUTF16LE, LineEnding: libricore.LineEndingCRLF})
	if err != nil {
		t.Fatal(err)
	}
	enc, bom, _, err := textio.OutputEncoderFor(textio.CharsetUTF16LE)
	if err != nil {
		t.Fatal(err)
	}
	for _, seg := range plan.Segments {
		var utf8Buf bytes.Buffer
		for _, r := range seg.Ranges {
			if _, err := doc.CopyRange(context.Background(), &utf8Buf, r, libricore.LineEndingCRLF); err != nil {
				t.Fatal(err)
			}
		}
		encoded, err := enc.NewEncoder().Bytes(utf8Buf.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		wantLen := int64(len(bom) + len(encoded))
		if seg.EstimatedLen != wantLen {
			t.Fatalf("seg %d EstimatedLen=%d != actual UTF-16LE CRLF len=%d", seg.Index, seg.EstimatedLen, wantLen)
		}
		if wantLen > 102 {
			t.Fatalf("seg %d len=%d > 102", seg.Index, wantLen)
		}
	}
}

func BenchmarkSplitPerChapterGB18030(b *testing.B) {
	text, _ := libritest.GenerateBook(libritest.BookOptions{
		Style:    libritest.StyleCNChapter,
		Chapters: 500,
	})
	dir := b.TempDir()
	p := filepath.Join(dir, "bench.txt")
	if err := os.WriteFile(p, []byte(text), 0o600); err != nil {
		b.Fatal(err)
	}
	doc, err := textio.Open(context.Background(), p, textio.OpenOptions{CacheDir: dir})
	if err != nil {
		b.Fatal(err)
	}
	defer func() { _ = doc.Close() }()

	out, err := outline.Recognize(context.Background(), doc, libricore.RecognitionSpec{Mode: libricore.RecognitionModeAuto}, outline.RecognizeOptions{})
	if err != nil {
		b.Fatal(err)
	}
	units, err := outline.Compile(out, nil)
	if err != nil {
		b.Fatal(err)
	}
	spec := libricore.SplitSpec{Mode: libricore.SplitModePerChapter, Level: libricore.LevelChapter}
	opts := split.Options{Encoding: textio.CharsetGB18030, LineEnding: libricore.LineEndingLF}

	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if _, err := split.Build(context.Background(), doc, units, spec, opts); err != nil {
			b.Fatal(err)
		}
	}
}
