// Package md 实现 Markdown 格式的读取（goldmark AST 提取标题）与结构化渲染输出。
package md

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/text"
	"golang.org/x/text/transform"

	"librikit/libricore"
	"librikit/libricore/codec"
	"librikit/libricore/textio"
)

// Markdown 标题使用完整语法树解析，分别限制解码后体积与逻辑行数。
const (
	MaxHeadingBytes        = 64 << 20
	MaxHeadingLines        = 1_000_000
	maxEncodedHeadingBytes = 4*MaxHeadingBytes + 4 // 兼容 UTF-32 最坏 4 倍编码体积及 4 字节 BOM
)

func init() {
	c := Codec{}
	codec.Register(c, c)
}

// Codec 实现 Markdown 格式的读写器。
type Codec struct{}

func (Codec) Format() libricore.Format { return libricore.FormatMarkdown }
func (Codec) Extension() string        { return ".md" }

// Open 打开 Markdown 文件并使用 goldmark 解析 ATX / Setext 标题行号与层级作为结构提示。
func (Codec) Open(ctx context.Context, path string, opt codec.ReadOptions) (codec.Stream, error) {
	maxBytes := int64(maxEncodedHeadingBytes)
	if opt.MaxBytes > 0 {
		maxBytes = min(opt.MaxBytes, maxBytes)
	}
	doc, err := textio.Open(ctx, path, textio.OpenOptions{
		Encoding: opt.Encoding,
		CacheDir: opt.CacheDir,
		MaxBytes: maxBytes,
		MaxLines: MaxHeadingLines,
		Format:   libricore.FormatMarkdown,
	})
	if err != nil {
		if errors.Is(err, &libricore.Error{Code: libricore.CodeInputTooLarge}) {
			return codec.Stream{}, libricore.WrapError(libricore.CodeMarkdownTooLarge, "markdown input exceeds resource limits", err)
		}
		return codec.Stream{}, err
	}
	hints, err := ExtractHeadingHints(ctx, doc)
	if err != nil {
		_ = doc.Close()
		return codec.Stream{}, err
	}
	return codec.Stream{Document: doc, HeadingHints: hints}, nil
}

// ExtractHeadingHints 使用 goldmark 解析 ATX / Setext 标题并映射为 0-based 行号与层级。
func ExtractHeadingHints(ctx context.Context, doc *textio.Document) ([]codec.HeadingHint, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, libricore.WrapError(libricore.CodeCanceled, "markdown parse canceled", err)
	}
	if doc.NormalizedBytes() > MaxHeadingBytes || doc.LineCount() > MaxHeadingLines {
		return nil, libricore.NewError(libricore.CodeMarkdownTooLarge, "markdown heading parser input exceeds resource limits")
	}
	content := doc.ContentRange()
	var buffer bytes.Buffer
	buffer.Grow(int(doc.NormalizedBytes()))
	if _, err := doc.CopyRange(ctx, &buffer, content, libricore.LineEndingLF); err != nil {
		return nil, err
	}
	src := buffer.Bytes()
	if len(src) == 0 {
		return nil, nil
	}

	// 规范化正文保留逻辑续行，按索引长度累加可将标题偏移映射回正文行号。
	lineStarts := make([]int, 0, content.EndLine-content.StartLine+1)
	offset := 0
	for _, line := range doc.Lines(content.StartLine, content.EndLine) {
		lineStarts = append(lineStarts, offset)
		offset += int(line.NormalizedLen())
	}
	if err := ctx.Err(); err != nil {
		return nil, libricore.WrapError(libricore.CodeCanceled, "markdown parse canceled", err)
	}
	root := goldmark.New().Parser().Parse(text.NewReader(src))
	reader, err := doc.OpenReader()
	if err != nil {
		return nil, err
	}
	defer reader.Close()

	var hints []codec.HeadingHint
	err = ast.Walk(root, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if err := ctx.Err(); err != nil {
			return ast.WalkStop, libricore.WrapError(libricore.CodeCanceled, "markdown parse canceled", err)
		}
		h, ok := n.(*ast.Heading)
		if !entering || !ok {
			return ast.WalkContinue, nil
		}
		var startOff int
		if h.Lines().Len() > 0 {
			startOff = h.Lines().At(0).Start
		}
		idx, exact := slices.BinarySearch(lineStarts, startOff)
		if !exact && idx > 0 {
			idx--
		}
		lineNo := content.StartLine + idx
		rawLine, err := doc.ReadLineAt(reader, lineNo)
		if err != nil {
			return ast.WalkStop, err
		}
		hints = append(hints, codec.HeadingHint{
			Line:  lineNo,
			Level: markdownDepthToLevel(h.Level),
			Raw:   rawLine,
			Title: strings.TrimSpace(extractNodeText(h, src)),
		})
		return ast.WalkSkipChildren, nil
	})
	if err != nil {
		return nil, err
	}
	if err := doc.CheckSource(); err != nil {
		return nil, err
	}
	return hints, nil
}

