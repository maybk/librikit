// Package split 负责将编译后的章节单元按五种模式规划为纯数据输出段（不执行写盘）。
package split

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"

	"golang.org/x/text/encoding"

	"librikit/libricore"
	"librikit/libricore/textio"
)

// ErrDocumentRequired 表示当前切分规划（如按大小切分、smart 超大单章切分或非 UTF-8 精确计量）必须提供完整底层文档。
var ErrDocumentRequired = errors.New("split planning requires full document")

// Heading 描述某个输出段内部携带的标题元信息（供 Markdown / TXT 渲染使用）。
type Heading struct {
	NodeID     string             `json:"nodeId"`
	Kind       libricore.NodeKind `json:"kind"`
	Title      libricore.Title    `json:"title"`
	Level      libricore.Level    `json:"level"`
	TitleRange libricore.Range    `json:"titleRange"` // 仅标题行所在区间（若无独立标题行为空）
}

// Segment 描述单个输出文件的纯数据切分计划。
type Segment struct {
	Index         int               `json:"index"`                   // 正文段从 1 开始；独立前言段为 0
	IsFrontMatter bool              `json:"isFrontMatter,omitempty"` // 独立前言段
	FirstTitle    string            `json:"firstTitle"`
	LastTitle     string            `json:"lastTitle"`
	FirstShort    string            `json:"firstShort,omitempty"` // 短标题标签（如 "第一章"、"第10-11章"）
	LastShort     string            `json:"lastShort,omitempty"`
	OrdinalRange  string            `json:"ordinalRange,omitempty"` // 如 "1-10"（支持合章终点）
	PartIndex     int               `json:"partIndex,omitempty"`    // 所属部序号（从 1 开始，无部为 0）
	PartTitle     string            `json:"partTitle,omitempty"`
	VolumeIndex   int               `json:"volumeIndex,omitempty"` // 所属卷序号（从 1 开始，无卷为 0）
	VolumeTitle   string            `json:"volumeTitle,omitempty"`
	IndexInVolume int               `json:"indexInVolume,omitempty"` // 卷内段序号（正文从 1 开始；卷导语为 0）
	VolumeTotal   int               `json:"volumeTotal,omitempty"`   // 所属卷内正文总段数
	IsVolumeIntro bool              `json:"isVolumeIntro,omitempty"` // 带导语正文的卷首段
	SubPartIndex  int               `json:"subPartIndex,omitempty"`  // smart 单章超限拆片序号（1..K）
	SubPartTotal  int               `json:"subPartTotal,omitempty"`  // smart 单章超限拆片总数
	Chapters      int               `json:"chapters"`
	NodeIDs       []string          `json:"nodeIds,omitempty"` // 落入本输出段的大纲节点 ID（含归并源节点）
	Ranges        []libricore.Range `json:"ranges"`
	Headings      []Heading         `json:"headings,omitempty"`
	EstimatedLen  int64             `json:"estimatedLen"`
}

// Plan 是切分规划器的纯数据产出，预览与实际执行共享同一份 Plan。
type Plan struct {
	Segments        []Segment `json:"segments"`
	Total           int64     `json:"total"`
	ContentSegments int       `json:"contentSegments"` // 非前言正文段数量（用于自适应补零）
	TotalVolumes    int       `json:"totalVolumes"`    // 规划中涉及的最大卷序号（0 表示无分卷）
}

// Options 指定目标输出编码、换行符与可选的无文档快路径纯容器节点集合。
type Options struct {
	Encoding         string
	LineEnding       string
	PureContainerIDs map[string]bool // 仅在 doc == nil 无磁盘元信息快路径下使用
}

// byteSizer 计算文档区间在目标编码与换行符下的输出字节长度，并在整次规划中复用句柄、顺序读缓冲与编码器。
type byteSizer struct {
	doc              *textio.Document
	enc              encoding.Encoding // nil 表示 UTF-8 直出
	bomLen           int64
	crlf             bool
	fastUTF8         bool
	pureContainerIDs map[string]bool
	lineCache        map[int]int64

	reader    *os.File
	seqReader *textio.SequentialReader
	encoder   *encoding.Encoder
	eolSize   int64
	scratch   []byte
}

func newByteSizer(doc *textio.Document, opts Options) (*byteSizer, error) {
	enc, bom, _, err := textio.OutputEncoderFor(opts.Encoding)
	if err != nil {
		return nil, err
	}
	crlf := strings.EqualFold(opts.LineEnding, libricore.LineEndingCRLF)
	if doc == nil && enc != nil {
		return nil, ErrDocumentRequired
	}
	eolSize := int64(1)
	if crlf {
		eolSize = 2
	}
	var encoder *encoding.Encoder
	if enc != nil {
		encoder = enc.NewEncoder()
		eolText := "\n"
		if crlf {
			eolText = "\r\n"
		}
		encodedEOL, eErr := encoder.Bytes([]byte(eolText))
		if eErr != nil {
			return nil, eErr
		}
		encoder.Reset()
		eolSize = int64(len(encodedEOL))
	}
	return &byteSizer{
		doc:              doc,
		enc:              enc,
		bomLen:           int64(len(bom)),
		crlf:             crlf,
		fastUTF8:         enc == nil,
		pureContainerIDs: opts.PureContainerIDs,
		lineCache:        make(map[int]int64),
		encoder:          encoder,
		eolSize:          eolSize,
	}, nil
}

func (s *byteSizer) close() {
	if s.reader != nil {
		_ = s.reader.Close()
		s.reader = nil
		s.seqReader = nil
	}
}

