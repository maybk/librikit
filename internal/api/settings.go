// Package api 是 Wails 服务薄适配层，仅做参数转发与跨包编排。
package api

import (
	"librikit/internal/service"
	"librikit/internal/settings"
)

// SettingsAPI 暴露给前端的应用设置读写接口。
type SettingsAPI struct {
	svc      *service.Service
	onChange func(settings.Settings)
}

// NewSettingsAPI 创建设置 Wails 服务。
func NewSettingsAPI(svc *service.Service, onChange func(settings.Settings)) *SettingsAPI {
	return &SettingsAPI{
		svc:      svc,
		onChange: onChange,
	}
}

// Get 返回当前生效的应用设置。
func (a *SettingsAPI) Get() (settings.Settings, error) {
	return a.svc.GetSettings()
}

// Update 校验并保存局部设置变更，成功后触发回调广播与托盘刷新。
func (a *SettingsAPI) Update(patch settings.Patch) (settings.Settings, error) {
	updated, err := a.svc.UpdateSettings(patch)
	if err == nil && a.onChange != nil {
		a.onChange(updated)
	}
	return updated, err
}
