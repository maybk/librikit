package api

import (
	"context"

	"librikit/internal/service"
	"librikit/internal/session"
	"librikit/libricore/merge"
)

// MergeAPI 暴露给前端的多文件扫描与合并预览会话入口。
type MergeAPI struct {
	svc *service.Service
}

// NewMergeAPI 创建合并 Wails 服务。
func NewMergeAPI(svc *service.Service) *MergeAPI {
	return &MergeAPI{svc: svc}
}

func (a *MergeAPI) Scan(paths []string) ([]merge.ScannedFile, error) {
	return a.svc.ScanMergeFiles(context.Background(), paths)
}

func (a *MergeAPI) PreviewFile(path, encoding string) (service.FilePreviewResult, error) {
	return a.svc.PreviewMergeFile(context.Background(), path, encoding)
}

func (a *MergeAPI) Open(req service.MergeOpenRequest) (session.Snapshot, error) {
	return a.svc.OpenMergeSession(context.Background(), req)
}
