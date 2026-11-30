package pipeline

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"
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
	BodyBytes    int64  // 可选：LF 规范化正文文件的字节数（配合 HasMetadata 启用零 I/O 规划快路径）
	BodyLines    int    // 可选：LF 规范化正文文件的行数（配合 HasMetadata 启用零 I/O 规划快路径）
	Runes        int    // 可选：章节总字数
	HasMetadata  bool   // 为 true 表示 BodyBytes/BodyLines 与磁盘规范化正文一致，可免装配计算规划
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
	info, err := os.Lstat(ch.BodyPath)
	if err != nil {
		return 0, 0, libricore.WrapError(libricore.CodeInputNotFound, "stat chapter body failed", err)
	}
	if !info.Mode().IsRegular() {
		return 0, 0, libricore.NewError(libricore.CodeInputNotFound, "chapter body must be a regular file", "chapterId", ch.ID)
	}
	f, err := os.Open(ch.BodyPath)
	if err != nil {
		return 0, 0, libricore.WrapError(libricore.CodeInputNotFound, "open chapter body failed", err)
	}
	defer func() { _ = f.Close() }()
	return streamLinesToBuffer(ctx, f, bw)
}

const maxPureContainerProbeBytes = 4096

// buildMetadataOutline 依据受管章节元数据精确推导与 InspectChapters 完全一致的虚拟文档目录与字节/行区间，
// 避免仅做切分规划预览时打开数千个章节文件并落盘临时 .book.txt。
func buildMetadataOutline(ctx context.Context, in ChaptersInput) (libricore.Outline, map[string]bool, bool, error) {
	if len(in.Chapters) == 0 {
		return libricore.Outline{}, nil, false, libricore.NewError(libricore.CodePlanNoChapters, "no chapters to assemble")
	}
	style := in.Style
	if !style.Valid() {
		style = libricore.StyleFlat
	}

	nodes := make([]libricore.Node, 0, len(in.Chapters))
	var pureContainers map[string]bool
	curLine := 0
	var curByte int64

	for i, ch := range in.Chapters {
		if i%512 == 0 && ctx.Err() != nil {
			return libricore.Outline{}, nil, false, libricore.WrapError(libricore.CodeCanceled, "chapter metadata planning canceled", ctx.Err())
		}
		if !ch.HasMetadata || ch.BodyBytes < 0 || (ch.BodyBytes > 0 && ch.BodyLines <= 0) {
			return libricore.Outline{}, nil, false, nil
		}

		startLine := curLine
		startByte := curByte
		titleLine := -1
		wroteLines := 0

		if ch.HasTitleLine {
			heading := sanitizeSingleLine(ch.HeadingLine)
			if heading == "" {
				heading = sanitizeSingleLine(ch.Title.Display)
			}
			titleLine = curLine
			curLine++
			curByte += int64(len(heading) + 1)
			wroteLines++
		}

		if ch.BodyBytes > 0 {
			curLine += ch.BodyLines
			curByte += ch.BodyBytes + 1
			wroteLines += ch.BodyLines
		}

		if wroteLines == 0 {
			curLine++
			curByte++
		}

		title := ch.Title
		title.Line = titleLine
		level := ch.Level
		if (ch.Kind == libricore.NodeHeading || ch.Kind == libricore.NodeSpecial) && !level.Valid() {
			level = libricore.LevelChapter
		}

		if ch.Kind == libricore.NodeHeading && (level == libricore.LevelPart || level == libricore.LevelVolume) {
			isPure, resolved, probeErr := isMetadataChapterBodyBlank(ch)
			if probeErr != nil {
				return libricore.Outline{}, nil, false, probeErr
			}
			if !resolved {
				return libricore.Outline{}, nil, false, nil
			}
			if isPure {
				if pureContainers == nil {
					pureContainers = make(map[string]bool)
				}
				pureContainers[ch.ID] = true
			}
		}

		nodes = append(nodes, libricore.Node{
			ID:          ch.ID,
			Kind:        ch.Kind,
			Title:       title,
			Level:       level,
			Range:       libricore.Range{StartLine: startLine, EndLine: curLine - 1, Start: startByte, End: curByte},
			Runes:       ch.Runes,
			RuleID:      ch.RuleID,
			Confidence:  ch.Confidence,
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
		return libricore.Outline{}, nil, false, err
	}
	return out, pureContainers, true, nil
}

// isMetadataChapterBodyBlank 仅对极少量的部/卷标题节点探测正文是否全空白，确保纯容器判定与全文装配完全一致。
func isMetadataChapterBodyBlank(ch ChapterInput) (isBlank bool, resolved bool, err error) {
	if ch.BodyBytes == 0 {
		return true, true, nil
	}
	if strings.TrimSpace(ch.BodyPath) == "" {
		return strings.TrimSpace(ch.BodyText) == "", true, nil
	}
	info, statErr := os.Lstat(ch.BodyPath)
	if statErr != nil {
		return false, false, libricore.WrapError(libricore.CodeInputNotFound, "stat container body failed", statErr)
	}
	if !info.Mode().IsRegular() {
		return false, false, libricore.NewError(libricore.CodeInputNotFound, "container body must be a regular file", "chapterId", ch.ID)
	}
	f, openErr := os.Open(ch.BodyPath)
	if openErr != nil {
		return false, false, libricore.WrapError(libricore.CodeInputNotFound, "open container body failed", openErr)
	}
	defer func() { _ = f.Close() }()

	var probe [maxPureContainerProbeBytes]byte
	n, readErr := io.ReadFull(f, probe[:])
	if readErr != nil && !errors.Is(readErr, io.EOF) && !errors.Is(readErr, io.ErrUnexpectedEOF) {
		return false, false, libricore.WrapError(libricore.CodeTextIODecodeFailed, "read container body failed", readErr)
	}
	if hasNonSpaceUTF8(probe[:n]) {
		return false, true, nil
	}
	if info.Size() <= int64(n) {
		return true, true, nil
	}
	return false, false, nil
}

func hasNonSpaceUTF8(data []byte) bool {
	for len(data) > 0 {
		r, size := utf8.DecodeRune(data)
		if !unicode.IsSpace(r) {
			return true
		}
		data = data[size:]
	}
	return false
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
