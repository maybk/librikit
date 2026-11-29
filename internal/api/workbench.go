package api

import (
	"context"

	"librikit/internal/apperr"
	"librikit/internal/i18n"
	"librikit/internal/service"
	"librikit/internal/session"
	"librikit/internal/storage"
	"librikit/internal/task"
	"librikit/libricore"
	"librikit/libricore/clean"
)

// WorkbenchAPI 暴露给前端的单文件与合并预览会话操作接口。
type WorkbenchAPI struct {
	svc             *service.Service
	onSessionUpdate func(sessionID string, revision uint64, part string)
}

// NewWorkbenchAPI 创建工作台 Wails 服务。
func NewWorkbenchAPI(svc *service.Service, onSessionUpdate func(string, uint64, string)) *WorkbenchAPI {
	return &WorkbenchAPI{svc: svc, onSessionUpdate: onSessionUpdate}
}

func (a *WorkbenchAPI) SupportedCharsets() []string {
	return a.svc.SupportedCharsets()
}

func (a *WorkbenchAPI) BuiltinCleanRules() []clean.BuiltinDef {
	return a.svc.BuiltinCleanRules()
}

func (a *WorkbenchAPI) ListRecent() []storage.RecentFile {
	return a.svc.ListRecentFiles()
}

func (a *WorkbenchAPI) RemoveRecent(path string) ([]storage.RecentFile, error) {
	return a.svc.RemoveRecentFile(path)
}

func (a *WorkbenchAPI) ClearRecent() error {
	return a.svc.ClearRecentFiles()
}

func (a *WorkbenchAPI) ParseBookFilename(path string) storage.BookMetadataPatch {
	return a.svc.ParseBookFilename(path)
}

func (a *WorkbenchAPI) UpdateRecentMetadata(path string, patch storage.BookMetadataPatch) ([]storage.RecentFile, error) {
	return a.svc.UpdateRecentMetadata(path, patch)
}

func (a *WorkbenchAPI) AddRecentBook(path string, meta storage.BookMetadataPatch) ([]storage.RecentFile, error) {
	return a.svc.AddRecentBook(context.Background(), path, meta)
}

func (a *WorkbenchAPI) Open(path, encoding string) (session.Snapshot, error) {
	return a.svc.OpenWorkbenchFile(context.Background(), path, encoding)
}

func (a *WorkbenchAPI) SetEncoding(sessionID, charset string, spec libricore.RecognitionSpec) (session.Snapshot, error) {
	snap, err := a.svc.SetSessionEncoding(context.Background(), sessionID, charset, spec)
	if err == nil {
		a.notify(snap.ID, snap.Revision, "encoding")
	}
	return snap, err
}

func (a *WorkbenchAPI) Recognize(sessionID string, spec libricore.RecognitionSpec) (session.Snapshot, error) {
	snap, err := a.svc.RecognizeSession(context.Background(), sessionID, spec)
	if err == nil {
		a.notify(snap.ID, snap.Revision, "outline")
	}
	return snap, err
}

func (a *WorkbenchAPI) SetDispositions(sessionID string, updates map[string]libricore.Disposition) (session.Snapshot, error) {
	snap, err := a.svc.SetSessionDispositions(sessionID, updates)
	if err == nil {
		a.notify(snap.ID, snap.Revision, "outline")
	}
	return snap, err
}

func (a *WorkbenchAPI) EditNode(sessionID, nodeID string, title *string, level *libricore.Level) (session.Snapshot, error) {
	snap, err := a.svc.EditSessionNode(sessionID, nodeID, title, level)
	if err == nil {
		a.notify(snap.ID, snap.Revision, "outline")
	}
	return snap, err
}

func (a *WorkbenchAPI) AddManualSplit(sessionID string, line int, title string, level libricore.Level) (session.Snapshot, error) {
	snap, err := a.svc.AddSessionManualSplit(sessionID, line, title, level)
	if err == nil {
		a.notify(snap.ID, snap.Revision, "outline")
	}
	return snap, err
}

func (a *WorkbenchAPI) RemoveManualSplit(sessionID string, line int) (session.Snapshot, error) {
	snap, err := a.svc.RemoveSessionManualSplit(sessionID, line)
	if err == nil {
		a.notify(snap.ID, snap.Revision, "outline")
	}
	return snap, err
}

func (a *WorkbenchAPI) PreviewClean(sessionID string, spec libricore.CleanSpec, fullScan bool) (session.Snapshot, error) {
	snap, err := a.svc.PreviewSessionClean(context.Background(), sessionID, spec, fullScan)
	if err == nil {
		a.notify(snap.ID, snap.Revision, "clean")
	}
	return snap, err
}

func (a *WorkbenchAPI) PreviewPlan(sessionID string, recipe libricore.Recipe) (session.Snapshot, error) {
	snap, err := a.svc.PreviewSessionPlan(context.Background(), sessionID, recipe)
	if snap.ID != "" {
		a.notify(snap.ID, snap.Revision, "plan")
	}
	if err != nil && snap.ID != "" {
		code := apperr.CodeOf(err)
		if code != apperr.CodeCanceled && code != apperr.CodeNotFound && code != apperr.CodeInternal {
			// 领域级规划阻断（过滤为空、悬空并入、同源覆盖、命名模板非法等）通过 Snapshot.PlanError 呈现，
			// 不作为 RPC error 抛给 Wails（避免 Promise reject 丢弃已更新的 revision/plan 快照与误弹 Toast）。
			loc := i18n.LocalizeError(apperr.From(err), a.svc.Language())
			if loc != nil && loc.Message != "" {
				snap.PlanError = loc.Message
			} else if loc != nil && loc.Title != "" {
				snap.PlanError = loc.Title
			}
			return snap, nil
		}
	}
	return snap, err
}

func (a *WorkbenchAPI) ReadRange(sessionID string, rng libricore.Range, maxBytes int) (service.ReadRangeResult, error) {
	return a.svc.ReadSessionRange(sessionID, rng, maxBytes)
}

func (a *WorkbenchAPI) ReadWindow(sessionID string, rng libricore.Range, fromLine, maxLines, maxBytes int) (service.ReadWindowResult, error) {
	return a.svc.ReadSessionWindow(sessionID, rng, fromLine, maxLines, maxBytes)
}

func (a *WorkbenchAPI) PreviewOutput(sessionID string, recipe libricore.Recipe, fileIndex int, isTOC bool, maxBytes int) (service.OutputPreviewResult, error) {
	return a.svc.PreviewSessionOutput(context.Background(), sessionID, recipe, fileIndex, isTOC, maxBytes)
}

func (a *WorkbenchAPI) Execute(sessionID string, recipe libricore.Recipe) (task.Record, error) {
	return a.svc.ExecuteSession(context.Background(), sessionID, recipe)
}

func (a *WorkbenchAPI) Close(sessionID string) error {
	return a.svc.CloseSession(sessionID)
}

func (a *WorkbenchAPI) notify(sessionID string, revision uint64, part string) {
	if a.onSessionUpdate != nil {
		a.onSessionUpdate(sessionID, revision, part)
	}
}
