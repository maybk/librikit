package service

import (
	"context"
	"path/filepath"
	"strings"
	"uuid"

	"librikit/internal/apperr"
	"librikit/internal/library"
	"librikit/internal/preset"
	"librikit/internal/session"
	"librikit/internal/storage"
	"librikit/internal/task"
	"librikit/libricore"
	"librikit/libricore/clean"
	"librikit/libricore/merge"
	"librikit/libricore/textio"
)

// BatchSubmitRequest 描述批量处理页提交的多文件批处理参数。
type BatchSubmitRequest struct {
	Paths            []string                  `json:"paths"`
	RecipeID         string                    `json:"recipeId"`
	OutputOverride   *libricore.OutputLocation `json:"outputOverride,omitempty"`
	ConflictOverride string                    `json:"conflictOverride,omitempty"`
}

// MergeOpenRequest 描述合并页创建合并书籍的参数。
type MergeOpenRequest struct {
	Name    string            `json:"name"`
	Files   []merge.InputFile `json:"files"`
	Options merge.Options     `json:"options"`
}

// OutputPreviewResult 返回单个待输出文件经完整渲染管线生成的前段预览与元信息。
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

// FilePreviewResult 返回合并页单文件快速首段预览（不占用工作台计算缓存槽位）。
type FilePreviewResult struct {
	Path       string             `json:"path"`
	Name       string             `json:"name"`
	Encoding   libricore.Encoding `json:"encoding"`
	TotalLines int                `json:"totalLines"`
	Text       string             `json:"text"`
	Truncated  bool               `json:"truncated"`
}

// --- 工作台预览、规划与导出 ---

func (s *Service) SupportedCharsets() []string {
	return textio.SupportedInputCharsets()
}

func (s *Service) BuiltinCleanRules() []clean.BuiltinDef {
	return clean.BuiltinDefs()
}

func (s *Service) PreviewBookPlan(ctx context.Context, bookID string, recipe libricore.Recipe) (session.PlanResult, error) {
	resolved, extra, err := s.presetStore.ResolveRecipe(recipe)
	if err != nil {
		return session.PlanResult{}, err
	}
	if err := s.guardOutputLocation(resolved.Output.Location); err != nil {
		return session.PlanResult{BookID: bookID}, err
	}
	return s.sessionMgr.PreviewPlan(ctx, bookID, resolved, extra, s.fallbackOutputDir(recipe))
}

func (s *Service) PreviewBookOutput(
	ctx context.Context,
	bookID string,
	recipe libricore.Recipe,
	fileIndex int,
	isTOC bool,
	maxBytes int,
) (OutputPreviewResult, error) {
	resolved, extra, err := s.presetStore.ResolveRecipe(recipe)
	if err != nil {
		return OutputPreviewResult{}, err
	}
	if err := s.guardOutputLocation(resolved.Output.Location); err != nil {
		return OutputPreviewResult{}, err
	}
	res, err := s.sessionMgr.PreviewOutput(ctx, bookID, resolved, extra, s.fallbackOutputDir(recipe), fileIndex, isTOC, maxBytes)
	if err != nil {
		return OutputPreviewResult{}, err
	}
	return OutputPreviewResult{
		FileIndex:    res.FileIndex,
		FileName:     res.FileName,
		IsTOC:        res.IsTOC,
		Format:       res.Format,
		Encoding:     res.Encoding,
		LineEnding:   res.LineEnding,
		Text:         res.Text,
		Truncated:    res.Truncated,
		EstimatedLen: res.EstimatedLen,
		Chapters:     res.Chapters,
		FirstTitle:   res.FirstTitle,
		LastTitle:    res.LastTitle,
	}, nil
}

// ExecuteBookExport 先预检规划并冻结受管书籍当前活跃章节到独立快照目录，再提交至后台任务队列。
func (s *Service) ExecuteBookExport(ctx context.Context, bookID string, recipe libricore.Recipe) (task.Summary, error) {
	s.taskMgr.Start()

	resolved, extra, err := s.presetStore.ResolveRecipe(recipe)
	if err != nil {
		return task.Summary{}, err
	}
	if err := s.guardOutputLocation(resolved.Output.Location); err != nil {
		return task.Summary{}, err
	}
	fallbackDir := s.fallbackOutputDir(resolved)
	if err := s.sessionMgr.PreflightExport(ctx, bookID, resolved, extra, fallbackDir); err != nil {
		return task.Summary{}, err
	}
	_ = s.libraryMgr.SaveBookRecipe(bookID, recipe)

	snapshotDir, state, releaseSnapshot, err := s.freezeBookExportSnapshot(ctx, bookID, resolved)
	if err != nil {
		return task.Summary{}, err
	}
	defer releaseSnapshot()

	summary, err := s.taskMgr.Submit(task.SubmitRequest{
		Kind:       task.KindSingle,
		BookID:     bookID,
		Name:       state.Book.Name,
		SourcePath: state.Book.Source.OriginPath,
		Encoding:   state.Book.Source.Encoding.Charset,
		Recipe:     resolved,
		Execution: &task.ExecutionSnapshot{
			Rules:           extra,
			BookSnapshotDir: snapshotDir,
		},
	})
	if err != nil {
		_ = removeDirQuietly(snapshotDir)
		return task.Summary{}, err
	}
	return summary, nil
}

