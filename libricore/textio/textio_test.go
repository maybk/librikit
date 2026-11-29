package textio

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
	"golang.org/x/text/encoding/unicode"
	"golang.org/x/text/encoding/unicode/utf32"

	"librikit/libricore"
)

func writeTempBytes(t *testing.T, dir, name string, data []byte) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, data, 0o600); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
	return p
}

func TestOpenUTF8InPlaceZeroCopyAndLineEndings(t *testing.T) {
	dir := t.TempDir()
	cacheDir := filepath.Join(dir, "cache")

	// UTF-8 + BOM + 混合 CRLF / LF / 单独 CR。
	content := "\xEF\xBB\xBF\r\n第一章 启程\r\n  正文第一行。\n正文第二行。\r第三行"
	p := writeTempBytes(t, dir, "book.txt", []byte(content))

	doc, err := Open(context.Background(), p, OpenOptions{CacheDir: cacheDir})
	if err != nil {
		t.Fatalf("Open UTF-8 BOM failed: %v", err)
	}
	defer func() { _ = doc.Close() }()

	if doc.IsTempBacked() {
		t.Fatal("expected UTF-8 file to stay in-place without cache copy")
	}
	if enc := doc.Encoding(); enc.Charset != CharsetUTF8 || enc.Method != libricore.EncodingMethodBOM || !enc.HasBOM || enc.Confidence != 1 {
		t.Fatalf("unexpected encoding: %+v", enc)
	}
	if doc.LineCount() != 5 {
		t.Fatalf("expected 5 lines, got %d", doc.LineCount())
	}

	wantLines := []string{"", "第一章 启程", "  正文第一行。", "正文第二行。", "第三行"}
	for i, want := range wantLines {
		got, err := doc.ReadLine(i)
		if err != nil {
			t.Fatalf("ReadLine(%d) err: %v", i, err)
		}
		if got != want {
			t.Fatalf("line %d = %q, want %q", i, got, want)
		}
	}

	// ContentRange 应跳过首行纯空白。
	cr := doc.ContentRange()
	if cr.StartLine != 1 || cr.EndLine != 4 {
		t.Fatalf("unexpected ContentRange: %+v", cr)
	}

	// ReadRange 规范化为 LF 且截断不撕裂 UTF-8。
	full, trunc, err := doc.ReadRange(cr, 0)
	if err != nil || trunc {
		t.Fatalf("ReadRange full failed: trunc=%v err=%v", trunc, err)
	}
	wantFull := "第一章 启程\n  正文第一行。\n正文第二行。\n第三行"
	if full != wantFull {
		t.Fatalf("ReadRange full = %q, want %q", full, wantFull)
	}

	short, trunc, err := doc.ReadRange(cr, 10)
	if err != nil || !trunc || !utf8.ValidString(short) || len(short) > 10 {
		t.Fatalf("ReadRange truncated invalid: short=%q trunc=%v err=%v", short, trunc, err)
	}

	// CopyRange 转 CRLF 验证。
	var out bytes.Buffer
	if _, err := doc.CopyRange(context.Background(), &out, cr, libricore.LineEndingCRLF); err != nil {
		t.Fatalf("CopyRange CRLF failed: %v", err)
	}
	wantCRLF := "第一章 启程\r\n  正文第一行。\r\n正文第二行。\r\n第三行"
	if out.String() != wantCRLF {
		t.Fatalf("CopyRange CRLF = %q, want %q", out.String(), wantCRLF)
	}

	// Close 绝不能删除原地源文件。
	if err := doc.Close(); err != nil {
		t.Fatalf("Close err: %v", err)
	}
	if _, err := os.Stat(p); err != nil {
		t.Fatalf("source file should remain intact after Close: %v", err)
	}
}

