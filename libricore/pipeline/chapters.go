package pipeline

import (
	"bufio"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
	"uuid"

	"librikit/libricore"
	"librikit/libricore/textio"
)

// ChapterInput 描述受管书库中单个章节用于装配导出流水线的输入契约。
type ChapterInput struct {
	ID           string
	Kind         libricore.NodeKind
	Title        libricore.Title
	Level        libricore.Level
	HasTitleLine bool
	HeadingLine  string
	BodyPath     string // 可选：优先从磁盘文件流式读取正文
	BodyText     string // 可选：BodyPath 为空时直接使用内存文本
	RuleID       string
	Confidence   float64
}

// ChaptersInput 描述受管书籍预切片章节装配为标准 pipeline.Session 的输入参数。
type ChaptersInput struct {
	Name                string
	Format              libricore.Format
	Style               libricore.Style
	Encoding            libricore.Encoding
	Chapters            []ChapterInput
	OutputBaseDir       string   // 可选：OutputLocationBeside 模式使用的安全基础目录
	ProtectedInputPaths []string // 可选：防同源覆盖保护的外部原文件路径
	CacheDir            string
}

type assembledChapterMeta struct {
	input     ChapterInput
	startLine int
	endLine   int
	titleLine int
	runes     int
}

// InspectChapters 将已切片且可编辑的受管章节列表流式装配为临时规范化文档与精确目录会话，
// 供过滤、切分、命名、渲染预览与原子导出完整复用，且不再重跑章节识别或清洗。
func InspectChapters(ctx context.Context, in ChaptersInput) (*Session, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if len(in.Chapters) == 0 {
		return nil, libricore.NewError(libricore.CodePlanNoChapters, "no chapters to assemble")
	}
	format := in.Format
	if !format.Valid() {
		format = libricore.FormatTXT
	}
	style := in.Style
	if !style.Valid() {
		style = libricore.StyleFlat
	}

	cacheDir := strings.TrimSpace(in.CacheDir)
	if cacheDir == "" {
		cacheDir = os.TempDir()
	}
	if err := os.MkdirAll(cacheDir, 0o700); err != nil {
		return nil, libricore.WrapError(libricore.CodeTextIODecodeFailed, "prepare chapter assembly cache dir failed", err)
	}
	tempPath := filepath.Join(cacheDir, uuid.NewV7().String()+".book.txt")
	f, err := os.OpenFile(tempPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, libricore.WrapError(libricore.CodeTextIODecodeFailed, "create chapter assembly cache file failed", err)
	}
	cleanup := true
	defer func() {
		if cleanup {
			_ = f.Close()
			_ = os.Remove(tempPath)
		}
	}()

	bw := bufio.NewWriterSize(f, 64*1024)
	metas := make([]assembledChapterMeta, 0, len(in.Chapters))
	curLine := 0

	for _, ch := range in.Chapters {
		if err := ctx.Err(); err != nil {
			return nil, libricore.WrapError(libricore.CodeCanceled, "chapter assembly canceled", err)
		}
		meta, nextLine, err := writeChapterToBuffer(ctx, bw, ch, curLine)
		if err != nil {
			return nil, err
		}
		metas = append(metas, meta)
		curLine = nextLine
	}

	if err := bw.Flush(); err != nil {
		return nil, libricore.WrapError(libricore.CodeTextIODecodeFailed, "flush chapter assembly failed", err)
	}
	if err := f.Close(); err != nil {
		return nil, libricore.WrapError(libricore.CodeTextIODecodeFailed, "close chapter assembly failed", err)
	}

	enc := in.Encoding
	if strings.TrimSpace(enc.Charset) == "" {
		enc = libricore.Encoding{
			Charset:    textio.CharsetUTF8,
			Confidence: 1,
			Method:     libricore.EncodingMethodUTF8,
		}
	}
	doc, err := textio.OpenTempUTF8(ctx, tempPath, libricore.Source{
		Name:     strings.TrimSpace(in.Name),
		Format:   format,
		Encoding: enc,
	})
	if err != nil {
		return nil, err
	}
	cleanup = false

	nodes := make([]libricore.Node, 0, len(metas))
	for _, m := range metas {
		firstLn, ok1 := doc.Line(m.startLine)
		lastLn, ok2 := doc.Line(m.endLine)
		if !ok1 || !ok2 {
			_ = doc.Close()
			return nil, libricore.NewError(libricore.CodePlanNoChapters, "assembled chapter line out of bounds", "chapterId", m.input.ID)
		}
		title := m.input.Title
		title.Line = m.titleLine
		level := m.input.Level
		if (m.input.Kind == libricore.NodeHeading || m.input.Kind == libricore.NodeSpecial) && !level.Valid() {
			level = libricore.LevelChapter
		}
		nodes = append(nodes, libricore.Node{
			ID:          m.input.ID,
			Kind:        m.input.Kind,
			Title:       title,
			Level:       level,
			Range:       libricore.Range{StartLine: firstLn.Index, EndLine: lastLn.Index, Start: firstLn.Start, End: lastLn.End},
			Runes:       m.runes,
			RuleID:      m.input.RuleID,
			Confidence:  m.input.Confidence,
			Disposition: libricore.DispositionInclude,
		})
	}

	out := libricore.Outline{
		Content: libricore.Range{
			StartLine: nodes[0].Range.StartLine,
			EndLine:   nodes[len(nodes)-1].Range.EndLine,
			Start:     nodes[0].Range.Start,
			End:       nodes[len(nodes)-1].Range.End,
		},
		Nodes: nodes,
		Style: style,
	}
	if err := out.Validate(); err != nil {
		_ = doc.Close()
		return nil, err
	}

	return &Session{
		inputPaths:        append([]string(nil), in.ProtectedInputPaths...),
		outputBaseDir:     strings.TrimSpace(in.OutputBaseDir),
		predefinedOutline: true,
		cacheDir:          cacheDir,
		rawDoc:            doc,
		baseOutline:       out,
		outline:           out,
	}, nil
}