func (s *Service) freezeBookExportSnapshot(ctx context.Context, bookID string, recipe libricore.Recipe) (string, library.BookState, func(), error) {
	snapshotDir := filepath.Join(storage.SnapshotsDir(s.rootDir), uuid.NewV7().String())
	release := s.trackInFlightSnapshot(snapshotDir)
	input, state, err := s.libraryMgr.FreezeChaptersInput(ctx, bookID, s.fallbackOutputDir(recipe), snapshotDir)
	if err != nil {
		release()
		return "", library.BookState{}, nil, err
	}
	if err := task.WriteBookSnapshot(snapshotDir, input); err != nil {
		_ = removeDirQuietly(snapshotDir)
		release()
		return "", library.BookState{}, nil, err
	}
	return snapshotDir, state, release, nil
}

func (s *Service) fallbackOutputDir(recipe libricore.Recipe) string {
	if recipe.Output.Location.Mode == libricore.OutputLocationCustom {
		if path := strings.TrimSpace(recipe.Output.Location.Path); path != "" && !s.isInsideDataDir(path) {
			return path
		}
		return ""
	}
	for _, dir := range s.outputDirs.List() {
		if !s.isInsideDataDir(dir) {
			return dir
		}
	}
	return ""
}

// --- 合并扫描与单文件快速预览 ---

const (
	mergeFilePreviewMaxLines = 80
	mergeFilePreviewMaxBytes = 16 * 1024
)

func (s *Service) ScanMergeFiles(ctx context.Context, paths []string) ([]merge.ScannedFile, error) {
	if err := s.guardExternalPaths(paths); err != nil {
		return nil, err
	}
	scanned, err := merge.Scan(ctx, paths)
	if err != nil {
		return nil, err
	}
	if err := s.guardScannedFiles(scanned); err != nil {
		return nil, err
	}
	return scanned, nil
}

func (s *Service) PreviewMergeFile(ctx context.Context, path, encoding string) (FilePreviewResult, error) {
	if err := s.guardExternalPath(path); err != nil {
		return FilePreviewResult{}, err
	}
	head, err := textio.PreviewHead(ctx, path, encoding, mergeFilePreviewMaxLines, mergeFilePreviewMaxBytes)
	if err != nil {
		return FilePreviewResult{}, err
	}
	return FilePreviewResult{
		Path:       head.Path,
		Name:       head.Name,
		Encoding:   head.Encoding,
		TotalLines: head.TotalLines,
		Text:       head.Text,
		Truncated:  head.Truncated,
	}, nil
}

// --- 任务队列与批量 ---

func (s *Service) ListTasks() ([]task.Summary, error) {
	return s.localizeTaskSummaries(s.taskMgr.List()), s.taskMgr.LoadError()
}

func (s *Service) GetTask(id string) (task.Record, error) {
	rec, err := s.taskMgr.Get(id)
	if err != nil {
		return rec, err
	}
	return s.localizeTaskRecord(rec), nil
}

