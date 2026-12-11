// Package library 管理 LibriKit 受管书库（~/.librikit/books/<book-id>/），
// 以不可变原件归档、独立章节 UTF-8 正文文件与原子 JSON 清单作为工作事实中心。
package library

import (
	"librikit/libricore"
	"librikit/libricore/diff"
)

const (
	// BookSchemaVersion 标识 book.json 与 outline.json 的结构版本。
	BookSchemaVersion = 1

	// MaxEditChapterBytes 限制单章进入编辑模式的最大正文体积（512 KiB）。
	MaxEditChapterBytes = 512 * 1024
	// MaxEditChapterLines 限制单章进入编辑模式的最大行数。
	MaxEditChapterLines = 10_000
	// MaxSaveChapterBytes 限制单章保存落盘的安全体积上限（4 MiB）。
	MaxSaveChapterBytes = 4 * 1024 * 1024

	// MaxReadWindowLines 与 MaxReadWindowBytes 限制单次章节行窗口分页读取大小。
	MaxReadWindowLines = 10_000
	MaxReadWindowBytes = 1024 * 1024

	// 全书与单章只读搜索/替换的安全边界与默认返回配额。
	MaxSearchQueryBytes        = 512
	MaxReplaceTextBytes        = 16 * 1024
	DefaultSearchMaxMatches    = 500
	HardSearchMaxMatches       = 2000
	DefaultSearchMaxPerChapter = 50

	maxManifestBytes = 8 * 1024 * 1024
	maxRecipeBytes   = 512 * 1024

	// RuleIDManualSplit 标识工作台行内手动拆章产生的章节来源。
	RuleIDManualSplit = "manual:split"
)

// BookSourceInfo 描述导入书籍的原始来源归档元信息（原始外部路径仅作参考展示与防同源覆盖）。
type BookSourceInfo struct {
	OriginPath     string             `json:"originPath,omitempty"`
	OriginDir      string             `json:"originDir,omitempty"`
	FileName       string             `json:"fileName"`
	Format         libricore.Format   `json:"format"`
	IsMerged       bool               `json:"isMerged,omitempty"`
	Encoding       libricore.Encoding `json:"encoding"`
	OriginalSize   int64              `json:"originalSize"`
	OriginalSHA256 string             `json:"originalSha256"`
}

// BookStats 汇总受管书籍当前目录、字数与编辑/清洗统计。
type BookStats struct {
	Chapters          int   `json:"chapters"`
	TrashedChapters   int   `json:"trashedChapters,omitempty"`
	Runes             int   `json:"runes"`
	Bytes             int64 `json:"bytes"`
	EditedChapters    int   `json:"editedChapters,omitempty"`
	CleanAppliedCount int   `json:"cleanAppliedCount,omitempty"`
	StructureModified bool  `json:"structureModified,omitempty"`
}

// BookManifest 是 books/<book-id>/book.json 的持久化契约。
type BookManifest struct {
	SchemaVersion  int                       `json:"schemaVersion"`
	ID             string                    `json:"id"`
	Revision       uint64                    `json:"revision"`
	SourceRevision int                       `json:"sourceRevision"`
	Name           string                    `json:"name"`
	Author         string                    `json:"author,omitempty"`
	Genre          string                    `json:"genre,omitempty"`
	Source         BookSourceInfo            `json:"source"`
	Recognition    libricore.RecognitionSpec `json:"recognition"`
	RuleSummary    libricore.RuleSummary     `json:"ruleSummary"`
	OutlineStyle   libricore.Style           `json:"outlineStyle"`
	Diagnostics    []libricore.Diagnostic    `json:"diagnostics,omitempty"`
	Stats          BookStats                 `json:"stats"`
	CreatedAt      string                    `json:"createdAt"`
	UpdatedAt      string                    `json:"updatedAt"`
	LastOpenedAt   string                    `json:"lastOpenedAt"`
}

