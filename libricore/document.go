package libricore

// Format 表示内核支持的文档格式。
type Format string

const (
	FormatTXT      Format = "txt"
	FormatMarkdown Format = "md"
)

// Valid 报告格式是否为当前内核支持的枚举值。
func (f Format) Valid() bool {
	return f == FormatTXT || f == FormatMarkdown
}

// EncodingMethod 表示编码检测的判定来源。
type EncodingMethod string

const (
	EncodingMethodBOM    EncodingMethod = "bom"
	EncodingMethodUTF8   EncodingMethod = "utf8"
	EncodingMethodDetect EncodingMethod = "detect"
	EncodingMethodManual EncodingMethod = "manual"
)

// Source 描述一个输入来源：真实磁盘文件或合并生成的虚拟文档。
type Source struct {
	Path     string   `json:"path,omitempty"`
	Name     string   `json:"name"`
	Format   Format   `json:"format"`
	Size     int64    `json:"size,omitempty"`
	Encoding Encoding `json:"encoding"`
}

// Encoding 表示文本编码检测或手动覆盖结果。
type Encoding struct {
	Charset    string         `json:"charset"`
	Confidence float64        `json:"confidence"`
	Method     EncodingMethod `json:"method"`
	HasBOM     bool           `json:"hasBom,omitempty"`
}

// Range 表示规范化 UTF-8 文本上的区间：行号闭区间（0 起始），字节偏移左闭右开。
type Range struct {
	StartLine int   `json:"startLine"`
	EndLine   int   `json:"endLine"`
	Start     int64 `json:"start"`
	End       int64 `json:"end"`
}

// Empty 报告区间是否不包含任何字节。
func (r Range) Empty() bool {
	return r.End <= r.Start
}

// Bytes 返回区间的字节长度（非负）。
func (r Range) Bytes() int64 {
	if r.End <= r.Start {
		return 0
	}
	return r.End - r.Start
}

// Valid 报告区间边界是否合法。
func (r Range) Valid() bool {
	return r.Start >= 0 && r.End > r.Start && r.StartLine >= 0 && r.StartLine <= r.EndLine
}

// DocumentStats 汇总文档的字数、行数与节点统计。
type DocumentStats struct {
	Runes    int   `json:"runes"`
	Lines    int   `json:"lines"`
	Bytes    int64 `json:"bytes"`
	Chapters int   `json:"chapters"`
}
