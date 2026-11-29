package textio

import (
	"context"
	"errors"
	"io"
	"iter"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"librikit/libricore"
)

// DefaultMaxFileBytes 是单文件默认输入上限（2 GB）。
const DefaultMaxFileBytes int64 = 2 << 30

// DefaultMaxIndexedLines 限制单个文档的行索引内存。
const DefaultMaxIndexedLines = 8_000_000

// OpenOptions 控制文档打开、编码覆盖与转码缓存行为。
type OpenOptions struct {
	Encoding string // 为空表示自动探测；非空表示手动覆盖（Method=manual）
	CacheDir string // 非 UTF-8 转码缓存目录；为空时使用系统临时目录
	MaxBytes int64  // 单文件大小上限；<= 0 时使用 DefaultMaxFileBytes
	MaxLines int    // 逻辑行上限；<= 0 时使用 DefaultMaxIndexedLines
	Format   libricore.Format
	Name     string
}

// Document 表示一个规范化可随机访问的 UTF-8 文本视图，正文保留在磁盘上（UTF-8 原地零拷贝，非 UTF-8 存一份转码缓存）。
type Document struct {
	dataPath    string // 实际供读取的 UTF-8 磁盘路径（原地或转码缓存）
	isTemp      bool   // true 表示 dataPath 为转码缓存，Close 时删除
	source      libricore.Source
	sourceInfo  os.FileInfo
	diagnostics []libricore.Diagnostic
	lines       lineIndex
	closeOnce   sync.Once
	closeErr    error
}

// Open 打开磁盘文件，完成编码检测/转码与紧凑分块行索引构建；调用方必须 Close。
func Open(ctx context.Context, path string, opts OpenOptions) (*Document, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	maxBytes := opts.MaxBytes
	if maxBytes <= 0 {
		maxBytes = DefaultMaxFileBytes
	}
	opts.MaxLines = normalizeMaxLines(opts.MaxLines)
	f, info, err := openRegularFile(path, maxBytes)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	fileName := filepath.Base(path)
	ext := filepath.Ext(fileName)
	bookName := opts.Name
	if bookName == "" {
		bookName = strings.TrimSuffix(fileName, ext)
	}
	format := opts.Format
	if !format.Valid() {
		format = inferFormat(ext)
	}

	var head [4]byte
	headN, _ := f.ReadAt(head[:], 0)
	bom, hasBOM := detectBOM(head[:headN])

	var (
		encInfo  libricore.Encoding
		diags    []libricore.Diagnostic
		idx      lineIndex
		dataPath string
		isTemp   bool
	)

	if strings.TrimSpace(opts.Encoding) != "" {
		encInfo, dataPath, isTemp, idx, err = openWithManualEncoding(ctx, f, path, bom, hasBOM, opts)
	} else {
		encInfo, diags, dataPath, isTemp, idx, err = openWithAutoEncoding(ctx, f, path, info.Size(), bom, hasBOM, opts)
	}
	if err != nil {
		return nil, err
	}

	doc := &Document{
		dataPath:   dataPath,
		isTemp:     isTemp,
		sourceInfo: info,
		source: libricore.Source{
			Path:     path,
			Name:     bookName,
			Format:   format,
			Size:     info.Size(),
			Encoding: encInfo,
		},
		diagnostics: diags,
		lines:       idx,
	}
	if err := doc.CheckSource(); err != nil {
		_ = doc.Close()
		return nil, err
	}
	if idx.count == 0 || idx.firstNonBlank < 0 {
		_ = doc.Close()
		return nil, libricore.NewError(libricore.CodeInputEmpty, "input document has no non-blank content")
	}
	return doc, nil
}

