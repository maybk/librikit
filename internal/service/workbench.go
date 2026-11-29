package service

import (
	"context"
	"path/filepath"
	"strings"
	"uuid"

	"librikit/internal/apperr"
	"librikit/internal/preset"
	"librikit/internal/session"
	"librikit/internal/task"
	"librikit/libricore"
	"librikit/libricore/clean"
	"librikit/libricore/merge"
	"librikit/libricore/pipeline"
	"librikit/libricore/textio"
)

// BatchSubmitRequest 描述批量处理页提交的多文件批处理参数。
type BatchSubmitRequest struct {
	Paths            []string                  `json:"paths"`
	RecipeID         string                    `json:"recipeId"`
	OutputOverride   *libricore.OutputLocation `json:"outputOverride,omitempty"`
	ConflictOverride string                    `json:"conflictOverride,omitempty"`
}

// MergeOpenRequest 描述合并页创建合并预览会话的参数。
type MergeOpenRequest struct {
	Name    string            `json:"name"`
	Files   []merge.InputFile `json:"files"`
	Options merge.Options     `json:"options"`
}

// ReadRangeResult 返回按需读取的原文片段及截断标志。
type ReadRangeResult struct {
	Text      string `json:"text"`
	Truncated bool   `json:"truncated"`
}

// ReadWindowResult 返回按整行边界分页读取的有界原文窗口（行号均为 0-based 闭区间）。
type ReadWindowResult struct {
	StartLine  int    `json:"startLine"`
	EndLine    int    `json:"endLine"`
	TotalLines int    `json:"totalLines"`
	Text       string `json:"text"`
	HasPrev    bool   `json:"hasPrev"`
	Truncated  bool   `json:"truncated"`
	NextLine   int    `json:"nextLine"`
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

// FilePreviewResult 返回合并页单文件快速首段预览（不占用工作台会话槽位）。
type FilePreviewResult struct {
	Path       string             `json:"path"`
	Name       string             `json:"name"`
	Encoding   libricore.Encoding `json:"encoding"`
	TotalLines int                `json:"totalLines"`
	Text       string             `json:"text"`
	Truncated  bool               `json:"truncated"`
}

// --- 工作台与预览会话 ---

func (s *Service) SupportedCharsets() []string {
	return textio.SupportedInputCharsets()
}

func (s *Service) BuiltinCleanRules() []clean.BuiltinDef {
	return clean.BuiltinDefs()
}

func (s *Service) SetSessionEncoding(ctx context.Context, sessionID, charset string, spec libricore.RecognitionSpec) (session.Snapshot, error) {
	snap, err := s.sessionMgr.SetEncoding(ctx, sessionID, charset, spec, s.presetStore.ExtraRuleDefs())
	if err != nil {
		return session.Snapshot{}, err
	}
	s.updateRecentSummaryFromSnapshot(snap)
	return snap, nil
}

func (s *Service) RecognizeSession(ctx context.Context, sessionID string, spec libricore.RecognitionSpec) (session.Snapshot, error) {
	snap, err := s.sessionMgr.Recognize(ctx, sessionID, spec, s.presetStore.ExtraRuleDefs())
	if err != nil {
		return session.Snapshot{}, err
	}
	s.updateRecentSummaryFromSnapshot(snap)
	return snap, nil
}

func (s *Service) SetSessionDispositions(sessionID string, updates map[string]libricore.Disposition) (session.Snapshot, error) {
	return s.sessionMgr.SetDispositions(sessionID, updates)
}

func (s *Service) EditSessionNode(sessionID, nodeID string, title *string, level *libricore.Level) (session.Snapshot, error) {
	return s.sessionMgr.EditNode(sessionID, nodeID, title, level)
}

func (s *Service) AddSessionManualSplit(sessionID string, line int, title string, level libricore.Level) (session.Snapshot, error) {
	return s.sessionMgr.AddManualSplit(sessionID, line, title, level)
}

func (s *Service) RemoveSessionManualSplit(sessionID string, line int) (session.Snapshot, error) {
	return s.sessionMgr.RemoveManualSplit(sessionID, line)
}

func (s *Service) PreviewSessionClean(ctx context.Context, sessionID string, spec libricore.CleanSpec, fullScan bool) (session.Snapshot, error) {
	resolved, _, err := s.presetStore.ResolveRecipe(libricore.Recipe{Version: libricore.RecipeVersion, Clean: spec, Output: libricore.DefaultRecipe().Output})
	if err != nil {
		return session.Snapshot{}, err
	}
	return s.sessionMgr.PreviewClean(ctx, sessionID, resolved.Clean, fullScan)
}

func (s *Service) PreviewSessionPlan(ctx context.Context, sessionID string, recipe libricore.Recipe) (session.Snapshot, error) {
	resolved, extra, err := s.presetStore.ResolveRecipe(recipe)
	if err != nil {
		return session.Snapshot{}, err
	}
	return s.sessionMgr.PreviewPlan(ctx, sessionID, resolved, extra)
}

func (s *Service) PreviewSessionOutput(
	ctx context.Context,
	sessionID string,
	recipe libricore.Recipe,
	fileIndex int,
	isTOC bool,
	maxBytes int,
) (OutputPreviewResult, error) {
	resolved, extra, err := s.presetStore.ResolveRecipe(recipe)
	if err != nil {
		return OutputPreviewResult{}, err
	}
	res, err := s.sessionMgr.PreviewOutput(ctx, sessionID, resolved, extra, fileIndex, isTOC, maxBytes)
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

func (s *Service) ReadSessionRange(sessionID string, rng libricore.Range, maxBytes int) (ReadRangeResult, error) {
	text, trunc, err := s.sessionMgr.ReadRange(sessionID, rng, maxBytes)
	if err != nil {
		return ReadRangeResult{}, err
	}
	return ReadRangeResult{Text: text, Truncated: trunc}, nil
}

func (s *Service) ReadSessionWindow(
	sessionID string,
	rng libricore.Range,
	fromLine, maxLines, maxBytes int,
) (ReadWindowResult, error) {
	win, err := s.sessionMgr.ReadWindow(sessionID, rng, fromLine, maxLines, maxBytes)
	if err != nil {
		return ReadWindowResult{}, err
	}
	return ReadWindowResult{
		StartLine:  win.StartLine,
		EndLine:    win.EndLine,
		TotalLines: win.TotalLines,
		Text:       win.Text,
		HasPrev:    win.HasPrev,
		Truncated:  win.Truncated,
		NextLine:   win.NextLine,
	}, nil
}

func (s *Service) ExecuteSession(ctx context.Context, sessionID string, recipe libricore.Recipe) (task.Record, error) {
	// 确保任务调度循环已启动（单测或早期调用兜底）。
	s.taskMgr.Start()

	resolved, extra, err := s.presetStore.ResolveRecipe(recipe)
	if err != nil {
		return task.Record{}, err
	}
	// 先做一次规划预检，拦截阻断性错误（如悬空并入、同源覆盖、空过滤）。
	payload, err := s.sessionMgr.PreflightExecute(ctx, sessionID, resolved, extra)
	if err != nil {
		return task.Record{}, err
	}
	kind := task.KindSingle
	if payload.IsMerge {
		kind = task.KindMerge
	}
	return s.taskMgr.Submit(task.SubmitRequest{
		Kind:         kind,
		Name:         payload.Name,
		SourcePath:   payload.SourcePath,
		Encoding:     payload.Encoding,
		MergeInputs:  payload.MergeInputs,
		MergeOpts:    payload.MergeOpts,
		Recipe:       payload.Recipe,
		Edits:        payload.Edits,
		ManualSplits: payload.ManualSplits,
		Execution:    &task.ExecutionSnapshot{Rules: extra, Sources: payload.Sources, OutlineKey: payload.OutlineKey},
	})
}

func (s *Service) CloseSession(sessionID string) error {
	return s.sessionMgr.Close(sessionID)
}

// --- 合并 ---

const (
	mergeFilePreviewMaxLines = 80
	mergeFilePreviewMaxBytes = 16 * 1024
)

func (s *Service) ScanMergeFiles(ctx context.Context, paths []string) ([]merge.ScannedFile, error) {
	return merge.Scan(ctx, paths)
}

func (s *Service) PreviewMergeFile(ctx context.Context, path, encoding string) (FilePreviewResult, error) {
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

func (s *Service) OpenMergeSession(ctx context.Context, req MergeOpenRequest) (session.Snapshot, error) {
	spec := s.defaultRecognitionSpec()
	return s.sessionMgr.OpenMerge(ctx, pipeline.MergeInput{
		Name:    req.Name,
		Files:   req.Files,
		Options: req.Options,
	}, spec, s.presetStore.ExtraRuleDefs())
}

// --- 任务队列与批量 ---

func (s *Service) ListTasks() ([]task.Record, error) {
	return s.taskMgr.List(), s.taskMgr.LoadError()
}

func (s *Service) GetTask(id string) (task.Record, error) {
	return s.taskMgr.Get(id)
}

func (s *Service) SubmitBatchTasks(ctx context.Context, req BatchSubmitRequest) ([]task.Record, error) {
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
	recipe, rules, err := s.presetStore.ResolveRecipe(recipe)
	if err != nil {
		return nil, err
	}

	scanned, err := merge.Scan(ctx, req.Paths)
	if err != nil {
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

func (s *Service) CancelTask(id string) (task.Record, error) {
	return s.taskMgr.Cancel(id)
}

func (s *Service) RetryTask(id string) (task.Record, error) {
	s.taskMgr.Start()
	return s.taskMgr.Retry(id)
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
	return s.presetStore.PreviewImport([]byte(rawJSON))
}

func (s *Service) ConfirmImportPresets(rawJSON, onConflict string) (preset.ImportResult, error) {
	return s.presetStore.ConfirmImport([]byte(rawJSON), onConflict)
}

func (s *Service) RestoreDefaultPresets() error {
	return s.presetStore.RestoreDefaults()
}

func (s *Service) defaultRecognitionSpec() libricore.RecognitionSpec {
	cfg, err := s.settingsStore.Get()
	if err == nil && cfg.DefaultRecipe != "" {
		if item, pErr := s.presetStore.Get(cfg.DefaultRecipe); pErr == nil && item.Kind == preset.KindRecipe && item.Recognition != nil {
			return *item.Recognition
		}
	}
	return libricore.DefaultRecipe().Recognition
}
