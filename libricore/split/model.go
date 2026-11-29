// Package split 负责将编译后的章节单元按五种模式规划为纯数据输出段（不执行写盘）。
package split

import (
	"context"
	"fmt"
	"strings"

	"golang.org/x/text/encoding"

	"librikit/libricore"
	"librikit/libricore/textio"
)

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

// Options 指定目标输出编码与换行符，用于精确计算目标字节上限。
type Options struct {
	Encoding   string
	LineEnding string
}

// byteSizer 计算文档区间在目标编码与换行符下的输出字节长度。
type byteSizer struct {
	doc       *textio.Document
	enc       encoding.Encoding // nil 表示 UTF-8 直出
	bomLen    int64
	crlf      bool
	fastUTF8  bool
	lineCache map[int]int64
}

func newByteSizer(doc *textio.Document, opts Options) (*byteSizer, error) {
	enc, bom, _, err := textio.OutputEncoderFor(opts.Encoding)
	if err != nil {
		return nil, err
	}
	crlf := strings.EqualFold(opts.LineEnding, libricore.LineEndingCRLF)
	return &byteSizer{
		doc:       doc,
		enc:       enc,
		bomLen:    int64(len(bom)),
		crlf:      crlf,
		fastUTF8:  enc == nil,
		lineCache: make(map[int]int64),
	}, nil
}

func (s *byteSizer) eolLen() int64 {
	if s.crlf {
		return 2
	}
	return 1
}

// rangeBytes 返回指定区间在目标编码与换行符下的准确字节数（不含文件级 BOM）。
func (s *byteSizer) rangeBytes(ctx context.Context, r libricore.Range) (int64, error) {
	if r.Empty() {
		return 0, nil
	}
	if s.fastUTF8 {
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

	// 非 UTF-8 输出编码（如 GB18030 / UTF-16LE）：按需解码编码统计精确字节。
	reader, err := s.doc.OpenReader()
	if err != nil {
		return 0, err
	}
	defer func() { _ = reader.Close() }()

	encoder := s.enc.NewEncoder()
	eolBytes := "\n"
	if s.crlf {
		eolBytes = "\r\n"
	}
	encodedEOL, err := encoder.Bytes([]byte(eolBytes))
	if err != nil {
		return 0, err
	}
	eolSize := int64(len(encodedEOL))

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
			raw := make([]byte, segEnd-segStart)
			if _, rErr := reader.ReadAt(raw, segStart); rErr != nil {
				return 0, rErr
			}
			out, eErr := encoder.Bytes(raw)
			if eErr != nil {
				return 0, eErr
			}
			lineSize += int64(len(out))
		}
		if (ln.HasLF || ln.HasCR) && r.End >= ln.End {
			lineSize += eolSize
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