// ComputeHeadingDepthMap 按全书实际出现的层级动态计算 Markdown `#` 深度，避免层级跳跃或错位。
func ComputeHeadingDepthMap(present []libricore.Level, bookTitle bool) map[libricore.Level]int {
	levels := make([]libricore.Level, 0, len(present))
	seen := make(map[libricore.Level]bool, len(present))
	for _, lv := range present {
		if lv.Valid() && !seen[lv] {
			seen[lv] = true
			levels = append(levels, lv)
		}
	}
	if len(levels) == 0 {
		levels = []libricore.Level{libricore.LevelChapter}
	}
	slices.Sort(levels)

	base := 1
	if bookTitle {
		base = 2
	}
	m := make(map[libricore.Level]int, 4)
	for i, lv := range levels {
		m[lv] = min(6, base+i)
	}
	// 为可能出现在局部段的未登记层级补齐顺延深度。
	for _, lv := range []libricore.Level{libricore.LevelPart, libricore.LevelVolume, libricore.LevelChapter, libricore.LevelSection} {
		if _, ok := m[lv]; !ok {
			m[lv] = min(6, base+len(levels))
		}
	}
	return m
}

// Write 将单个输出段渲染为标准 Markdown（支持动态层级、转义、去缩进、锚点与文内目录）。
func (Codec) Write(
	ctx context.Context,
	w io.Writer,
	doc *textio.Document,
	seg codec.SegmentInput,
	book codec.BookMeta,
	opt codec.WriteOptions,
) error {
	enc, bom, _, err := textio.OutputEncoderFor(opt.Output.Encoding)
	if err != nil {
		return err
	}
	if len(bom) > 0 {
		if _, err := w.Write(bom); err != nil {
			return err
		}
	}
	target := w
	if enc != nil {
		target = transform.NewWriter(w, enc.NewEncoder())
	}
	bw := bufio.NewWriterSize(target, 64*1024)

	mdOpt := normalizeMDOptions(opt.Output.Markdown)
	eol := codec.ResolveLineEnding(opt.Output.LineEnding)
	depthMap := ComputeHeadingDepthMap(book.PresentLevels, mdOpt.bookTitle)
	paraBreak := strings.Repeat(eol, mdOpt.paragraphSpacing+1)

	// 若输入本身为 Markdown，正文保持原样输出（不重复转义、不破坏缩进代码块与嵌套列表）。
	escapeBody := mdOpt.escapeSyntax && book.SourceFormat != libricore.FormatMarkdown
	stripIndent := mdOpt.stripIndent && book.SourceFormat != libricore.FormatMarkdown

	if mdOpt.bookTitle && strings.TrimSpace(book.Title) != "" {
		if _, err := bw.WriteString("# " + strings.TrimSpace(book.Title) + eol + eol); err != nil {
			return err
		}
	}

	// 文内目录。
	if mdOpt.inlineTOC && len(seg.Headings) > 0 {
		if err := writeTOCList(bw, seg.Headings, depthMap, mdOpt.explicitAnchors, "", eol, 0); err != nil {
			return err
		}
		if _, err := bw.WriteString(eol); err != nil {
			return err
		}
	}

	headingByLine := make(map[int]indexedHeading, len(seg.Headings))
	for i, h := range seg.Headings {
		if h.Title.Line >= 0 {
			headingByLine[h.Title.Line] = indexedHeading{ref: h, anchorID: fmt.Sprintf("c%04d", i+1)}
		}
	}

	reader, err := doc.OpenReader()
	if err != nil {
		return err
	}
	defer func() { _ = reader.Close() }()

	wroteAny := false
	for _, r := range seg.Ranges {
		for lineNo := r.StartLine; lineNo <= r.EndLine; lineNo++ {
			if lineNo%4096 == 0 {
				if err := ctx.Err(); err != nil {
					return libricore.WrapError(libricore.CodeCanceled, "markdown render canceled", err)
				}
			}
			ln, ok := doc.Line(lineNo)
			if !ok {
				break
			}
			if ln.Blank {
				continue
			}
			segStart := max(ln.Start, r.Start)
			segEnd := min(ln.ContentEnd, r.End)
			if segEnd <= segStart {
				continue
			}
			buf := make([]byte, segEnd-segStart)
			if rErr := textio.ReadIndexedAt(reader, buf, segStart); rErr != nil {
				return rErr
			}
			lineStr := string(buf)

			if ih, isHeading := headingByLine[lineNo]; isHeading && segStart == ln.Start && segEnd == ln.ContentEnd {
				if wroteAny {
					if _, err := bw.WriteString(paraBreak); err != nil {
						return err
					}
				}
				if mdOpt.explicitAnchors {
					if _, err := fmt.Fprintf(bw, `<a id="%s"></a>%s`, ih.anchorID, eol); err != nil {
						return err
					}
				}
				depth := max(depthMap[ih.ref.Level], 1)
				if _, err := bw.WriteString(strings.Repeat("#", depth) + " " + ih.ref.Title.Display); err != nil {
					return err
				}
				wroteAny = true
				continue
			}

			if stripIndent {
				lineStr = strings.TrimLeftFunc(lineStr, unicode.IsSpace)
			}
			if escapeBody {
				lineStr = EscapeLeadingSyntax(lineStr)
			}
			if wroteAny {
				if _, err := bw.WriteString(paraBreak); err != nil {
					return err
				}
			}
			if _, err := bw.WriteString(lineStr); err != nil {
				return err
			}
			wroteAny = true
		}
	}
	if wroteAny {
		if _, err := bw.WriteString(eol); err != nil {
			return err
		}
	}
	return bw.Flush()
}