// BookSummary 是书库首页卡片所需的轻量摘要模型。
type BookSummary struct {
	ID               string           `json:"id"`
	Revision         uint64           `json:"revision"`
	Name             string           `json:"name"`
	Author           string           `json:"author,omitempty"`
	Genre            string           `json:"genre,omitempty"`
	Format           libricore.Format `json:"format"`
	IsMerged         bool             `json:"isMerged,omitempty"`
	Encoding         string           `json:"encoding"`
	Chapters         int              `json:"chapters"`
	TrashedChapters  int              `json:"trashedChapters,omitempty"`
	Runes            int              `json:"runes"`
	Bytes            int64            `json:"bytes"`
	EditedChapters   int              `json:"editedChapters,omitempty"`
	DiagnosticsCount int              `json:"diagnosticsCount"`
	HasErrors        bool             `json:"hasErrors,omitempty"`
	OriginPath       string           `json:"originPath,omitempty"`
	CreatedAt        string           `json:"createdAt"`
	UpdatedAt        string           `json:"updatedAt"`
	LastOpenedAt     string           `json:"lastOpenedAt"`
}

// ChapterEntry 描述受管书籍目录树中的单个活跃章节（标题唯一归属此清单，正文归属 chapters/<id>.txt）。
type ChapterEntry struct {
	ID              string             `json:"id"`
	Kind            libricore.NodeKind `json:"kind"`
	Title           string             `json:"title"`
	RawTitle        string             `json:"rawTitle,omitempty"`
	OriginalDisplay string             `json:"originalDisplay,omitempty"`
	Ordinal         *int               `json:"ordinal,omitempty"`
	OrdinalEnd      *int               `json:"ordinalEnd,omitempty"`
	Level           libricore.Level    `json:"level"`
	HasTitleLine    bool               `json:"hasTitleLine"`
	Runes           int                `json:"runes"`
	Lines           int                `json:"lines"`
	Bytes           int64              `json:"bytes"`
	ContentSHA256   string             `json:"contentSha256"`
	OriginalSHA256  string             `json:"originalSha256,omitempty"`
	RuleID          string             `json:"ruleId,omitempty"`
	Confidence      float64            `json:"confidence,omitempty"`
	Edited          bool               `json:"edited,omitempty"`
	Cleaned         bool               `json:"cleaned,omitempty"`
	UpdatedAt       string             `json:"updatedAt"`
}

// TrashedChapter 表示已从目录移出并暂存在书内 trash/ 的章节，支持按原位置恢复。
type TrashedChapter struct {
	ChapterEntry
	DeletedAt     string `json:"deletedAt"`
	OriginalIndex int    `json:"originalIndex"`
}

// BookOutline 是 books/<book-id>/outline.json 的持久化契约。
type BookOutline struct {
	SchemaVersion int              `json:"schemaVersion"`
	Chapters      []ChapterEntry   `json:"chapters"`
	Trash         []TrashedChapter `json:"trash,omitempty"`
}

// BookState 汇总单本受管书籍的清单与目录完整事实。
type BookState struct {
	Book    BookManifest `json:"book"`
	Outline BookOutline  `json:"outline"`
}

// ChapterWindow 返回按行分页读取的单章正文窗口（行号为章内 0-based 闭区间）。
type ChapterWindow struct {
	ChapterID  string   `json:"chapterId"`
	StartLine  int      `json:"startLine"`
	EndLine    int      `json:"endLine"`
	TotalLines int      `json:"totalLines"`
	Lines      []string `json:"lines"`
	HasPrev    bool     `json:"hasPrev"`
	Truncated  bool     `json:"truncated"`
	NextLine   int      `json:"nextLine"`
}

// ChapterEditContent 返回编辑模式加载的单章完整正文与元信息。
type ChapterEditContent struct {
	Chapter      ChapterEntry `json:"chapter"`
	Text         string       `json:"text"`
	BookRevision uint64       `json:"bookRevision"`
}

// ChapterMutationResult 返回单章正文保存、改名调级或整章还原后的增量状态，
// 避免数千章大书编辑保存时经 IPC 重复传输整份全书目录数组。
type ChapterMutationResult struct {
	Book    BookManifest `json:"book"`
	Chapter ChapterEntry `json:"chapter"`
}

