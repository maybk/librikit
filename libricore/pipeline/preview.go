package pipeline

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"strings"
	"unicode/utf8"

	"librikit/libricore"
	"librikit/libricore/clean"
	"librikit/libricore/codec"
	"librikit/libricore/outline"
	"librikit/libricore/outline/builtin"
	"librikit/libricore/textio"
)

// MaxOutputPreviewBytes 是单次输出文件实时渲染预览的最大字节上限（128 KB）。
const MaxOutputPreviewBytes = 128 * 1024

var errPreviewLimitReached = errors.New("output preview byte limit reached")

// OutputPreviewResult 返回单个待输出文件经完整流水线（清洗/校对/过滤/切分/渲染）生成的前段内容与元数据。
type OutputPreviewResult struct {
	FileIndex    int    `json:"fileIndex"`
	FileName     string `json:"fileName"`
	IsTOC        bool   `json:"isToc,omitempty"`
	Format       string `json:"format"`
	Encoding     string `json:"encoding"`
	LineEnding   string `json:"lineEnding"`
	Text         string `json:"text"`
	Truncated    bool   `json:"truncated"`
	EstimatedLen int64  `json:"estimatedLen"`
	Chapters     int    `json:"chapters"`
	FirstTitle   string `json:"firstTitle,omitempty"`
	LastTitle    string `json:"lastTitle,omitempty"`
}

// ReadRange 按需读取指定区间正文（最多 maxBytes 字节，UTF-8 安全截断），供工作台原文预览懒加载。
func (s *Session) ReadRange(r libricore.Range, maxBytes int) (string, bool, error) {
	s.mu.Lock()
	if s.closed || s.rawDoc == nil {
		s.mu.Unlock()
		return "", false, libricore.NewError(libricore.CodeInputEmpty, "session is closed")
	}
	doc := s.rawDoc
	s.mu.Unlock()
	return doc.ReadRange(r, maxBytes)
}

// ReadWindow 按整行边界分页读取有界区间正文，供工作台大章节窗口翻页与任意行跳转使用。
func (s *Session) ReadWindow(r libricore.Range, fromLine, maxLines, maxBytes int) (textio.WindowResult, error) {
	s.mu.Lock()
	if s.closed || s.rawDoc == nil {
		s.mu.Unlock()
		return textio.WindowResult{}, libricore.NewError(libricore.CodeInputEmpty, "session is closed")
	}
	doc := s.rawDoc
	s.mu.Unlock()
	return doc.ReadWindow(r, fromLine, maxLines, maxBytes)
}

// PreviewOutput 复用正式渲染器（TXT / Markdown）实时预览指定计划文件的渲染文本，不执行写盘。
// 返回文本统一规范化为 UTF-8 LF 以便前端展示，并在元信息中标注实际导出编码与换行符。
func (s *Session) PreviewOutput(
	ctx context.Context,
	recipe libricore.Recipe,
	edits libricore.Dispositions,
	extraRules []builtin.RuleDef,
	fileIndex int,
	isTOC bool,
	maxBytes int,
) (OutputPreviewResult, error) {
	if maxBytes <= 0 || maxBytes > MaxOutputPreviewBytes {
		maxBytes = MaxOutputPreviewBytes
	}
	prep, err := s.prepareExecution(ctx, recipe, edits, extraRules, nil)
	if err != nil {
		return OutputPreviewResult{}, err
	}
	defer prep.close()

	targetEncoding := prep.recipe.Output.Encoding
	if strings.TrimSpace(targetEncoding) == "" {
		targetEncoding = textio.CharsetUTF8
	}
	targetEOL := libricore.LineEndingLF
	if codec.ResolveLineEnding(prep.recipe.Output.LineEnding) == "\r\n" {
		targetEOL = libricore.LineEndingCRLF
	}

	if isTOC {
		if prep.tocFileName == "" {
			return OutputPreviewResult{}, libricore.NewError(libricore.CodeRecipeInvalid, "separate TOC file is not enabled")
		}
		text, truncated := truncateUTF8Preview(prep.separateTOC, maxBytes)
		return OutputPreviewResult{
			FileIndex:    0,
			FileName:     prep.tocFileName,
			IsTOC:        true,
			Format:       string(prep.recipe.Output.Format),
			Encoding:     targetEncoding,
			LineEnding:   targetEOL,
			Text:         normalizePreviewEOL(text),
			Truncated:    truncated,
			EstimatedLen: int64(len(prep.separateTOC)),
		}, nil
	}

	segPos := -1
	for i, seg := range prep.segInputs {
		if seg.Index == fileIndex {
			segPos = i
			break
		}
	}
	if segPos < 0 {
		return OutputPreviewResult{}, libricore.NewError(libricore.CodeRecipeInvalid, "planned output file not found")
	}

	seg := prep.segInputs[segPos]
	planned := prep.preview.Files[segPos]

	// 预览输出固定渲染为无 BOM 的 UTF-8，避免 GB18030 / UTF-16LE 原始字节被当作 UTF-8 显示为乱码。
	previewOut := prep.recipe.Output
	previewOut.Encoding = textio.CharsetUTF8

	lw := &limitedPreviewWriter{limit: maxBytes}
	writeErr := prep.writer.Write(ctx, lw, prep.doc, seg, prep.bookMeta, codec.WriteOptions{
		Output: previewOut,
	})
	if writeErr != nil && !errors.Is(writeErr, errPreviewLimitReached) {
		return OutputPreviewResult{}, writeErr
	}

	raw := lw.validUTF8String()
	return OutputPreviewResult{
		FileIndex:    planned.Index,
		FileName:     planned.FileName,
		Format:       string(prep.recipe.Output.Format),
		Encoding:     targetEncoding,
		LineEnding:   targetEOL,
		Text:         normalizePreviewEOL(raw),
		Truncated:    lw.truncated,
		EstimatedLen: planned.EstimatedLen,
		Chapters:     planned.Chapters,
		FirstTitle:   planned.FirstTitle,
		LastTitle:    planned.LastTitle,
	}, nil
}