// EscapeLeadingSyntax 转义会被误解析为 Markdown 块级语法的行首字符（#、>、-、*、+、1.、```、~~~）。
func EscapeLeadingSyntax(line string) string {
	trimmed := strings.TrimLeft(line, " \t")
	if trimmed == "" {
		return line
	}
	lead := line[:len(line)-len(trimmed)]
	switch {
	case strings.HasPrefix(trimmed, "#"),
		strings.HasPrefix(trimmed, ">"),
		strings.HasPrefix(trimmed, "```"),
		strings.HasPrefix(trimmed, "~~~"):
		return lead + `\` + trimmed
	case strings.HasPrefix(trimmed, "- "),
		strings.HasPrefix(trimmed, "* "),
		strings.HasPrefix(trimmed, "+ "),
		strings.HasPrefix(trimmed, "---"),
		strings.HasPrefix(trimmed, "***"),
		strings.HasPrefix(trimmed, "___"):
		return lead + `\` + trimmed
	default:
		// 有序列表 "1. " 或 "1) "。
		i := 0
		for i < len(trimmed) && trimmed[i] >= '0' && trimmed[i] <= '9' {
			i++
		}
		if i > 0 && i+1 < len(trimmed) && (trimmed[i] == '.' || trimmed[i] == ')') && trimmed[i+1] == ' ' {
			return lead + trimmed[:i] + `\` + trimmed[i:]
		}
		return line
	}
}

type indexedHeading struct {
	ref      codec.HeadingRef
	anchorID string
}

type resolvedMDOptions struct {
	inlineTOC        bool
	explicitAnchors  bool
	paragraphSpacing int
	stripIndent      bool
	escapeSyntax     bool
	bookTitle        bool
}

func normalizeMDOptions(spec *libricore.MarkdownOutputSpec) resolvedMDOptions {
	out := resolvedMDOptions{
		paragraphSpacing: 1,
		stripIndent:      true,
		escapeSyntax:     true,
	}
	if spec == nil {
		return out
	}
	out.inlineTOC = spec.InlineTOC
	out.explicitAnchors = spec.Anchors == libricore.MarkdownAnchorExplicit
	out.paragraphSpacing = spec.ParagraphSpacing
	out.bookTitle = spec.BookTitle
	if spec.StripIndent != nil {
		out.stripIndent = *spec.StripIndent
	}
	if spec.EscapeSyntax != nil {
		out.escapeSyntax = *spec.EscapeSyntax
	}
	return out
}

func markdownDepthToLevel(depth int) libricore.Level {
	switch depth {
	case 1:
		return libricore.LevelPart
	case 2:
		return libricore.LevelVolume
	case 3:
		return libricore.LevelChapter
	default:
		return libricore.LevelSection
	}
}

func extractNodeText(n ast.Node, src []byte) string {
	var sb strings.Builder
	_ = ast.Walk(n, func(cur ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		if t, ok := cur.(*ast.Text); ok {
			sb.Write(t.Segment.Value(src))
		}
		return ast.WalkContinue, nil
	})
	return sb.String()
}
