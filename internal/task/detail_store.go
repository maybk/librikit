package task

import (
	"encoding/json/v2"
	"errors"
	"io"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"librikit/internal/apperr"
	"librikit/internal/storage"
	"librikit/libricore"
	"librikit/libricore/merge"
	"librikit/libricore/publish"
)

const maxTaskDetailFileBytes = 32 * 1024 * 1024

// indexEntry 是保存在 state/tasks/index.json 中的轻量目录项，含活跃快照引用以支持零扫描孤儿清理。
type indexEntry struct {
	Summary     `json:",inline"`
	SnapshotDir string `json:"snapshotDir,omitempty"`
}

// storedDetail 是保存在 state/tasks/items/<taskId>.json 中的单任务完整配置与产物列表。
type storedDetail struct {
	SourcePath   string                  `json:"sourcePath,omitempty"`
	Encoding     string                  `json:"encoding,omitempty"`
	MergeInputs  []merge.InputFile       `json:"mergeInputs,omitempty"`
	MergeOpts    merge.Options           `json:"mergeOpts,omitzero"`
	Recipe       libricore.Recipe        `json:"recipe"`
	Edits        libricore.Dispositions  `json:"edits,omitempty"`
	ManualSplits []libricore.ManualSplit `json:"manualSplits,omitempty"`
	Execution    *ExecutionSnapshot      `json:"execution,omitempty"`
	Files        []publish.PublishedFile `json:"files,omitempty"`
}

func validateTaskID(id string) error {
	if err := storage.ValidateSafeID(id); err != nil {
		return apperr.Wrap(apperr.CodeInvalidConfig, "invalid task id", err).WithParam("id", id)
	}
	return nil
}

// isManagedSnapshotDir 校验快照目录必须直接位于 ~/.librikit/state/snapshots/<safeId> 之下，
// 防止被篡改的任务存储诱发任意目录读取或递归删除。
func isManagedSnapshotDir(rootDir, dir string) bool {
	if strings.TrimSpace(rootDir) == "" || strings.TrimSpace(dir) == "" {
		return false
	}
	baseRoot, err1 := filepath.Abs(filepath.Clean(storage.SnapshotsDir(rootDir)))
	target, err2 := filepath.Abs(filepath.Clean(dir))
	if err1 != nil || err2 != nil {
		return false
	}
	parent := filepath.Dir(target)
	name := filepath.Base(target)
	if storage.ValidateSafeID(name) != nil {
		return false
	}
	if runtime.GOOS == "windows" || runtime.GOOS == "darwin" {
		return strings.EqualFold(parent, baseRoot)
	}
	return parent == baseRoot
}

func detailFromRequest(req SubmitRequest) storedDetail {
	return storedDetail{
		SourcePath:   req.SourcePath,
		Encoding:     req.Encoding,
		MergeInputs:  slices.Clone(req.MergeInputs),
		MergeOpts:    req.MergeOpts,
		Recipe:       req.Recipe,
		Edits:        maps.Clone(req.Edits),
		ManualSplits: slices.Clone(req.ManualSplits),
		Execution:    cloneExecution(req.Execution),
	}
}

func summaryFromRequest(id string, req SubmitRequest, now string) Summary {
	name := strings.TrimSpace(req.Name)
	if name == "" && req.SourcePath != "" {
		base := filepath.Base(req.SourcePath)
		name = strings.TrimSuffix(base, filepath.Ext(base))
	}
	return Summary{
		ID:           id,
		BatchID:      req.BatchID,
		BookID:       req.BookID,
		Kind:         req.Kind,
		Name:         name,
		Status:       StatusQueued,
		Revision:     1,
		Attempt:      1,
		OutputFormat: string(req.Recipe.Output.Format),
		SplitMode:    string(req.Recipe.Split.Mode),
		CreatedAt:    now,
		UpdatedAt:    now,
	}
}

func cloneDetail(d storedDetail) storedDetail {
	d.MergeInputs = slices.Clone(d.MergeInputs)
	d.Edits = maps.Clone(d.Edits)
	d.ManualSplits = slices.Clone(d.ManualSplits)
	d.Execution = cloneExecution(d.Execution)
	d.Files = slices.Clone(d.Files)
	return d
}