// ChapterDiff 描述单章相对基线（导入/重识别/最近全书清洗或结构调整）的标题与正文差异。
type ChapterDiff struct {
	BookID        string      `json:"bookId"`
	BookRevision  uint64      `json:"bookRevision"`
	ChapterID     string      `json:"chapterId"`
	CanRevert     bool        `json:"canRevert"`
	TitleChanged  bool        `json:"titleChanged,omitempty"`
	OriginalTitle string      `json:"originalTitle,omitempty"`
	CurrentTitle  string      `json:"currentTitle,omitempty"`
	BodyChanged   bool        `json:"bodyChanged,omitempty"`
	AddedLines    int         `json:"addedLines,omitempty"`
	DeletedLines  int         `json:"deletedLines,omitempty"`
	Truncated     bool        `json:"truncated,omitempty"`
	Hunks         []diff.Hunk `json:"hunks"`
}

// ReRecognizeImpact 描述全书重新识别或切换编码前会重置的既有修改影响摘要。
type ReRecognizeImpact struct {
	EditedChapters    int `json:"editedChapters"`
	TrashedChapters   int `json:"trashedChapters"`
	CleanAppliedCount int `json:"cleanAppliedCount"`
	RunningTasks      int `json:"runningTasks"`
}

// RequiresConfirm 报告全书重切是否会丢弃用户已做的手工编辑、清洗或回收站章节。
func (i ReRecognizeImpact) RequiresConfirm() bool {
	return i.EditedChapters > 0 || i.TrashedChapters > 0 || i.CleanAppliedCount > 0
}

// ImportPathFailure 记录批量路径导入时单个失败文件的路径与原因。
type ImportPathFailure struct {
	Path  string `json:"path"`
	Error string `json:"error"`
	err   error
}

// Err 返回原始结构化错误，供服务层在出站边界按当前界面语言本地化。
func (f ImportPathFailure) Err() error { return f.err }

// ImportPathsResult 汇总批量拖入/路径导入的成功书籍列表与失败明细。
type ImportPathsResult struct {
	Imported []BookSummary       `json:"imported"`
	Failed   []ImportPathFailure `json:"failed,omitempty"`
}

// BookCleanRuleHit 记录某条清洗规则在指定章节与章内行号的命中位置。
type BookCleanRuleHit struct {
	ChapterID string `json:"chapterId"`
	Line      int    `json:"line"`
}

// BookCleanRuleReport 汇总单条清洗规则在全书章节上的命中明细。
type BookCleanRuleReport struct {
	RuleID    string             `json:"ruleId"`
	Hits      int                `json:"hits"`
	LinesDel  int                `json:"linesDel"`
	FirstHits []BookCleanRuleHit `json:"firstHits,omitempty"`
	Err       string             `json:"err,omitempty"`
}

// BookCleanDiffSample 保存受管书籍单处清洗前后的文本对比样本及章节定位。
type BookCleanDiffSample struct {
	ChapterID    string `json:"chapterId"`
	ChapterTitle string `json:"chapterTitle"`
	RuleID       string `json:"ruleId"`
	RuleKind     string `json:"ruleKind,omitempty"`
	RulePattern  string `json:"rulePattern,omitempty"`
	Line         int    `json:"line"`
	Before       string `json:"before"`
	After        string `json:"after"`
}

// BookCleanReport 汇总受管书籍全书清洗预览或应用的统计与差异样本。
type BookCleanReport struct {
	Rules           []BookCleanRuleReport  `json:"rules"`
	Changed         bool                   `json:"changed"`
	ChangedChapters int                    `json:"changedChapters"`
	Samples         []BookCleanDiffSample  `json:"samples,omitempty"`
	Diagnostics     []libricore.Diagnostic `json:"diagnostics,omitempty"`
}

// BookSearchRequest 描述受管书籍全书或单章只读搜索条件。
type BookSearchRequest struct {
	Query      string `json:"query"`
	MatchCase  bool   `json:"matchCase,omitempty"`
	Regex      bool   `json:"regex,omitempty"`
	ChapterID  string `json:"chapterId,omitempty"`
	MaxMatches int    `json:"maxMatches,omitempty"`
}

// BookSearchMatch 描述单处标题或正文行命中及其按字符裁剪后的三段上下文。
type BookSearchMatch struct {
	ChapterID string `json:"chapterId"`
	Line      int    `json:"line"`
	InTitle   bool   `json:"inTitle,omitempty"`
	Before    string `json:"before"`
	Match     string `json:"match"`
	After     string `json:"after"`
	MatchCol  int    `json:"matchCol"`
	Start     int    `json:"start"`
	End       int    `json:"end"`
}