func TestOpenGB18030UTF16UTF32AndManualOverride(t *testing.T) {
	dir := t.TempDir()
	cacheDir := filepath.Join(dir, "cache")
	sample := "第一章 江湖夜雨\r\n天地玄黄，宇宙洪荒。日月盈昃，辰宿列张。寒来暑往，秋收冬藏。\r\n第二章 风起云涌\r\n群山万壑赴荆门，生长明妃尚有村。\r\n"

	// 1. GB18030
	gbBytes, err := simplifiedchinese.GB18030.NewEncoder().Bytes([]byte(sample))
	if err != nil {
		t.Fatalf("encode GB18030: %v", err)
	}
	gbPath := writeTempBytes(t, dir, "gb.txt", gbBytes)
	gbDoc, err := Open(context.Background(), gbPath, OpenOptions{CacheDir: cacheDir})
	if err != nil {
		t.Fatalf("Open GB18030 failed: %v", err)
	}
	if gbDoc.Encoding().Charset != CharsetGB18030 {
		t.Fatalf("expected GB18030, got %+v", gbDoc.Encoding())
	}
	if !gbDoc.IsTempBacked() {
		t.Fatal("expected non-UTF8 file to create temp cache")
	}
	line0, err := gbDoc.ReadLine(0)
	if err != nil || line0 != "第一章 江湖夜雨" {
		t.Fatalf("unexpected GB18030 line0=%q err=%v", line0, err)
	}
	tempPath := gbDoc.DataPath()
	if err := gbDoc.Close(); err != nil {
		t.Fatalf("Close GB18030 failed: %v", err)
	}
	if _, statErr := os.Stat(tempPath); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("expected temp cache to be deleted after Close, statErr=%v", statErr)
	}

	// 2. UTF-16LE with BOM
	u16Enc := unicode.UTF16(unicode.LittleEndian, unicode.UseBOM).NewEncoder()
	u16Bytes, err := u16Enc.Bytes([]byte(sample))
	if err != nil {
		t.Fatalf("encode UTF-16LE: %v", err)
	}
	u16Path := writeTempBytes(t, dir, "u16.txt", u16Bytes)
	u16Doc, err := Open(context.Background(), u16Path, OpenOptions{CacheDir: cacheDir})
	if err != nil {
		t.Fatalf("Open UTF-16LE failed: %v", err)
	}
	defer func() { _ = u16Doc.Close() }()
	if u16Doc.Encoding().Charset != CharsetUTF16LE || u16Doc.Encoding().Method != libricore.EncodingMethodBOM {
		t.Fatalf("unexpected UTF-16LE encoding: %+v", u16Doc.Encoding())
	}
	if got, _ := u16Doc.ReadLine(2); got != "第二章 风起云涌" {
		t.Fatalf("unexpected UTF-16LE line2=%q", got)
	}

	// 3. UTF-32LE with BOM（验证不会被误判为 UTF-16LE！）
	u32Enc := utf32.UTF32(utf32.LittleEndian, utf32.UseBOM).NewEncoder()
	u32Bytes, err := u32Enc.Bytes([]byte(sample))
	if err != nil {
		t.Fatalf("encode UTF-32LE: %v", err)
	}
	u32Path := writeTempBytes(t, dir, "u32.txt", u32Bytes)
	u32Doc, err := Open(context.Background(), u32Path, OpenOptions{CacheDir: cacheDir})
	if err != nil {
		t.Fatalf("Open UTF-32LE failed: %v", err)
	}
	defer func() { _ = u32Doc.Close() }()
	if u32Doc.Encoding().Charset != CharsetUTF32LE {
		t.Fatalf("expected UTF-32LE, got %+v", u32Doc.Encoding())
	}
	if got, _ := u32Doc.ReadLine(0); got != "第一章 江湖夜雨" {
		t.Fatalf("unexpected UTF-32LE line0=%q", got)
	}

	// 4. 手动覆盖编码（GBK 自动规范为 GB18030）
	manualDoc, err := Open(context.Background(), gbPath, OpenOptions{Encoding: "GBK", CacheDir: cacheDir})
	if err != nil {
		t.Fatalf("manual GBK open failed: %v", err)
	}
	defer func() { _ = manualDoc.Close() }()
	if manualDoc.Encoding().Charset != CharsetGB18030 || manualDoc.Encoding().Method != libricore.EncodingMethodManual {
		t.Fatalf("unexpected manual encoding: %+v", manualDoc.Encoding())
	}
}

