// Package merge 负责多文件/目录扫描、自然排序与流式合并为统一规范化文档。
package merge

import (
	"bufio"
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"uuid"

	"librikit/libricore"
	"librikit/libricore/textio"
)

// HeadingMode 控制合并时是否根据文件名自动注入结构标题。
type HeadingMode string

const (
	HeadingNone    HeadingMode = "none"
	HeadingVolume  HeadingMode = "volume"
	HeadingChapter HeadingMode = "chapter"
)

// ScannedFile 描述扫描阶段发现的待合并文件元数据。
type ScannedFile struct {
	Path     string             `json:"path"`
	Name     string             `json:"name"`
	Format   libricore.Format   `json:"format"`
	Size     int64              `json:"size"`
	Encoding libricore.Encoding `json:"encoding"`
}

// InputFile 描述参与合并的单份输入及其可选覆盖编码/标题。
type InputFile struct {
	Path     string `json:"path"`
	Encoding string `json:"encoding,omitempty"`
	Title    string `json:"title,omitempty"`
}

// Options 控制合并结果书名、标题注入与文件间空行。
type Options struct {
	Name              string      `json:"name"`
	HeadingMode       HeadingMode `json:"headingMode"`
	BlankLinesBetween int         `json:"blankLinesBetween"` // 0..5，默认 2
}

// Scan 递归扫描拖入的文件或目录（仅收 .txt / .md / .markdown，忽略隐藏文件与防符号链接环），
// 返回按文件名自然排序的列表与快速编码探测结果。
func Scan(ctx context.Context, paths []string) ([]ScannedFile, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	seenPaths := make(map[string]struct{})
	seenDirs := make(map[string]struct{})
	var rawFiles []string

	for _, raw := range paths {
		if raw == "" {
			continue
		}
		if err := collectSupportedFiles(ctx, raw, seenDirs, seenPaths, &rawFiles); err != nil {
			return nil, err
		}
	}

	slices.SortFunc(rawFiles, func(a, b string) int {
		if c := NaturalCompare(filepath.Base(a), filepath.Base(b)); c != 0 {
			return c
		}
		return strings.Compare(a, b)
	})

	out := make([]ScannedFile, 0, len(rawFiles))
	for _, p := range rawFiles {
		if err := ctx.Err(); err != nil {
			return nil, libricore.WrapError(libricore.CodeCanceled, "merge scan canceled", err)
		}
		info, err := os.Stat(p)
		if err != nil || info.IsDir() || info.Size() == 0 {
			continue
		}
		enc, _, detErr := textio.DetectFile(ctx, p)
		if detErr != nil {
			enc = libricore.Encoding{Charset: textio.CharsetUTF8, Confidence: 0, Method: libricore.EncodingMethodDetect}
		}
		base := filepath.Base(p)
		ext := strings.ToLower(filepath.Ext(base))
		format := libricore.FormatTXT
		if ext == ".md" || ext == ".markdown" {
			format = libricore.FormatMarkdown
		}
		out = append(out, ScannedFile{
			Path:     p,
			Name:     base,
			Format:   format,
			Size:     info.Size(),
			Encoding: enc,
		})
	}
	return out, nil
}

// Build 将多份输入按序流式合并为单个规范化 UTF-8 缓存文档，直接复用标准处理流水线。
func Build(ctx context.Context, inputs []InputFile, opts Options, cacheDir string) (*textio.Document, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if len(inputs) == 0 {
		return nil, libricore.NewError(libricore.CodeInputEmpty, "merge requires at least one input file")
	}
	if strings.TrimSpace(cacheDir) == "" {
		cacheDir = os.TempDir()
	}
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		return nil, libricore.WrapError(libricore.CodeTextIODecodeFailed, "prepare merge cache dir failed", err)
	}

	blankLines := opts.BlankLinesBetween
	if blankLines < 0 {
		blankLines = 0
	} else if blankLines > 5 {
		blankLines = 5
	}

	outPath := filepath.Join(cacheDir, uuid.NewV7().String()+".merge.txt")
	f, err := os.OpenFile(outPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, libricore.WrapError(libricore.CodeTextIODecodeFailed, "create merge cache file failed", err)
	}
	cleanup := func() {
		_ = f.Close()
		_ = os.Remove(outPath)
	}

	bw := bufio.NewWriterSize(f, 64*1024)
	sep := strings.Repeat("\n", blankLines+1)
	// 循环前先基于全部输入统一判断是否全为 Markdown，避免混排 [.md, .txt] 时前后注入标题语法不一致。
	allMarkdown := len(inputs) > 0
	for _, in := range inputs {
		ext := strings.ToLower(filepath.Ext(in.Path))
		if ext != ".md" && ext != ".markdown" {
			allMarkdown = false
			break
		}
	}

	for idx, in := range inputs {
		if err := ctx.Err(); err != nil {
			cleanup()
			return nil, libricore.WrapError(libricore.CodeCanceled, "merge canceled", err)
		}
		doc, openErr := textio.Open(ctx, in.Path, textio.OpenOptions{
			Encoding: in.Encoding,
			CacheDir: cacheDir,
		})
		if openErr != nil {
			cleanup()
			return nil, openErr
		}
		if doc.Source().Format != libricore.FormatMarkdown {
			allMarkdown = false
		}

		if idx > 0 {
			if _, wErr := bw.WriteString(sep); wErr != nil {
				_ = doc.Close()
				cleanup()
				return nil, wErr
			}
		}

		title := strings.TrimSpace(in.Title)
		if title == "" {
			title = doc.Source().Name
		}
		if headingLine := formatInjectedHeading(opts.HeadingMode, idx+1, title, allMarkdown); headingLine != "" {
			if _, wErr := bw.WriteString(headingLine + "\n\n"); wErr != nil {
				_ = doc.Close()
				cleanup()
				return nil, wErr
			}
		}

		if _, cErr := doc.CopyRange(ctx, bw, doc.ContentRange(), libricore.LineEndingLF); cErr != nil {
			_ = doc.Close()
			cleanup()
			return nil, cErr
		}
		_ = doc.Close()
	}

	if err := bw.Flush(); err != nil {
		cleanup()
		return nil, err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(outPath)
		return nil, err
	}

	name := strings.TrimSpace(opts.Name)
	if name == "" {
		base := filepath.Base(inputs[0].Path)
		name = strings.TrimSuffix(base, filepath.Ext(base))
	}
	format := libricore.FormatTXT
	if allMarkdown {
		format = libricore.FormatMarkdown
	}
	return textio.OpenTempUTF8(ctx, outPath, libricore.Source{
		Name:   name,
		Format: format,
		Encoding: libricore.Encoding{
			Charset:    textio.CharsetUTF8,
			Confidence: 1,
			Method:     libricore.EncodingMethodUTF8,
		},
	})
}

