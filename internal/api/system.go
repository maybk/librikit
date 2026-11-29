package api

import (
	"librikit/internal/apperr"
	"librikit/internal/service"
	"librikit/internal/update"
)

// SystemHandlers 聚合由桌面运行时注入的系统对话框与浏览器打开回调。
type SystemHandlers struct {
	OpenURL       func(string) error
	PickFiles     func() ([]string, error)
	PickDirectory func() (string, error)
}

// SystemAPI 暴露给前端的应用信息、文件对话框、文件管理器跳转与官方仓库打开接口。
type SystemAPI struct {
	svc      *service.Service
	handlers SystemHandlers
}

// NewSystemAPI 创建系统 Wails 服务。
func NewSystemAPI(svc *service.Service, handlers SystemHandlers) *SystemAPI {
	return &SystemAPI{
		svc:      svc,
		handlers: handlers,
	}
}

// GetAppInfo 返回客户端版本、运行平台、数据目录与系统语言信息。
func (a *SystemAPI) GetAppInfo() service.AppInfo {
	return a.svc.GetAppInfo()
}

// PickFiles 打开原生文件选择对话框，返回选中的文件路径列表。
func (a *SystemAPI) PickFiles() ([]string, error) {
	if a.handlers.PickFiles == nil {
		return nil, apperr.New(apperr.CodeInternal, "file picker is not configured")
	}
	return a.handlers.PickFiles()
}

// PickDirectory 打开原生目录选择对话框，返回选中的目录路径（取消时返回空字符串）。
func (a *SystemAPI) PickDirectory() (string, error) {
	if a.handlers.PickDirectory == nil {
		return "", apperr.New(apperr.CodeInternal, "directory picker is not configured")
	}
	return a.handlers.PickDirectory()
}

// Reveal 在系统文件管理器中定位并高亮指定文件或目录。
func (a *SystemAPI) Reveal(path string) error {
	return a.svc.RevealPath(path)
}

// OpenPath 使用系统默认程序打开指定路径。
func (a *SystemAPI) OpenPath(path string) error {
	return a.svc.OpenPath(path)
}

// OpenLogsDir 使用系统文件管理器打开本地日志目录。
func (a *SystemAPI) OpenLogsDir() error {
	return a.svc.OpenLogsDir()
}

// OpenDataDir 使用系统文件管理器打开本地数据根目录。
func (a *SystemAPI) OpenDataDir() error {
	return a.svc.OpenDataDir()
}

// OpenRepository 在默认浏览器中打开官方 GitHub 仓库主页。
func (a *SystemAPI) OpenRepository() error {
	if a.handlers.OpenURL == nil {
		return apperr.New(apperr.CodeInternal, "browser opener is not configured")
	}
	return a.handlers.OpenURL(update.RepositoryURL())
}