func TestOpenErrorCasesAndLongLineContinuation(t *testing.T) {
	dir := t.TempDir()

	// 不存在
	if _, err := Open(context.Background(), filepath.Join(dir, "missing.txt"), OpenOptions{}); !errors.Is(err, &libricore.Error{Code: libricore.CodeInputNotFound}) {
		t.Fatalf("expected input.not_found, got %v", err)
	}
	// 目录
	if _, err := Open(context.Background(), dir, OpenOptions{}); !errors.Is(err, &libricore.Error{Code: libricore.CodeInputIsDirectory}) {
		t.Fatalf("expected input.is_directory, got %v", err)
	}
	// 空文件
	emptyPath := writeTempBytes(t, dir, "empty.txt", nil)
	if _, err := Open(context.Background(), emptyPath, OpenOptions{}); !errors.Is(err, &libricore.Error{Code: libricore.CodeInputEmpty}) {
		t.Fatalf("expected input.empty, got %v", err)
	}
	// 纯空白文件
	blankPath := writeTempBytes(t, dir, "blank.txt", []byte("   \r\n\t\n"))
	if _, err := Open(context.Background(), blankPath, OpenOptions{}); !errors.Is(err, &libricore.Error{Code: libricore.CodeInputEmpty}) {
		t.Fatalf("expected input.empty for blank file, got %v", err)
	}
	// 超过大小上限
	smallPath := writeTempBytes(t, dir, "small.txt", []byte("hello world"))
	if _, err := Open(context.Background(), smallPath, OpenOptions{MaxBytes: 5}); !errors.Is(err, &libricore.Error{Code: libricore.CodeInputTooLarge}) {
		t.Fatalf("expected input.too_large, got %v", err)
	}
	// 超长单行（超过 maxLogicalLineBytes = 64KB）按 UTF-8 字符边界拆为续行，写出时不能凭空插 \n。
	hugeLine := strings.Repeat("汉", 30000) // 90000 字节
	hugePath := writeTempBytes(t, dir, "huge.txt", []byte(hugeLine+"\n尾行"))
	doc, err := Open(context.Background(), hugePath, OpenOptions{})
	if err != nil {
		t.Fatalf("Open huge line failed: %v", err)
	}
	defer func() { _ = doc.Close() }()
	if doc.LineCount() < 3 {
		t.Fatalf("expected huge line to split into logical continuation lines, got %d", doc.LineCount())
	}
	ln1, _ := doc.Line(1)
	if !ln1.Continuation {
		t.Fatal("expected second segment to carry Continuation=true")
	}
	var roundTrip bytes.Buffer
	if _, err := doc.CopyRange(context.Background(), &roundTrip, doc.ContentRange(), libricore.LineEndingLF); err != nil {
		t.Fatalf("CopyRange huge line failed: %v", err)
	}
	if roundTrip.String() != hugeLine+"\n尾行" {
		t.Fatalf("huge line round-trip mismatch: len=%d want=%d", roundTrip.Len(), len(hugeLine)+len("\n尾行"))
	}
}

func TestCanonicalCharsetAndOutputEncoderFor(t *testing.T) {
	for _, alias := range []string{"UTF-8 BOM", "UTF-8-BOM", "utf-8-sig", "utf8bom"} {
		_, bom, canon, err := OutputEncoderFor(alias)
		if err != nil {
			t.Fatalf("OutputEncoderFor(%q) failed: %v", alias, err)
		}
		if canon != CharsetUTF8BOM || !bytes.Equal(bom, []byte{0xEF, 0xBB, 0xBF}) {
			t.Fatalf("OutputEncoderFor(%q) = (canon=%q, bom=%x)", alias, canon, bom)
		}
	}
	for _, cs := range SupportedOutputCharsets() {
		if _, _, _, err := OutputEncoderFor(cs); err != nil {
			t.Fatalf("SupportedOutputCharsets entry %q rejected by OutputEncoderFor: %v", cs, err)
		}
	}
}

func FuzzOpenBytesNoPanic(f *testing.F) {
	f.Add([]byte("第一章 开始\n正文内容"))
	f.Add([]byte{0xEF, 0xBB, 0xBF, 0xE7, 0xAC, 0xAC})
	f.Add([]byte{0xFF, 0xFE, 0x31, 0x00, 0x0A, 0x00})
	f.Add([]byte{0xB5, 0xDA, 0xD2, 0xBB, 0xD5, 0xC2, 0x0D, 0x0A})

	dir := f.TempDir()
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) == 0 || len(data) > 128*1024 {
			return
		}
		p := filepath.Join(dir, "fuzz.txt")
		if err := os.WriteFile(p, data, 0o600); err != nil {
			t.Fatal(err)
		}
		doc, err := Open(context.Background(), p, OpenOptions{CacheDir: dir})
		if err != nil {
			return
		}
		defer func() { _ = doc.Close() }()
		for i, ln := range doc.Lines(0, min(doc.LineCount()-1, 20)) {
			s, rErr := doc.ReadLine(i)
			if rErr != nil {
				t.Fatalf("ReadLine(%d) failed: %v", i, rErr)
			}
			if !utf8.ValidString(s) {
				t.Fatalf("ReadLine(%d) produced invalid UTF-8 (blank=%v)", i, ln.Blank)
			}
		}
	})
}

func TestIndexedReadsRejectTruncatedSource(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "book.txt")
	if err := os.WriteFile(path, []byte("first chapter\nsecond chapter\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	doc, err := Open(ctx, path, OpenOptions{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = doc.Close() })
	if err := os.Truncate(path, 2); err != nil {
		t.Fatal(err)
	}
	rng := doc.ContentRange()
	var out bytes.Buffer
	_, copyErr := doc.CopyRange(ctx, &out, rng, libricore.LineEndingLF)
	_, _, rangeErr := doc.ReadRange(rng, 1024)
	_, windowErr := doc.ReadWindow(rng, 0, 10, 1024)
	if copyErr == nil || rangeErr == nil || windowErr == nil || out.Len() != 0 {
		t.Fatalf("copy: %v, range: %v, window: %v, copied: %q", copyErr, rangeErr, windowErr, out.String())
	}
}