func formatInjectedHeading(mode HeadingMode, index int, title string, isMD bool) string {
	switch mode {
	case HeadingVolume:
		if isMD {
			return "# " + title
		}
		if strings.HasPrefix(title, "第") && strings.Contains(title, "卷") {
			return title
		}
		return "第" + strconv.Itoa(index) + "卷 " + title
	case HeadingChapter:
		if isMD {
			return "## " + title
		}
		if strings.HasPrefix(title, "第") && strings.ContainsAny(title, "章回节话") {
			return title
		}
		return "第" + strconv.Itoa(index) + "章 " + title
	default:
		return ""
	}
}

func collectSupportedFiles(ctx context.Context, path string, seenDirs, seenFiles map[string]struct{}, out *[]string) error {
	info, err := os.Stat(path)
	if err != nil {
		return nil
	}
	if !info.IsDir() {
		if isSupportedExt(path) {
			clean := filepath.Clean(path)
			if _, ok := seenFiles[clean]; !ok {
				seenFiles[clean] = struct{}{}
				*out = append(*out, clean)
			}
		}
		return nil
	}

	realDir, err := filepath.EvalSymlinks(path)
	if err != nil {
		realDir = filepath.Clean(path)
	}
	if _, visited := seenDirs[realDir]; visited {
		return nil
	}
	seenDirs[realDir] = struct{}{}

	return filepath.WalkDir(path, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if ctx.Err() != nil {
			return libricore.WrapError(libricore.CodeCanceled, "scan canceled", ctx.Err())
		}
		name := d.Name()
		if p != path && strings.HasPrefix(name, ".") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.IsDir() {
			return nil
		}
		if isSupportedExt(p) {
			clean := filepath.Clean(p)
			if _, ok := seenFiles[clean]; !ok {
				seenFiles[clean] = struct{}{}
				*out = append(*out, clean)
			}
		}
		return nil
	})
}

func isSupportedExt(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".txt", ".md", ".markdown":
		return true
	default:
		return false
	}
}

// NaturalCompare 按自然数字序比较文件名（如 "第2章.txt" < "第10章.txt"、"ch2.txt" < "ch10.txt"）。
func NaturalCompare(a, b string) int {
	ra := []rune(strings.ToLower(a))
	rb := []rune(strings.ToLower(b))
	ia, ib := 0, 0
	for ia < len(ra) && ib < len(rb) {
		if unicode.IsDigit(ra[ia]) && unicode.IsDigit(rb[ib]) {
			ja := ia
			for ja < len(ra) && unicode.IsDigit(ra[ja]) {
				ja++
			}
			jb := ib
			for jb < len(rb) && unicode.IsDigit(rb[jb]) {
				jb++
			}
			na, errA := strconv.ParseUint(string(ra[ia:ja]), 10, 64)
			nb, errB := strconv.ParseUint(string(rb[ib:jb]), 10, 64)
			if errA == nil && errB == nil && na != nb {
				if na < nb {
					return -1
				}
				return 1
			}
			// 数值相等时保留前导零长度作确定性打破平局。
			if ja-ia != jb-ib {
				if ja-ia < jb-ib {
					return -1
				}
				return 1
			}
			ia, ib = ja, jb
			continue
		}
		if ra[ia] != rb[ib] {
			if ra[ia] < rb[ib] {
				return -1
			}
			return 1
		}
		ia++
		ib++
	}
	if len(ra) < len(rb) {
		return -1
	}
	if len(ra) > len(rb) {
		return 1
	}
	return 0
}