func writeChapterToBuffer(ctx context.Context, bw *bufio.Writer, ch ChapterInput, startLine int) (assembledChapterMeta, int, error) {
	curLine := startLine
	titleLine := -1
	runes := 0
	wroteLines := 0

	if ch.HasTitleLine {
		heading := sanitizeSingleLine(ch.HeadingLine)
		if heading == "" {
			heading = sanitizeSingleLine(ch.Title.Display)
		}
		if _, err := bw.WriteString(heading); err != nil {
			return assembledChapterMeta{}, startLine, err
		}
		if err := bw.WriteByte('\n'); err != nil {
			return assembledChapterMeta{}, startLine, err
		}
		titleLine = curLine
		curLine++
		wroteLines++
		runes += utf8.RuneCountInString(heading)
	}

	bodyLines, bodyRunes, err := streamChapterBody(ctx, bw, ch)
	if err != nil {
		return assembledChapterMeta{}, startLine, err
	}
	curLine += bodyLines
	wroteLines += bodyLines
	runes += bodyRunes

	// 保障每个章节至少拥有 1 行有效范围，避免空章节破坏目录连续性不变量。
	if wroteLines == 0 {
		if err := bw.WriteByte('\n'); err != nil {
			return assembledChapterMeta{}, startLine, err
		}
		curLine++
	}

	return assembledChapterMeta{
		input:     ch,
		startLine: startLine,
		endLine:   curLine - 1,
		titleLine: titleLine,
		runes:     runes,
	}, curLine, nil
}

func streamChapterBody(ctx context.Context, bw *bufio.Writer, ch ChapterInput) (int, int, error) {
	if strings.TrimSpace(ch.BodyPath) == "" {
		if ch.BodyText == "" {
			return 0, 0, nil
		}
		return streamLinesToBuffer(ctx, strings.NewReader(ch.BodyText), bw)
	}
	f, err := os.Open(ch.BodyPath)
	if err != nil {
		return 0, 0, libricore.WrapError(libricore.CodeInputNotFound, "open chapter body failed", err)
	}
	defer func() { _ = f.Close() }()
	return streamLinesToBuffer(ctx, f, bw)
}

func streamLinesToBuffer(ctx context.Context, r io.Reader, bw *bufio.Writer) (int, int, error) {
	br := bufio.NewReaderSize(r, 64*1024)
	lines := 0
	runes := 0
	iter := 0
	endedWithLF := false
	for {
		if iter%256 == 0 && ctx.Err() != nil {
			return lines, runes, libricore.WrapError(libricore.CodeCanceled, "chapter body read canceled", ctx.Err())
		}
		iter++
		chunk, err := br.ReadString('\n')
		if err != nil && err != io.EOF {
			return lines, runes, libricore.WrapError(libricore.CodeTextIODecodeFailed, "read chapter body failed", err)
		}
		if chunk != "" {
			hasLF := strings.HasSuffix(chunk, "\n")
			if hasLF {
				chunk = chunk[:len(chunk)-1]
				chunk = strings.TrimSuffix(chunk, "\r")
			}
			if !strings.ContainsRune(chunk, '\r') {
				if _, wErr := bw.WriteString(chunk); wErr != nil {
					return lines, runes, wErr
				}
				if wErr := bw.WriteByte('\n'); wErr != nil {
					return lines, runes, wErr
				}
				lines++
				runes += utf8.RuneCountInString(chunk)
			} else {
				for part := range strings.SplitSeq(chunk, "\r") {
					if _, wErr := bw.WriteString(part); wErr != nil {
						return lines, runes, wErr
					}
					if wErr := bw.WriteByte('\n'); wErr != nil {
						return lines, runes, wErr
					}
					lines++
					runes += utf8.RuneCountInString(part)
				}
			}
			endedWithLF = hasLF
		}
		if err == io.EOF {
			if endedWithLF {
				if wErr := bw.WriteByte('\n'); wErr != nil {
					return lines, runes, wErr
				}
				lines++
			}
			return lines, runes, nil
		}
	}
}

func sanitizeSingleLine(s string) string {
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return strings.TrimSpace(s)
}
