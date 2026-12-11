// Package pipeline 是 libricore 的唯一编排包，按固定顺序串联读入、规范化、清洗、识别、校对、过滤、切分、渲染与原子发布。
package pipeline

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"librikit/libricore"
	"librikit/libricore/clean"
	"librikit/libricore/codec"
	_ "librikit/libricore/codec/txt" // 注册内置 TXT 读写器
	"librikit/libricore/outline"
	"librikit/libricore/outline/builtin"
	"librikit/libricore/publish"
	"librikit/libricore/textio"
)

// ProgressStage 标识流水线执行阶段（进度按阶段单调推进）。
type ProgressStage string

const (
	StageLoad      ProgressStage = "load"
	StageClean     ProgressStage = "clean"
	StageRecognize ProgressStage = "recognize"
	StagePlan      ProgressStage = "plan"
	StageWrite     ProgressStage = "write"
)

// ProgressEvent 描述单次进度回调载荷。
type ProgressEvent struct {
	Stage    ProgressStage
	Progress int // 0..100
}

// ProgressFn 是调用方可选传入的进度回调。
type ProgressFn func(ProgressEvent)

// Session 持有规范化文档、原生标题提示、自动识别基线与手工切分投影，支持反复实时预览与最终执行；调用方必须 Close。
type Session struct {
	mu                sync.Mutex
	cleanMu           sync.Mutex // 串行化预览/执行期的清洗缓存构建与读取，避免与 SetEncoding/Close 竞态释放
	inputPaths        []string
	inputVersions     []textio.SourceVersion
	outputBaseDir     string
	predefinedOutline bool
	cacheDir          string
	rawDoc            *textio.Document
	cleanDoc          *textio.Document
	cleanSpecKey      string
	cleanOriginLines  []int
	cleanHints        []outline.HeadingHint
	cleanHintsValid   bool
	cleanRecog        recognitionSnapshot
	cleanBaseOutline  libricore.Outline
	cleanOutlineValid bool
	hints             []outline.HeadingHint
	baseOutline       libricore.Outline
	recognition       recognitionSnapshot
	manualSplits      []libricore.ManualSplit
	outline           libricore.Outline
	closed            bool
}

// Source 返回文档来源元数据。
func (s *Session) Source() libricore.Source {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.rawDoc == nil {
		return libricore.Source{}
	}
	return s.rawDoc.Source()
}

// Stats 返回文档统计信息。
func (s *Session) Stats() libricore.DocumentStats {
	s.mu.Lock()
	defer s.mu.Unlock()
	doc := s.rawDoc
	if doc == nil {
		return libricore.DocumentStats{}
	}
	chapters := 0
	for _, n := range s.outline.Nodes {
		if n.Kind == libricore.NodeHeading || n.Kind == libricore.NodeSpecial || n.Kind == libricore.NodeFullText {
			chapters++
		}
	}
	return libricore.DocumentStats{
		Runes:    doc.TotalRunes(),
		Lines:    doc.LineCount(),
		Bytes:    doc.NormalizedBytes(),
		Chapters: chapters,
	}
}

// Outline 返回当前识别目录树（含已重放的手工切分点）。
func (s *Session) Outline() libricore.Outline {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.outline
}

// ManualSplits 返回当前会话已应用的手工切分点副本。
func (s *Session) ManualSplits() []libricore.ManualSplit {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.manualSplits)
}

