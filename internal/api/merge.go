package api

import (
	"context"

	"librikit/internal/library"
	"librikit/internal/service"
	"librikit/libricore/merge"
)

// MergeAPI 暴露给前端的多文件扫描、单文件首段预览与合并入库入口。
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

func (a *MergeAPI) ImportMerged(req service.MergeOpenRequest) (library.BookState, error) {
	return a.svc.ImportMergedBook(context.Background(), req)
}
