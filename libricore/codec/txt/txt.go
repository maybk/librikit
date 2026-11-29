// Package txt 实现纯文本（TXT）格式的 Reader 与 Writer。
package txt

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strings"

	"golang.org/x/text/transform"

	"librikit/libricore"
	"librikit/libricore/codec"
	"librikit/libricore/textio"
)

func init() {
	c := Codec{}
	codec.Register(c, c)
}

// Codec 同时实现 TXT 的读取与渲染写入。
type Codec struct{}

func (Codec) Format() libricore.Format { return libricore.FormatTXT }
func (Codec) Extension() string        { return ".txt" }

// Open 通过 textio 原地打开或流式转码 TXT 文件。
func (Codec) Open(ctx context.Context, path string, opt codec.ReadOptions) (codec.Stream, error) {
	doc, err := textio.Open(ctx, path, textio.OpenOptions{
		Encoding: opt.Encoding,
		CacheDir: opt.CacheDir,
		MaxBytes: opt.MaxBytes,
		Format:   libricore.FormatTXT,
	})
	if err != nil {
		return codec.Stream{}, err
	}
	return codec.Stream{Document: doc}, nil
}

// Write 将单个输出段渲染为指定编码、换行符与标题样式的 TXT 字节流。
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

	eol := codec.ResolveLineEnding(opt.Output.LineEnding)
	headingStyle := libricore.TXTHeadingKeep
	chapterBlanks := 1
	if opt.Output.TXT != nil {
		if opt.Output.TXT.HeadingStyle != "" {
			headingStyle = opt.Output.TXT.HeadingStyle
		}
		chapterBlanks = opt.Output.TXT.ChapterBlankLines
	}

	// 快速直出路径：源为 TXT 且保留原标题时，直接逐区间流式拷贝。
	stripMD := book.SourceFormat == libricore.FormatMarkdown
	if !stripMD && headingStyle == libricore.TXTHeadingKeep {
		for _, r := range seg.Ranges {
			if _, err := doc.CopyRange(ctx, bw, r, eolName(eol)); err != nil {
				return err
			}
		}
		return bw.Flush()
	}

	headingByLine := make(map[int]codec.HeadingRef, len(seg.Headings))
	for _, h := range seg.Headings {
		if h.Title.Line >= 0 {
			headingByLine[h.Title.Line] = h
		}
	}

	reader, err := doc.OpenReader()
	if err != nil {
		return err
	}
	defer func() { _ = reader.Close() }()

	chapterSeq := 0
	wroteAny := false
	for _, r := range seg.Ranges {
		for lineNo := r.StartLine; lineNo <= r.EndLine; lineNo++ {
			if lineNo%4096 == 0 {
				if err := ctx.Err(); err != nil {
					return libricore.WrapError(libricore.CodeCanceled, "txt render canceled", err)
				}
			}
			ln, ok := doc.Line(lineNo)
			if !ok {
				break
			}
			segStart := max(ln.Start, r.Start)
			segEnd := min(ln.ContentEnd, r.End)
			var lineStr string
			if segEnd > segStart {
				buf := make([]byte, segEnd-segStart)
				if rErr := textio.ReadIndexedAt(reader, buf, segStart); rErr != nil {
					return rErr
				}
				lineStr = string(buf)
			}

			if h, isHeading := headingByLine[lineNo]; isHeading && segStart == ln.Start && segEnd == ln.ContentEnd {
				if wroteAny && chapterBlanks > 0 && headingStyle != libricore.TXTHeadingKeep {
					for range chapterBlanks {
						if _, err := bw.WriteString(eol); err != nil {
							return err
						}
					}
				}
				chapterSeq++
				lineStr = formatTXTHeading(lineStr, h, headingStyle, chapterSeq, stripMD)
			} else if stripMD {
				lineStr = stripMarkdownInline(lineStr)
			}

			if lineStr != "" {
				if _, err := bw.WriteString(lineStr); err != nil {
					return err
				}
				wroteAny = true
			}
			if (ln.HasLF || ln.HasCR) && r.End >= ln.End {
				if _, err := bw.WriteString(eol); err != nil {
					return err
				}
			}
		}
	}
	return bw.Flush()
}

func formatTXTHeading(raw string, h codec.HeadingRef, style string, seq int, stripMD bool) string {
	switch style {
	case libricore.TXTHeadingDisplay:
		return h.Title.Display
	case libricore.TXTHeadingNumbered:
		if h.Kind == libricore.NodeHeading && h.Level == libricore.LevelChapter {
			num := seq
			if h.Title.Ordinal != nil && *h.Title.Ordinal > 0 {
				num = *h.Title.Ordinal
			}
			return fmt.Sprintf("第%d章 %s", num, stripLeadingChapterTag(h.Title.Display))
		}
		return h.Title.Display
	default:
		if stripMD {
			return h.Title.Display
		}
		return raw
	}
}

func stripLeadingChapterTag(display string) string {
	trimmed := strings.TrimSpace(display)
	if idx := strings.IndexAny(trimmed, " \t　:：、"); idx > 0 && strings.HasPrefix(trimmed, "第") {
		rest := strings.TrimSpace(trimmed[idx+1:])
		if rest != "" {
			return rest
		}
	}
	return trimmed
}

// stripMarkdownInline 在 Markdown -> TXT 导出时轻量去除常见行内语法标记，保留纯文字。
func stripMarkdownInline(line string) string {
	trimmed := strings.TrimLeft(line, " \t")
	if strings.HasPrefix(trimmed, "#") {
		s := strings.TrimLeft(trimmed, "#")
		if strings.HasPrefix(s, " ") || strings.HasPrefix(s, "\t") {
			return strings.TrimSpace(s)
		}
	}
	// 去除成对粗体/斜体/行内代码标记并展开 [text](url) -> text。
	out := expandMarkdownLinks(line)
	out = strings.ReplaceAll(out, "**", "")
	out = strings.ReplaceAll(out, "__", "")
	out = strings.ReplaceAll(out, "`", "")
	return out
}

func expandMarkdownLinks(s string) string {
	var sb strings.Builder
	for i := 0; i < len(s); {
		open := strings.IndexByte(s[i:], '[')
		if open < 0 {
			sb.WriteString(s[i:])
			break
		}
		sb.WriteString(s[i : i+open])
		lb := i + open
		rbRel := strings.IndexByte(s[lb+1:], ']')
		if rbRel < 0 {
			sb.WriteString(s[lb:])
			break
		}
		rb := lb + 1 + rbRel
		if rb+1 < len(s) && s[rb+1] == '(' {
			rpRel := strings.IndexByte(s[rb+2:], ')')
			if rpRel >= 0 {
				sb.WriteString(s[lb+1 : rb])
				i = rb + 2 + rpRel + 1
				continue
			}
		}
		sb.WriteString(s[lb : rb+1])
		i = rb + 1
	}
	return sb.String()
}

func eolName(eol string) string {
	if eol == "\r\n" {
		return libricore.LineEndingCRLF
	}
	return libricore.LineEndingLF
}