// ApplyManualSplits 在自动识别基线上确定性重放手工切分点并更新当前目录。
func (s *Session) ApplyManualSplits(splits []libricore.ManualSplit) (libricore.Outline, error) {
	s.mu.Lock()
	if s.closed || s.rawDoc == nil {
		s.mu.Unlock()
		return libricore.Outline{}, libricore.NewError(libricore.CodeInputEmpty, "session is closed")
	}
	doc := s.rawDoc
	base := s.baseOutline
	customRule := s.recognition.spec.Custom
	s.mu.Unlock()

	projected, err := outline.ApplyManualSplits(doc, base, splits)
	if err != nil {
		return libricore.Outline{}, err
	}
	if err := enrichOutlineDiagnostics(context.Background(), doc, customRule, &projected); err != nil {
		return libricore.Outline{}, err
	}
	canonical := canonicalManualSplits(splits)

	s.mu.Lock()
	if s.closed || s.rawDoc != doc {
		s.mu.Unlock()
		return libricore.Outline{}, libricore.NewError(libricore.CodeCanceled, "session state changed during manual split")
	}
	s.manualSplits = canonical
	s.outline = projected
	s.mu.Unlock()
	return projected, nil
}

// Diagnostics 汇总编码诊断与章节识别诊断。
func (s *Session) Diagnostics() []libricore.Diagnostic {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []libricore.Diagnostic
	if s.rawDoc != nil {
		out = append(out, s.rawDoc.Diagnostics()...)
	}
	out = append(out, s.outline.Diagnostics...)
	return out
}

// SetEncoding 手动切换源文件编码并重新构建索引与识别结果（合并会话不支持切换单源编码）。
func (s *Session) SetEncoding(
	ctx context.Context,
	charset string,
	spec libricore.RecognitionSpec,
	extraRules []builtin.RuleDef,
) (libricore.Outline, error) {
	s.mu.Lock()
	if s.closed || s.rawDoc == nil {
		s.mu.Unlock()
		return libricore.Outline{}, libricore.NewError(libricore.CodeInputEmpty, "session is closed")
	}
	rawDoc := s.rawDoc
	srcPath := rawDoc.Source().Path
	format := rawDoc.Source().Format
	cacheDir := s.cacheDir
	keptSplits := slices.Clone(s.manualSplits)
	s.mu.Unlock()

	if srcPath == "" {
		return libricore.Outline{}, libricore.NewError(libricore.CodeRecipeInvalid, "cannot override encoding on merged session")
	}
	reader, ok := codec.LookupReader(format)
	if !ok {
		return libricore.Outline{}, libricore.NewError(libricore.CodeRecipeInvalid, "no codec reader registered")
	}
	if err := rawDoc.CheckSource(); err != nil {
		return libricore.Outline{}, err
	}
	versions, err := textio.CaptureSourceVersions([]string{srcPath})
	if err != nil {
		return libricore.Outline{}, err
	}
	stream, err := reader.Open(ctx, srcPath, codec.ReadOptions{
		Encoding: charset,
		CacheDir: cacheDir,
	})
	if err != nil {
		return libricore.Outline{}, err
	}
	hints := convertHeadingHints(stream.HeadingHints)
	out, err := outline.Recognize(ctx, stream.Document, spec, outline.RecognizeOptions{
		ExtraRules:   extraRules,
		HeadingHints: hints,
	})
	if err != nil {
		_ = stream.Document.Close()
		return libricore.Outline{}, err
	}

	// 锁外重放手工切分点，避免在持有 s.mu 时执行磁盘 I/O。
	projected := out
	if len(keptSplits) > 0 {
		if nextOut, spErr := outline.ApplyManualSplits(stream.Document, out, keptSplits); spErr == nil {
			projected = nextOut
		} else {
			keptSplits = nil
		}
	}
	if err := enrichOutlineDiagnostics(ctx, stream.Document, spec.Custom, &projected); err != nil {
		_ = stream.Document.Close()
		return libricore.Outline{}, err
	}

	if err := textio.CheckSourceVersions(versions); err != nil {
		_ = stream.Document.Close()
		return libricore.Outline{}, err
	}
	s.cleanMu.Lock()
	s.mu.Lock()
	if ctx != nil && ctx.Err() != nil {
		s.mu.Unlock()
		s.cleanMu.Unlock()
		_ = stream.Document.Close()
		return libricore.Outline{}, libricore.WrapError(libricore.CodeCanceled, "encoding override canceled", ctx.Err())
	}
	if s.closed {
		s.mu.Unlock()
		s.cleanMu.Unlock()
		_ = stream.Document.Close()
		return libricore.Outline{}, libricore.NewError(libricore.CodeInputEmpty, "session is closed")
	}
	oldRaw := s.rawDoc
	oldClean := s.cleanDoc
	s.rawDoc = stream.Document
	s.inputVersions = versions
	s.resetCleanCacheLocked()
	s.hints = hints
	s.baseOutline = out
	s.recognition = captureRecognition(spec, extraRules)
	s.manualSplits = keptSplits
	s.outline = projected
	s.mu.Unlock()

	if oldClean != nil && oldClean != oldRaw {
		_ = oldClean.Close()
	}
	if oldRaw != nil {
		_ = oldRaw.Close()
	}
	s.cleanMu.Unlock()
	return projected, nil
}

