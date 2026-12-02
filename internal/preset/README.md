# `internal/preset`

四类预设（识别规则、清洗规则组、命名模板、配方）的内置加载、用户持久化、引用完整性校验、规则测试器、导入导出与 Legado 目录规则转换包。

## 目录结构

- `model.go`：统一预设条目数据结构与内置只读预设目录（识别规则源自 `libricore/outline/builtin`）。
- `store.go`：预设存储读写、`encoding/json/v2` 严格解析、内置覆盖表管理、恢复默认、引用完整性检查与保存自检。
- `validate.go`：预设类型检查、内置只读改动拦截与规则/清洗/命名/配方静态自检。
- `reorder.go`：按预设类别执行批量原子重排，单次落盘内置覆盖表并在失败时回滚内存与用户预设文件。
- `import.go`：规则实时测试、预设包导出与预览/确认导入、Legado 目录规则转换与版本迁移备份。

## 边界约定

- 仅依赖 `storage`、`apperr`、`libricore`、`libricore/outline`、`libricore/clean`、`libricore/naming` 与标准库；严禁依赖 Wails 与 `internal/i18n`。