// ensureCleanDocLocked 需在持有 s.cleanMu 时调用；按 cleanSpecKey 命中或构建清洗缓存文档。
func (s *Session) ensureCleanDocLocked(ctx context.Context, spec libricore.CleanSpec) (*textio.Document, []int, bool, error) {
	key := MarshalCleanSpecKey(spec)

	s.mu.Lock()
	if s.closed || s.rawDoc == nil {
		s.mu.Unlock()
		return nil, nil, false, libricore.NewError(libricore.CodeInputEmpty, "session is closed")
	}
	rawDoc := s.rawDoc
	cacheDir := s.cacheDir
	if key != "" && s.cleanSpecKey == key {
		cached := s.cleanDoc
		originLines := s.cleanOriginLines
		s.mu.Unlock()
		if cached == nil {
			return rawDoc, nil, false, nil
		}
		return cached, originLines, true, nil
	}
	s.mu.Unlock()

	cleaned, rep, originLines, err := clean.ApplyMapped(ctx, rawDoc, spec, cacheDir, clean.Options{
		IsHeadingCandidate: func(line string) bool { return outline.IsCandidateLine(line, outline.DefaultMaxTitleRunes) },
	})
	if err != nil {
		return nil, nil, false, err
	}

	s.mu.Lock()
	if s.closed || s.rawDoc != rawDoc {
		s.mu.Unlock()
		if cleaned != nil && cleaned != rawDoc {
			_ = cleaned.Close()
		}
		return nil, nil, false, libricore.NewError(libricore.CodeCanceled, "session changed during clean")
	}
	oldClean := s.cleanDoc
	if !rep.Changed || cleaned == rawDoc {
		s.resetCleanCacheLocked()
		s.cleanSpecKey = key
		s.mu.Unlock()
		if oldClean != nil && oldClean != rawDoc {
			_ = oldClean.Close()
		}
		return rawDoc, nil, false, nil
	}
	s.resetCleanCacheLocked()
	s.cleanDoc = cleaned
	s.cleanSpecKey = key
	s.cleanOriginLines = originLines
	s.mu.Unlock()

	if oldClean != nil && oldClean != rawDoc && oldClean != cleaned {
		_ = oldClean.Close()
	}
	return cleaned, originLines, true, nil
}

// mapManualSplitsToClean 使用清洗阶段产出的单调原始行号映射表，将手工拆点 O(log N) 精确映射到清洗后行号。
func mapManualSplitsToClean(originLines []int, splits []libricore.ManualSplit) []libricore.ManualSplit {
	if len(splits) == 0 || len(originLines) == 0 {
		return splits
	}
	mapped := make([]libricore.ManualSplit, 0, len(splits))
	for _, sp := range splits {
		idx, found := slices.BinarySearch(originLines, sp.Line)
		if !found {
			continue
		}
		next := sp
		next.Line = idx
		mapped = append(mapped, next)
	}
	return mapped
}

type limitedPreviewWriter struct {
	buf       bytes.Buffer
	limit     int
	truncated bool
}

func (w *limitedPreviewWriter) Write(p []byte) (int, error) {
	if w.limit <= 0 {
		return w.buf.Write(p)
	}
	remain := w.limit - w.buf.Len()
	if remain <= 0 {
		w.truncated = true
		return 0, errPreviewLimitReached
	}
	if len(p) > remain {
		_, _ = w.buf.Write(p[:remain])
		w.truncated = true
		return remain, errPreviewLimitReached
	}
	return w.buf.Write(p)
}

func (w *limitedPreviewWriter) validUTF8String() string {
	b := w.buf.Bytes()
	if !w.truncated || len(b) == 0 {
		return string(b)
	}
	return string(trimTrailingIncompleteUTF8(b))
}

func trimTrailingIncompleteUTF8(b []byte) []byte {
	n := len(b)
	if n == 0 {
		return b
	}
	limit := min(n, utf8.UTFMax)
	for i := 1; i <= limit; i++ {
		if utf8.RuneStart(b[n-i]) {
			if !utf8.FullRune(b[n-i:]) {
				return b[:n-i]
			}
			return b
		}
	}
	return b
}

func truncateUTF8Preview(s string, maxBytes int) (string, bool) {
	if maxBytes <= 0 || len(s) <= maxBytes {
		return s, false
	}
	return string(trimTrailingIncompleteUTF8([]byte(s[:maxBytes]))), true
}

func normalizePreviewEOL(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\r", "\n")
}
