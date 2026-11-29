// Package codec 定义 LibriKit 输入读取器与输出渲染器的统一接口与注册表（预留 V2 EPUB / DOCX 扩展）。
package codec

import (
	"context"
	"io"
	"runtime"
	"strings"
	"sync"

	"librikit/libricore"
	"librikit/libricore/textio"
)

// HeadingHint 是格式读取器从原生结构（如 Markdown AST、V2 EPUB NCX/Nav）提取的标题提示。
type HeadingHint struct {
	Line  int
	Level libricore.Level
	Raw   string
	Title string
}

// Stream 是 Reader.Open 的产出，包含规范化后的 Document 与可选原生结构提示。
type Stream struct {
	Document     *textio.Document
	HeadingHints []HeadingHint
}

// ReadOptions 控制 Reader.Open 的编码、缓存目录与体积限制。
type ReadOptions struct {
	Encoding string
	CacheDir string
	MaxBytes int64
}

// HeadingRef 描述输出段内单条标题及其所在行区间。
type HeadingRef struct {
	NodeID     string
	Kind       libricore.NodeKind
	Title      libricore.Title
	Level      libricore.Level
	TitleRange libricore.Range
}

// SegmentInput 向 Writer 传递单个输出段的源区间与标题树信息。
type SegmentInput struct {
	Index       int
	FileName    string // POSIX 相对路径（如 "01_第一卷/001_第一章.md" 或 "001_第一章.md"）
	Label       string // 无标题段（如独立前言）在独立目录中展示的语义标签
	VolumeTitle string // 所属卷标题（用于跨卷独立目录分组展示）
	Ranges      []libricore.Range
	Headings    []HeadingRef
}

// BookMeta 汇总整本书的格式渲染上下文（供 Markdown 层级映射与文内/独立目录生成）。
type BookMeta struct {
	Title         string
	SourceFormat  libricore.Format
	Style         libricore.Style
	PresentLevels []libricore.Level // 全书实际出现的层级（升序，不含重复）
}

// WriteOptions 汇总输出渲染所需的编码、换行与格式选项。
type WriteOptions struct {
	Output libricore.OutputSpec
}

// Reader 负责打开特定格式的输入文档并产出规范化 Document。
type Reader interface {
	Format() libricore.Format
	Open(ctx context.Context, path string, opt ReadOptions) (Stream, error)
}

// Writer 负责将单个输出段渲染写入 w。
type Writer interface {
	Format() libricore.Format
	Extension() string
	Write(ctx context.Context, w io.Writer, doc *textio.Document, seg SegmentInput, book BookMeta, opt WriteOptions) error
}

var (
	regMu   sync.RWMutex
	readers = make(map[libricore.Format]Reader)
	writers = make(map[libricore.Format]Writer)
)

// Register 注册一种文档格式的读取器与渲染器（通常由各 codec 子包 init() 调用）。
func Register(r Reader, w Writer) {
	regMu.Lock()
	defer regMu.Unlock()
	if r != nil {
		readers[r.Format()] = r
	}
	if w != nil {
		writers[w.Format()] = w
	}
}

// LookupReader 查询已注册的格式读取器。
func LookupReader(format libricore.Format) (Reader, bool) {
	regMu.RLock()
	defer regMu.RUnlock()
	r, ok := readers[format]
	return r, ok
}

// LookupWriter 查询已注册的格式渲染器。
func LookupWriter(format libricore.Format) (Writer, bool) {
	regMu.RLock()
	defer regMu.RUnlock()
	w, ok := writers[format]
	return w, ok
}

// ResolveLineEnding 将配方换行符选项转换为当前平台的实际换行字节。
func ResolveLineEnding(mode string) string {
	switch strings.ToUpper(strings.TrimSpace(mode)) {
	case libricore.LineEndingCRLF:
		return "\r\n"
	case libricore.LineEndingLF:
		return "\n"
	default:
		if runtime.GOOS == "windows" {
			return "\r\n"
		}
		return "\n"
	}
}