func (s *byteSizer) ensureReader() (*os.File, *textio.SequentialReader, error) {
	if s.reader != nil {
		return s.reader, s.seqReader, nil
	}
	if s.doc == nil {
		return nil, nil, ErrDocumentRequired
	}
	reader, err := s.doc.OpenReader()
	if err != nil {
		return nil, nil, err
	}
	s.reader = reader
	s.seqReader = s.doc.NewSequentialReader(reader)
	return s.reader, s.seqReader, nil
}

func (s *byteSizer) encodeBytes(raw []byte) (int64, error) {
	s.encoder.Reset()
	out, err := s.encoder.Bytes(raw)
	if err != nil {
		return 0, err
	}
	return int64(len(out)), nil
}

func (s *byteSizer) eolLen() int64 {
	return s.eolSize
}

// rangeBytes 返回指定区间在目标编码与换行符下的准确字节数（不含文件级 BOM）。
func (s *byteSizer) rangeBytes(ctx context.Context, r libricore.Range) (int64, error) {
	if r.Empty() {
		return 0, nil
	}
	if s.fastUTF8 {
		if s.doc == nil {
			// 无磁盘元信息快路径：受管书籍按统一 LF 装配，整行区间 LF 字节数即为 r.End-r.Start，
			// CRLF 模式下每行额外增加 1 字节 \r（与 InspectChapters 逐字节一致）。
			sum := r.End - r.Start
			if s.crlf {
				sum += int64(r.EndLine - r.StartLine + 1)
			}
			return sum, nil
		}
		// 快速路径：直接遍历行索引计算，无需读磁盘。
		var sum int64
		for i := r.StartLine; i <= r.EndLine; i++ {
			ln, ok := s.doc.Line(i)
			if !ok {
				break
			}
			segStart := max(ln.Start, r.Start)
			segEnd := min(ln.ContentEnd, r.End)
			if segEnd > segStart {
				sum += segEnd - segStart
			}
			if (ln.HasLF || ln.HasCR) && r.End >= ln.End {
				sum += s.eolLen()
			}
		}
		return sum, nil
	}

	// 非 UTF-8 输出编码（如 GB18030 / UTF-16LE）：复用单一顺序读句柄与编码器统计精确字节。
	var sum int64
	for i := r.StartLine; i <= r.EndLine; i++ {
		if i%4096 == 0 {
			if err := ctx.Err(); err != nil {
				return 0, libricore.WrapError(libricore.CodeCanceled, "size estimation canceled", err)
			}
		}
		ln, ok := s.doc.Line(i)
		if !ok {
			break
		}
		fullLine := r.Start <= ln.Start && r.End >= ln.End
		if fullLine {
			if cached, ok := s.lineCache[i]; ok {
				sum += cached
				continue
			}
		}
		segStart := max(ln.Start, r.Start)
		segEnd := min(ln.ContentEnd, r.End)
		var lineSize int64
		if segEnd > segStart {
			reader, sr, err := s.ensureReader()
			if err != nil {
				return 0, err
			}
			var raw []byte
			if segStart == ln.Start && segEnd == ln.ContentEnd {
				var rErr error
				raw, rErr = sr.ReadLineBytes(i, s.scratch)
				if rErr != nil {
					return 0, rErr
				}
				s.scratch = raw
			} else {
				need := int(segEnd - segStart)
				if cap(s.scratch) < need {
					s.scratch = make([]byte, need)
				} else {
					s.scratch = s.scratch[:need]
				}
				if rErr := textio.ReadIndexedAt(reader, s.scratch, segStart); rErr != nil {
					return 0, rErr
				}
				raw = s.scratch
			}
			encodedLen, eErr := s.encodeBytes(raw)
			if eErr != nil {
				return 0, eErr
			}
			lineSize += encodedLen
		}
		if (ln.HasLF || ln.HasCR) && r.End >= ln.End {
			lineSize += s.eolLen()
		}
		if fullLine {
			s.lineCache[i] = lineSize
		}
		sum += lineSize
	}
	return sum, nil
}

func (s *byteSizer) rangesBytes(ctx context.Context, ranges []libricore.Range) (int64, error) {
	var total int64
	for _, r := range ranges {
		n, err := s.rangeBytes(ctx, r)
		if err != nil {
			return 0, err
		}
		total += n
	}
	return total, nil
}

func titleEndOrdinal(t libricore.Title) *int {
	if t.OrdinalEnd != nil && (t.Ordinal == nil || *t.OrdinalEnd > *t.Ordinal) {
		return t.OrdinalEnd
	}
	return t.Ordinal
}

func formatHeadingOrdinalRange(headings []Heading) string {
	var first, last *int
	for _, h := range headings {
		if h.Title.Ordinal != nil {
			if first == nil {
				first = h.Title.Ordinal
			}
			last = titleEndOrdinal(h.Title)
		}
	}
	if first == nil {
		return ""
	}
	if *first == *last {
		return fmt.Sprintf("%d", *first)
	}
	return fmt.Sprintf("%d-%d", *first, *last)
}

func formatOrdinalRange(units []libricore.CompiledUnit) string {
	var first, last *int
	for _, u := range units {
		if u.Title.Ordinal != nil {
			if first == nil {
				first = u.Title.Ordinal
			}
			last = titleEndOrdinal(u.Title)
		}
	}
	if first == nil {
		return ""
	}
	if *first == *last {
		return fmt.Sprintf("%d", *first)
	}
	return fmt.Sprintf("%d-%d", *first, *last)
}