// Recognize 复用当前文档行索引重新执行章节识别，并自动重放已有的有效手工切分点。
func (s *Session) Recognize(
	ctx context.Context,
	spec libricore.RecognitionSpec,
	extraRules []builtin.RuleDef,
) (libricore.Outline, error) {
	s.mu.Lock()
	if s.closed || s.rawDoc == nil {
		s.mu.Unlock()
		return libricore.Outline{}, libricore.NewError(libricore.CodeInputEmpty, "session is closed")
	}
	doc := s.rawDoc
	hints := s.hints
	splits := slices.Clone(s.manualSplits)
	s.mu.Unlock()

	out, err := outline.Recognize(ctx, doc, spec, outline.RecognizeOptions{
		ExtraRules:   extraRules,
		HeadingHints: hints,
	})
	if err != nil {
		return libricore.Outline{}, err
	}
	projected := out
	if len(splits) > 0 {
		if nextOut, spErr := outline.ApplyManualSplits(doc, out, splits); spErr == nil {
			projected = nextOut
		}
	}
	if err := enrichOutlineDiagnostics(ctx, doc, spec.Custom, &projected); err != nil {
		return libricore.Outline{}, err
	}
	s.mu.Lock()
	if ctx != nil && ctx.Err() != nil {
		s.mu.Unlock()
		return libricore.Outline{}, libricore.WrapError(libricore.CodeCanceled, "recognition canceled", ctx.Err())
	}
	if s.closed || s.rawDoc != doc {
		s.mu.Unlock()
		return libricore.Outline{}, libricore.NewError(libricore.CodeCanceled, "session state changed during recognize")
	}
	s.baseOutline = out
	s.recognition = captureRecognition(spec, extraRules)
	s.outline = projected
	s.mu.Unlock()
	return projected, nil
}

// PreviewClean 在不修改磁盘的前提下统计清洗命中与前后对比样本。
func (s *Session) PreviewClean(ctx context.Context, spec libricore.CleanSpec, fullScan bool) (clean.Report, error) {
	s.mu.Lock()
	if s.closed || s.rawDoc == nil {
		s.mu.Unlock()
		return clean.Report{}, libricore.NewError(libricore.CodeInputEmpty, "session is closed")
	}
	doc := s.rawDoc
	s.mu.Unlock()

	return clean.Preview(ctx, doc, spec, clean.Options{
		IsHeadingCandidate: func(line string) bool { return outline.IsCandidateLine(line, outline.DefaultMaxTitleRunes) },
		FullScan:           fullScan,
	})
}

