// Package task 实现有界并发任务队列、轻量索引与单任务详情分离持久化、进度节流与崩溃重启恢复。
package task

import (
	"librikit/libricore"
	"librikit/libricore/merge"
	"librikit/libricore/outline/builtin"
	"librikit/libricore/publish"
	"librikit/libricore/textio"
)

// Status 表示任务的五态状态机。
type Status string

const (
	StatusQueued    Status = "queued"
	StatusRunning   Status = "running"
	StatusCompleted Status = "completed"
	StatusFailed    Status = "failed"
	StatusCancelled Status = "cancelled"
)

// IsTerminal 报告状态是否为终态。
func (s Status) IsTerminal() bool {
	return s == StatusCompleted || s == StatusFailed || s == StatusCancelled
}

// Kind 表示任务来源类型。
type Kind string

const (
	KindSingle Kind = "single"
	KindMerge  Kind = "merge"
	KindBatch  Kind = "batch"
)

// ProgressEvent 是经每任务 200 ms 节流后推送的进度载荷。
type ProgressEvent struct {
	TaskID   string `json:"taskId"`
	Attempt  int    `json:"attempt"`
	Revision uint64 `json:"revision"`
	Stage    string `json:"stage"`
	Progress int    `json:"progress"`
}

// SubmitRequest 描述单个待提交任务的不可变输入快照。
type SubmitRequest struct {
	Kind         Kind
	BatchID      string
	BookID       string
	Name         string
	SourcePath   string
	Encoding     string
	MergeInputs  []merge.InputFile
	MergeOpts    merge.Options
	Recipe       libricore.Recipe
	Edits        libricore.Dispositions
	ManualSplits []libricore.ManualSplit
	Execution    *ExecutionSnapshot
}

// ExecutionSnapshot 冻结提交时的规则覆盖、源文件版本、章节校对签名或受管书籍导出快照目录。
type ExecutionSnapshot struct {
	Rules           []builtin.RuleDef      `json:"rules,omitempty"`
	Sources         []textio.SourceVersion `json:"sources,omitempty"`
	OutlineKey      string                 `json:"outlineKey,omitempty"`
	BookSnapshotDir string                 `json:"bookSnapshotDir,omitempty"`
}

// Summary 是用于任务目录索引、列表展示与实时状态广播的轻量任务摘要。
type Summary struct {
	ID                 string `json:"id"`
	BatchID            string `json:"batchId,omitempty"`
	BookID             string `json:"bookId,omitempty"`
	Kind               Kind   `json:"kind"`
	Name               string `json:"name"`
	Status             Status `json:"status"`
	Stage              string `json:"stage,omitempty"`
	Progress           int    `json:"progress"`
	Revision           uint64 `json:"revision"`
	Attempt            int    `json:"attempt"`
	PersistenceWarning bool   `json:"persistenceWarning,omitempty"`
	NeedsReview        bool   `json:"needsReview,omitempty"`
	OutputFormat       string `json:"outputFormat,omitempty"`
	SplitMode          string `json:"splitMode,omitempty"`
	OutputDir          string `json:"outputDir,omitempty"`
	FileCount          int    `json:"fileCount,omitempty"`
	TotalSize          int64  `json:"totalSize,omitempty"`
	ErrorCode          string `json:"errorCode,omitempty"`
	ErrorDetail        string `json:"errorDetail,omitempty"`
	CreatedAt          string `json:"createdAt"`
	UpdatedAt          string `json:"updatedAt"`
	FinishedAt         string `json:"finishedAt,omitempty"`
}

// Record 是按需读取的单任务完整详情（显式平铺摘要字段，确保跨语言绑定生成稳定）。
type Record struct {
	ID                 string                  `json:"id"`
	BatchID            string                  `json:"batchId,omitempty"`
	BookID             string                  `json:"bookId,omitempty"`
	Kind               Kind                    `json:"kind"`
	Name               string                  `json:"name"`
	Status             Status                  `json:"status"`
	Stage              string                  `json:"stage,omitempty"`
	Progress           int                     `json:"progress"`
	Revision           uint64                  `json:"revision"`
	Attempt            int                     `json:"attempt"`
	PersistenceWarning bool                    `json:"persistenceWarning,omitempty"`
	NeedsReview        bool                    `json:"needsReview,omitempty"`
	OutputFormat       string                  `json:"outputFormat,omitempty"`
	SplitMode          string                  `json:"splitMode,omitempty"`
	SourcePath         string                  `json:"sourcePath,omitempty"`
	Encoding           string                  `json:"encoding,omitempty"`
	MergeInputs        []merge.InputFile       `json:"mergeInputs,omitempty"`
	MergeOpts          merge.Options           `json:"mergeOpts,omitzero"`
	Recipe             libricore.Recipe        `json:"recipe"`
	Edits              libricore.Dispositions  `json:"edits,omitempty"`
	ManualSplits       []libricore.ManualSplit `json:"manualSplits,omitempty"`
	OutputDir          string                  `json:"outputDir,omitempty"`
	Files              []publish.PublishedFile `json:"files,omitempty"`
	FileCount          int                     `json:"fileCount,omitempty"`
	TotalSize          int64                   `json:"totalSize,omitempty"`
	ErrorCode          string                  `json:"errorCode,omitempty"`
	ErrorDetail        string                  `json:"errorDetail,omitempty"`
	CreatedAt          string                  `json:"createdAt"`
	UpdatedAt          string                  `json:"updatedAt"`
	FinishedAt         string                  `json:"finishedAt,omitempty"`
}

// Summary 将完整任务详情投影为轻量摘要。
func (r Record) Summary() Summary {
	fileCount := r.FileCount
	if fileCount == 0 && len(r.Files) > 0 {
		fileCount = len(r.Files)
	}
	outputFormat := r.OutputFormat
	if outputFormat == "" {
		outputFormat = string(r.Recipe.Output.Format)
	}
	splitMode := r.SplitMode
	if splitMode == "" {
		splitMode = string(r.Recipe.Split.Mode)
	}
	return Summary{
		ID:                 r.ID,
		BatchID:            r.BatchID,
		BookID:             r.BookID,
		Kind:               r.Kind,
		Name:               r.Name,
		Status:             r.Status,
		Stage:              r.Stage,
		Progress:           r.Progress,
		Revision:           r.Revision,
		Attempt:            r.Attempt,
		PersistenceWarning: r.PersistenceWarning,
		NeedsReview:        r.NeedsReview,
		OutputFormat:       outputFormat,
		SplitMode:          splitMode,
		OutputDir:          r.OutputDir,
		FileCount:          fileCount,
		TotalSize:          r.TotalSize,
		ErrorCode:          r.ErrorCode,
		ErrorDetail:        r.ErrorDetail,
		CreatedAt:          r.CreatedAt,
		UpdatedAt:          r.UpdatedAt,
		FinishedAt:         r.FinishedAt,
	}
}