// BookSearchChapterGroup 汇总单个章节下的搜索命中分组。
type BookSearchChapterGroup struct {
	ChapterID    string            `json:"chapterId"`
	ChapterTitle string            `json:"chapterTitle"`
	ChapterIndex int               `json:"chapterIndex"`
	TotalInBook  int               `json:"totalInBook"`
	Matches      []BookSearchMatch `json:"matches"`
}

// BookSearchResult 返回受管书籍流式搜索的按章分组命中与截断摘要。
type BookSearchResult struct {
	BookID          string                   `json:"bookId"`
	BookRevision    uint64                   `json:"bookRevision"`
	Query           string                   `json:"query"`
	TotalMatches    int                      `json:"totalMatches"`
	ReturnedMatches int                      `json:"returnedMatches"`
	MatchedChapters int                      `json:"matchedChapters"`
	Truncated       bool                     `json:"truncated"`
	Groups          []BookSearchChapterGroup `json:"groups"`
}

// BookReplaceScope 标识全书搜索替换的作用范围。
type BookReplaceScope string

const (
	ReplaceScopeAll     BookReplaceScope = "all"
	ReplaceScopeChapter BookReplaceScope = "chapter"
	ReplaceScopeMatch   BookReplaceScope = "match"
)

// BookReplaceRequest 描述受管书籍全书、单章或单处搜索替换请求（所搜即所替，含标题与正文）。
type BookReplaceRequest struct {
	Scope            BookReplaceScope `json:"scope"`
	Query            string           `json:"query"`
	Replacement      string           `json:"replacement"`
	MatchCase        bool             `json:"matchCase,omitempty"`
	Regex            bool             `json:"regex,omitempty"`
	ChapterID        string           `json:"chapterId,omitempty"`
	Line             int              `json:"line,omitempty"`
	InTitle          bool             `json:"inTitle,omitempty"`
	MatchCol         int              `json:"matchCol,omitempty"`
	ExpectedRevision uint64           `json:"expectedRevision,omitempty"`
}

// BookReplaceResult 返回受管书籍替换后的最新状态、命中统计与变更章节清单。
type BookReplaceResult struct {
	State              BookState `json:"state"`
	ReplacedMatches    int       `json:"replacedMatches"`
	ReplacedChapters   int       `json:"replacedChapters"`
	ReplacedTitles     int       `json:"replacedTitles"`
	SkippedEmptyTitles int       `json:"skippedEmptyTitles,omitempty"`
	ChangedChapterIDs  []string  `json:"changedChapterIds,omitempty"`
}

// Summary 将完整 BookManifest 投影为书库卡片摘要。
func (m BookManifest) Summary() BookSummary {
	hasErrors := false
	for _, d := range m.Diagnostics {
		if d.Severity == libricore.SeverityError {
			hasErrors = true
			break
		}
	}
	return BookSummary{
		ID:               m.ID,
		Revision:         m.Revision,
		Name:             m.Name,
		Author:           m.Author,
		Genre:            m.Genre,
		Format:           m.Source.Format,
		IsMerged:         m.Source.IsMerged,
		Encoding:         m.Source.Encoding.Charset,
		Chapters:         m.Stats.Chapters,
		TrashedChapters:  m.Stats.TrashedChapters,
		Runes:            m.Stats.Runes,
		Bytes:            m.Stats.Bytes,
		EditedChapters:   m.Stats.EditedChapters,
		DiagnosticsCount: len(m.Diagnostics),
		HasErrors:        hasErrors,
		OriginPath:       m.Source.OriginPath,
		CreatedAt:        m.CreatedAt,
		UpdatedAt:        m.UpdatedAt,
		LastOpenedAt:     m.LastOpenedAt,
	}
}

func recomputeBookStats(outline BookOutline, cleanAppliedCount int, structureModified bool) BookStats {
	stats := BookStats{
		Chapters:          len(outline.Chapters),
		TrashedChapters:   len(outline.Trash),
		CleanAppliedCount: cleanAppliedCount,
		StructureModified: structureModified,
	}
	for _, ch := range outline.Chapters {
		stats.Runes += ch.Runes
		stats.Bytes += ch.Bytes
		if ch.Edited {
			stats.EditedChapters++
		}
	}
	return stats
}
