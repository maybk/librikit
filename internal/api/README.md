# 桌面服务入口 (`internal/api`)

向 Wails 暴露桌面服务接口，仅做参数转发、原生对话框调起与跨包编排，不承载具体领域逻辑。

## 目录结构

- `settings.go`：读取与局部更新应用设置入口（`SettingsAPI`），并在保存后推送 `settings:changed` 事件。
- `system.go`：系统信息、目录打开、路径定位、原生文件/目录选择对话框与官方仓库跳转入口（`SystemAPI`）。
- `update.go`：更新状态读取、独立更新窗口唤起、版本检查、下载/取消/安装与官方 Release 跳转入口（`UpdateAPI`）。
- `workbench.go`：受管书库管理、书籍会话打开、章节窗口/编辑读写、拆章/并章/删章回收站、重切影响检查、全书清洗、输出预览与导出入口（`WorkbenchAPI`）。
- `merge.go`：多文件扫描、单文件预览与合并导入受管书库入口（`MergeAPI`）。
- `task.go`：任务列表查询、批量提交、取消、重试与清理入口（`TaskAPI`）。
- `preset.go`：四类预设增删改查、实时规则测试、导入导出与恢复默认入口（`PresetAPI`）。
- `architecture_test.go`：跨包依赖边界静态守卫测试。
- `file_budget_test.go`：Go 源码与测试文件单文件行数与职责命名守卫测试。
- `api_test.go`：Wails 服务入口参数转发与错误契约回归测试。

## 开发规范

- **职责边界**：通过注入的 `service`、`update` 等子包完成业务操作，严禁直接读写本地文件。
- **契约同步**：公开方法或 DTO 结构变更后，须执行 `wails3 generate bindings -clean=true -ts -i` 重新生成前端绑定并同步 `frontend/src/api/` 端口契约。

## 验证

```bash
go test -race ./internal/api/...
```