func openWithManualEncoding(
	ctx context.Context,
	f *os.File,
	path string,
	bom bomMatch,
	hasBOM bool,
	opts OpenOptions,
) (libricore.Encoding, string, bool, lineIndex, error) {
	dec, canon, err := DecoderFor(opts.Encoding)
	if err != nil {
		return libricore.Encoding{}, "", false, lineIndex{}, err
	}
	encInfo := libricore.Encoding{
		Charset:    canon,
		Confidence: 1,
		Method:     libricore.EncodingMethodManual,
		HasBOM:     hasBOM && bom.charset == canon,
	}
	var skipLen int64
	if encInfo.HasBOM {
		skipLen = int64(bom.length)
	}
	if dec == nil {
		if _, seekErr := f.Seek(skipLen, io.SeekStart); seekErr != nil {
			return libricore.Encoding{}, "", false, lineIndex{}, libricore.WrapError(libricore.CodeTextIODecodeFailed, "seek input failed", seekErr)
		}
		idx, valid, idxErr := buildUTF8IndexInPlace(ctx, f, skipLen, opts.MaxLines)
		if idxErr != nil {
			return libricore.Encoding{}, "", false, lineIndex{}, idxErr
		}
		if !valid {
			return libricore.Encoding{}, "", false, lineIndex{}, libricore.NewError(libricore.CodeTextIODecodeFailed, "file is not valid UTF-8", "charset", CharsetUTF8)
		}
		return encInfo, path, false, idx, nil
	}
	cachePath, idx, err := transcodeToCache(ctx, f, skipLen, dec.NewDecoder(), opts.CacheDir, opts.MaxLines)
	if err != nil {
		return libricore.Encoding{}, "", false, lineIndex{}, err
	}
	return encInfo, cachePath, true, idx, nil
}

func openWithAutoEncoding(
	ctx context.Context,
	f *os.File,
	path string,
	fileSize int64,
	bom bomMatch,
	hasBOM bool,
	opts OpenOptions,
) (libricore.Encoding, []libricore.Diagnostic, string, bool, lineIndex, error) {
	if hasBOM && bom.charset != CharsetUTF8 {
		dec, _, err := DecoderFor(bom.charset)
		if err != nil {
			return libricore.Encoding{}, nil, "", false, lineIndex{}, err
		}
		cachePath, idx, err := transcodeToCache(ctx, f, int64(bom.length), dec.NewDecoder(), opts.CacheDir, opts.MaxLines)
		if err != nil {
			return libricore.Encoding{}, nil, "", false, lineIndex{}, err
		}
		enc := libricore.Encoding{
			Charset:    bom.charset,
			Confidence: 1,
			Method:     libricore.EncodingMethodBOM,
			HasBOM:     true,
		}
		return enc, nil, cachePath, true, idx, nil
	}

	var bomSkipLen int64
	if hasBOM && bom.charset == CharsetUTF8 {
		bomSkipLen = int64(bom.length)
	}
	if _, err := f.Seek(bomSkipLen, io.SeekStart); err != nil {
		return libricore.Encoding{}, nil, "", false, lineIndex{}, libricore.WrapError(libricore.CodeTextIODecodeFailed, "seek input failed", err)
	}
	if idx, valid, err := buildUTF8IndexInPlace(ctx, f, bomSkipLen, opts.MaxLines); err != nil {
		return libricore.Encoding{}, nil, "", false, lineIndex{}, err
	} else if valid {
		method := libricore.EncodingMethodUTF8
		if bomSkipLen > 0 {
			method = libricore.EncodingMethodBOM
		}
		enc := libricore.Encoding{
			Charset:    CharsetUTF8,
			Confidence: 1,
			Method:     method,
			HasBOM:     bomSkipLen > 0,
		}
		return enc, nil, path, false, idx, nil
	}

	detected, diags, err := detectNonUTF8Sampling(ctx, f, fileSize)
	if err != nil {
		return libricore.Encoding{}, nil, "", false, lineIndex{}, err
	}
	dec, _, err := DecoderFor(detected.Charset)
	if err != nil {
		return libricore.Encoding{}, nil, "", false, lineIndex{}, err
	}
	cachePath, idx, err := transcodeToCache(ctx, f, 0, dec.NewDecoder(), opts.CacheDir, opts.MaxLines)
	if err != nil {
		return libricore.Encoding{}, nil, "", false, lineIndex{}, err
	}
	return detected, diags, cachePath, true, idx, nil
}

// OpenTempUTF8 将已生成好的规范化 UTF-8 临时文件包装为 Document（供 clean / merge 复用，Close 时清理）。
func OpenTempUTF8(ctx context.Context, tempPath string, source libricore.Source) (*Document, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	f, info, err := openRegularFile(tempPath, DefaultMaxFileBytes)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	idx, valid, err := buildUTF8IndexInPlace(ctx, f, 0, DefaultMaxIndexedLines)
	if err != nil {
		return nil, err
	}
	if !valid {
		return nil, libricore.NewError(libricore.CodeTextIODecodeFailed, "cached file is not valid UTF-8")
	}
	if source.Size == 0 {
		source.Size = info.Size()
	}
	if source.Encoding.Charset == "" {
		source.Encoding = libricore.Encoding{
			Charset:    CharsetUTF8,
			Confidence: 1,
			Method:     libricore.EncodingMethodUTF8,
		}
	}
	return &Document{
		dataPath: tempPath,
		isTemp:   true,
		source:   source,
		lines:    idx,
	}, nil
}

