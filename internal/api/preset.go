package api

import (
	"librikit/internal/preset"
	"librikit/internal/service"
)

// PresetAPI 暴露给前端的四类预设管理、规则实时测试、导入导出与恢复默认接口。
type PresetAPI struct {
	svc *service.Service
}

// NewPresetAPI 创建预设库 Wails 服务。
func NewPresetAPI(svc *service.Service) *PresetAPI {
	return &PresetAPI{svc: svc}
}

func (a *PresetAPI) List(kind string) []preset.Item {
	return a.svc.ListPresets(kind)
}

func (a *PresetAPI) Get(id string) (preset.Item, error) {
	return a.svc.GetPreset(id)
}

func (a *PresetAPI) Save(item preset.Item) (preset.Item, error) {
	return a.svc.SavePreset(item)
}

func (a *PresetAPI) Reorder(kind string, orderedIDs []string) ([]preset.Item, error) {
	return a.svc.ReorderPresets(kind, orderedIDs)
}

func (a *PresetAPI) Delete(id string) error {
	return a.svc.DeletePreset(id)
}

func (a *PresetAPI) Duplicate(id, newName string) (preset.Item, error) {
	return a.svc.DuplicatePreset(id, newName)
}

func (a *PresetAPI) TestRule(item preset.Item, sampleText string) ([]preset.RuleMatchHit, error) {
	return a.svc.TestPresetRule(item, sampleText)
}

func (a *PresetAPI) Export(ids []string, includeRefs bool) (string, error) {
	return a.svc.ExportPresets(ids, includeRefs)
}

func (a *PresetAPI) PreviewImport(rawJSON string) ([]preset.ImportPreviewEntry, error) {
	return a.svc.PreviewImportPresets(rawJSON)
}

func (a *PresetAPI) ConfirmImport(rawJSON, onConflict string) (preset.ImportResult, error) {
	return a.svc.ConfirmImportPresets(rawJSON, onConflict)
}

func (a *PresetAPI) RestoreDefaults() error {
	return a.svc.RestoreDefaultPresets()
}