func assembleRecord(s Summary, d storedDetail) Record {
	cloned := cloneDetail(d)
	fileCount := s.FileCount
	if fileCount == 0 && len(cloned.Files) > 0 {
		fileCount = len(cloned.Files)
	}
	outputFormat := s.OutputFormat
	if outputFormat == "" {
		outputFormat = string(cloned.Recipe.Output.Format)
	}
	splitMode := s.SplitMode
	if splitMode == "" {
		splitMode = string(cloned.Recipe.Split.Mode)
	}
	return Record{
		ID:                 s.ID,
		BatchID:            s.BatchID,
		BookID:             s.BookID,
		Kind:               s.Kind,
		Name:               s.Name,
		Status:             s.Status,
		Stage:              s.Stage,
		Progress:           s.Progress,
		Revision:           s.Revision,
		Attempt:            s.Attempt,
		PersistenceWarning: s.PersistenceWarning,
		NeedsReview:        s.NeedsReview,
		OutputFormat:       outputFormat,
		SplitMode:          splitMode,
		SourcePath:         cloned.SourcePath,
		Encoding:           cloned.Encoding,
		MergeInputs:        cloned.MergeInputs,
		MergeOpts:          cloned.MergeOpts,
		Recipe:             cloned.Recipe,
		Edits:              cloned.Edits,
		ManualSplits:       cloned.ManualSplits,
		OutputDir:          s.OutputDir,
		Files:              cloned.Files,
		FileCount:          fileCount,
		TotalSize:          s.TotalSize,
		ErrorCode:          s.ErrorCode,
		ErrorDetail:        s.ErrorDetail,
		CreatedAt:          s.CreatedAt,
		UpdatedAt:          s.UpdatedAt,
		FinishedAt:         s.FinishedAt,
	}
}

func writeTaskDetail(rootDir, taskID string, detail storedDetail) error {
	if strings.TrimSpace(rootDir) == "" {
		return nil
	}
	path, err := storage.TaskItemPath(rootDir, taskID)
	if err != nil {
		return apperr.Wrap(apperr.CodeInvalidConfig, "invalid task id", err).WithParam("id", taskID)
	}
	if err := storage.EnsurePrivateDir(filepath.Dir(path)); err != nil {
		return apperr.Wrap(apperr.CodeTaskStorage, "prepare task items directory", err)
	}
	if err := storage.WritePrivateFileFrom(path, func(w io.Writer) error {
		bw := &boundedHistoryWriter{writer: w, remaining: maxTaskDetailFileBytes}
		if err := json.MarshalWrite(bw, detail); err != nil {
			return err
		}
		_, err := bw.Write([]byte{'\n'})
		return err
	}); err != nil {
		if errors.Is(err, storage.ErrFileTooLarge) {
			return apperr.Wrap(apperr.CodeTaskStorage, "task detail exceeds storage limit", err)
		}
		return apperr.Wrap(apperr.CodeTaskStorage, "write task detail", err)
	}
	return nil
}

func readTaskDetail(rootDir, taskID string) (storedDetail, error) {
	if strings.TrimSpace(rootDir) == "" {
		return storedDetail{}, apperr.New(apperr.CodeTaskStorage, "task detail storage unavailable")
	}
	path, err := storage.TaskItemPath(rootDir, taskID)
	if err != nil {
		return storedDetail{}, apperr.Wrap(apperr.CodeInvalidConfig, "invalid task id", err).WithParam("id", taskID)
	}
	raw, err := storage.ReadRegularFileBounded(path, maxTaskDetailFileBytes)
	if err != nil {
		return storedDetail{}, apperr.Wrap(apperr.CodeTaskStorage, "read task detail", err)
	}
	var detail storedDetail
	if err := json.Unmarshal(storage.StripUTF8BOM(raw), &detail); err != nil {
		return storedDetail{}, apperr.Wrap(apperr.CodeTaskStorage, "parse task detail", err)
	}
	return detail, nil
}

func deleteTaskDetail(rootDir, taskID string) {
	if strings.TrimSpace(rootDir) == "" {
		return
	}
	if path, err := storage.TaskItemPath(rootDir, taskID); err == nil {
		_ = os.Remove(path)
	}
}

func deleteTaskDetails(rootDir string, ids []string) {
	for _, id := range ids {
		deleteTaskDetail(rootDir, id)
	}
}

func clearDetailBookSnapshot(rootDir, taskID string) {
	detail, err := readTaskDetail(rootDir, taskID)
	if err != nil || detail.Execution == nil || detail.Execution.BookSnapshotDir == "" {
		return
	}
	execCopy := cloneExecution(detail.Execution)
	execCopy.BookSnapshotDir = ""
	detail.Execution = execCopy
	_ = writeTaskDetail(rootDir, taskID, detail)
}

func cleanupOrphanDetails(rootDir string, knownIDs map[string]struct{}) {
	if strings.TrimSpace(rootDir) == "" {
		return
	}
	itemsDir := storage.TaskItemsDir(rootDir)
	if ok, err := storage.RegularDirExists(itemsDir); err != nil || !ok {
		return
	}
	entries, err := os.ReadDir(itemsDir)
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if strings.HasPrefix(name, ".") || !strings.HasSuffix(name, ".json") {
			continue
		}
		id := strings.TrimSuffix(name, ".json")
		if _, ok := knownIDs[id]; ok {
			continue
		}
		_ = os.Remove(filepath.Join(itemsDir, name))
	}
}