func (d *Document) Source() libricore.Source            { return d.source }
func (d *Document) Encoding() libricore.Encoding        { return d.source.Encoding }
func (d *Document) Diagnostics() []libricore.Diagnostic { return d.diagnostics }
func (d *Document) DataPath() string                    { return d.dataPath }
func (d *Document) IsTempBacked() bool                  { return d.isTemp }
func (d *Document) LineCount() int                      { return d.lines.count }
func (d *Document) TotalRunes() int                     { return d.lines.totalRunes }
func (d *Document) NormalizedBytes() int64              { return d.lines.normalizedSize }
func (d *Document) Line(index int) (Line, bool)         { return d.lines.line(index) }

// ContentRange 返回去掉首尾纯空白行后的正文区间。
func (d *Document) ContentRange() libricore.Range {
	if d.lines.firstNonBlank < 0 || d.lines.lastNonBlank < 0 {
		return libricore.Range{}
	}
	first, _ := d.lines.line(d.lines.firstNonBlank)
	last, _ := d.lines.line(d.lines.lastNonBlank)
	return libricore.Range{
		StartLine: first.Index,
		EndLine:   last.Index,
		Start:     first.Start,
		End:       last.End,
	}
}

// Lines 返回 [start, end]（闭区间，自动裁剪至合法边界）的惰性行迭代器。
func (d *Document) Lines(start, end int) iter.Seq2[int, Line] {
	return func(yield func(int, Line) bool) {
		if d.lines.count == 0 {
			return
		}
		if start < 0 {
			start = 0
		}
		if end >= d.lines.count {
			end = d.lines.count - 1
		}
		for i := start; i <= end; i++ {
			ln, ok := d.lines.line(i)
			if !ok {
				return
			}
			if !yield(i, ln) {
				return
			}
		}
	}
}

// Close 清理非 UTF-8 转码产生的临时缓存文件（原地打开的源文件永不删除）；可安全重复调用。
func (d *Document) Close() error {
	if d == nil {
		return nil
	}
	d.closeOnce.Do(func() {
		if d.isTemp && d.dataPath != "" {
			if err := os.Remove(d.dataPath); err != nil && !errors.Is(err, os.ErrNotExist) {
				d.closeErr = err
			}
		}
	})
	return d.closeErr
}

func openRegularFile(path string, maxBytes int64) (*os.File, os.FileInfo, error) {
	if path == "" {
		return nil, nil, libricore.NewError(libricore.CodeInputNotFound, "empty input path")
	}
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil, libricore.WrapError(libricore.CodeInputNotFound, "input file not found", err)
		}
		return nil, nil, libricore.WrapError(libricore.CodeInputNotFound, "stat input file failed", err)
	}
	if info.IsDir() {
		return nil, nil, libricore.NewError(libricore.CodeInputIsDirectory, "input path is a directory")
	}
	if !info.Mode().IsRegular() {
		return nil, nil, libricore.NewError(libricore.CodeInputNotFound, "input is not a regular file")
	}
	if info.Size() == 0 {
		return nil, nil, libricore.NewError(libricore.CodeInputEmpty, "input file is empty")
	}
	if maxBytes > 0 && info.Size() > maxBytes {
		return nil, nil, libricore.NewError(libricore.CodeInputTooLarge, "input file exceeds size limit")
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, nil, libricore.WrapError(libricore.CodeInputNotFound, "open input file failed", err)
	}
	actual, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, nil, libricore.WrapError(libricore.CodeInputNotFound, "stat opened input failed", err)
	}
	if !sameSourceVersion(info, actual) {
		_ = f.Close()
		return nil, nil, libricore.NewError(libricore.CodeInputChanged, "input changed while opening")
	}
	return f, actual, nil
}

func inferFormat(ext string) libricore.Format {
	switch strings.ToLower(ext) {
	case ".md", ".markdown":
		return libricore.FormatMarkdown
	default:
		return libricore.FormatTXT
	}
}