// Close 释放会话关联的全部缓存文件（永不删除用户源文件）。
func (s *Session) Close() error {
	if s == nil {
		return nil
	}
	s.cleanMu.Lock()
	defer s.cleanMu.Unlock()

	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil
	}
	s.closed = true
	rawDoc := s.rawDoc
	cleanDoc := s.cleanDoc
	s.rawDoc = nil
	s.resetCleanCacheLocked()
	s.mu.Unlock()

	var firstErr error
	if cleanDoc != nil && cleanDoc != rawDoc {
		if err := cleanDoc.Close(); err != nil {
			firstErr = err
		}
	}
	if rawDoc != nil {
		if err := rawDoc.Close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func canonicalManualSplits(splits []libricore.ManualSplit) []libricore.ManualSplit {
	if len(splits) == 0 {
		return nil
	}
	byLine := make(map[int]libricore.ManualSplit, len(splits))
	for _, sp := range splits {
		if sp.Line < 0 {
			continue
		}
		lvl := sp.Level
		if !lvl.Valid() {
			lvl = libricore.LevelChapter
		}
		byLine[sp.Line] = libricore.ManualSplit{
			Line:  sp.Line,
			Title: strings.TrimSpace(sp.Title),
			Level: lvl,
		}
	}
	out := make([]libricore.ManualSplit, 0, len(byLine))
	for _, sp := range byLine {
		out = append(out, sp)
	}
	slices.SortFunc(out, func(a, b libricore.ManualSplit) int { return a.Line - b.Line })
	return out
}

func inferFormatByPath(path string) libricore.Format {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".md", ".markdown":
		return libricore.FormatMarkdown
	default:
		return libricore.FormatTXT
	}
}

func convertHeadingHints(in []codec.HeadingHint) []outline.HeadingHint {
	if len(in) == 0 {
		return nil
	}
	out := make([]outline.HeadingHint, len(in))
	for i, h := range in {
		out[i] = outline.HeadingHint{
			Line:  h.Line,
			Level: h.Level,
			Raw:   h.Raw,
			Title: h.Title,
		}
	}
	return out
}

func (s *Session) resetCleanCacheLocked() {
	s.cleanDoc = nil
	s.cleanSpecKey = ""
	s.cleanOriginLines = nil
	s.cleanHints = nil
	s.cleanHintsValid = false
	s.cleanRecog = recognitionSnapshot{}
	s.cleanBaseOutline = libricore.Outline{}
	s.cleanOutlineValid = false
}

// InputVersions 返回当前会话确认过的输入文件版本快照。
func (s *Session) InputVersions() ([]textio.SourceVersion, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.rawDoc == nil {
		return nil, libricore.NewError(libricore.CodeInputEmpty, "session is closed")
	}
	if err := checkSessionInputs(s.rawDoc, s.inputVersions); err != nil {
		return nil, err
	}
	return slices.Clone(s.inputVersions), nil
}

func checkSessionInputs(rawDoc *textio.Document, versions []textio.SourceVersion) error {
	if err := rawDoc.CheckSource(); err != nil {
		return err
	}
	// 单文件原地文档已由 rawDoc.CheckSource() 通过 os.SameFile + Size + ModTime 校验；
	// 合并会话等由多个源文件组成的临时文档需逐源校验。
	if !rawDoc.IsTempBacked() && len(versions) == 1 && versions[0].Path == rawDoc.Source().Path {
		return nil
	}
	return textio.CheckSourceVersions(versions)
}

// EditedOutlineKey 计算已校对章节的稳定签名，用于验证重开文档后校对目标是否仍一致。
func EditedOutlineKey(out libricore.Outline, edits libricore.Dispositions) string {
	hash := sha256.New()
	for _, node := range out.Nodes {
		if _, edited := edits[node.ID]; !edited {
			continue
		}
		// 仅记录影响校对目标的身份与范围，评分不参与比较。
		_, _ = fmt.Fprintf(hash, "%q %q %d %d %d %d %q\n",
			node.ID, node.Kind, node.Title.Line, node.Range.Start, node.Range.End, node.Level, node.Title.Raw)
	}
	return hex.EncodeToString(hash.Sum(nil))
}

// CompileDispositions 暴露便捷的处置编译辅助，供会话服务与预览计划复用。
func CompileDispositions(o libricore.Outline, edits libricore.Dispositions) ([]libricore.CompiledUnit, error) {
	return outline.Compile(o, edits)
}

// CleanupStaleOutputs 清理指定输出根目录中的崩溃临时残留。
func CleanupStaleOutputs(rootDir string) int {
	return publish.CleanStaleTempDirs(rootDir)
}