func (s *Service) SubmitBatchTasks(ctx context.Context, req BatchSubmitRequest) ([]task.Summary, error) {
	s.taskMgr.Start()
	if len(req.Paths) == 0 {
		return nil, apperr.New(apperr.CodeInputEmpty, "batch requires at least one file")
	}
	item, err := s.presetStore.Get(req.RecipeID)
	if err != nil {
		return nil, err
	}
	if item.Kind != preset.KindRecipe {
		return nil, apperr.New(apperr.CodePresetInvalid, "selected preset is not a recipe")
	}
	if len(item.BrokenRefs) > 0 {
		return nil, apperr.New(apperr.CodePresetInvalid, "recipe has broken preset references")
	}

	recipe := item.ToRecipe()
	if req.OutputOverride != nil {
		recipe.Output.Location = *req.OutputOverride
	}
	if strings.TrimSpace(req.ConflictOverride) != "" {
		recipe.Output.Conflict = req.ConflictOverride
	}
	if err := recipe.Validate(); err != nil {
		return nil, err
	}
	if err := s.guardExternalPaths(req.Paths); err != nil {
		return nil, err
	}
	if err := s.guardOutputLocation(recipe.Output.Location); err != nil {
		return nil, err
	}
	recipe, rules, err := s.presetStore.ResolveRecipe(recipe)
	if err != nil {
		return nil, err
	}

	scanned, err := merge.Scan(ctx, req.Paths)
	if err != nil {
		return nil, err
	}
	if err := s.guardScannedFiles(scanned); err != nil {
		return nil, err
	}
	if len(scanned) == 0 {
		return nil, apperr.New(apperr.CodeInputEmpty, "no supported text or markdown files found")
	}

	batchID := uuid.NewV7().String()
	reqs := make([]task.SubmitRequest, 0, len(scanned))
	for _, f := range scanned {
		base := filepath.Base(f.Path)
		sources, err := textio.CaptureSourceVersions([]string{f.Path})
		if err != nil {
			return nil, err
		}
		reqs = append(reqs, task.SubmitRequest{
			Kind:       task.KindBatch,
			BatchID:    batchID,
			Name:       strings.TrimSuffix(base, filepath.Ext(base)),
			SourcePath: f.Path,
			Recipe:     recipe,
			Execution:  &task.ExecutionSnapshot{Rules: rules, Sources: sources},
		})
	}
	return s.taskMgr.SubmitMany(reqs)
}

func (s *Service) CancelTask(id string) (task.Summary, error) {
	sum, err := s.taskMgr.Cancel(id)
	if err != nil {
		return sum, err
	}
	return s.localizeTaskSummary(sum), nil
}

func (s *Service) RetryTask(id string) (task.Summary, error) {
	s.taskMgr.Start()
	sum, err := s.taskMgr.Retry(id)
	if err != nil {
		return sum, err
	}
	return s.localizeTaskSummary(sum), nil
}

func (s *Service) DeleteTask(id string) error {
	return s.taskMgr.Delete(id)
}

func (s *Service) ClearFinishedTasks() (int, error) {
	return s.taskMgr.ClearFinished()
}

// --- 预设库 ---

func (s *Service) ListPresets(kind string) []preset.Item {
	return s.presetStore.List(kind)
}

func (s *Service) GetPreset(id string) (preset.Item, error) {
	return s.presetStore.Get(id)
}

func (s *Service) SavePreset(item preset.Item) (preset.Item, error) {
	if item.Kind == preset.KindRecipe && item.Output != nil {
		if err := s.guardOutputLocation(item.Output.Location); err != nil {
			return preset.Item{}, err
		}
	}
	return s.presetStore.Save(item)
}

func (s *Service) ReorderPresets(kind string, orderedIDs []string) ([]preset.Item, error) {
	return s.presetStore.Reorder(kind, orderedIDs)
}

func (s *Service) DeletePreset(id string) error {
	return s.presetStore.Delete(id)
}

func (s *Service) DuplicatePreset(id, newName string) (preset.Item, error) {
	return s.presetStore.Duplicate(id, newName)
}

func (s *Service) TestPresetRule(item preset.Item, sampleText string) ([]preset.RuleMatchHit, error) {
	return preset.TestRule(item, sampleText)
}

func (s *Service) ExportPresets(ids []string, includeRefs bool) (string, error) {
	raw, err := s.presetStore.Export(ids, includeRefs)
	if err != nil {
		return "", err
	}
	return string(raw), nil
}

func (s *Service) PreviewImportPresets(rawJSON string) ([]preset.ImportPreviewEntry, error) {
	entries, err := s.presetStore.PreviewImport([]byte(rawJSON))
	if err != nil {
		return nil, err
	}
	s.localizeImportPreviewEntries(entries)
	return entries, nil
}

func (s *Service) ConfirmImportPresets(rawJSON, onConflict string) (preset.ImportResult, error) {
	return s.presetStore.ConfirmImport([]byte(rawJSON), onConflict)
}

func (s *Service) RestoreDefaultPresets() error {
	return s.presetStore.RestoreDefaults()
}

func removeDirQuietly(dir string) error {
	if strings.TrimSpace(dir) == "" {
		return nil
	}
	return storage.RemoveAllWithRetry(dir)
}
